package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/log"
)

// downloadTransport is the one transport the IP location databases, or the lists of a download rule, download over. It
// switches between a direct connection and a rule's forward way behind a stable value, so changing
// ip_location.download_rule does not reload the databases.
type downloadTransport struct {
	mu sync.Mutex
	// key identifies what current dials through; empty for a direct connection.
	key string
	// current carries the downloads; nil refuses them with refused, see refuse.
	current *http.Transport
	refused error
	// cancel ends the context the current rule's chain was built with.
	cancel context.CancelFunc
}

// newDownloadTransport returns a transport that connects directly until use switches it.
func newDownloadTransport() *downloadTransport {
	return &downloadTransport{current: directTransport()}
}

// directTransport connects from this machine, through HTTP_PROXY and HTTPS_PROXY if set.
func directTransport() *http.Transport {
	return http.DefaultTransport.(*http.Transport).Clone()
}

// dialerTransport connects through dialer; the proxies resolve the host names.
func dialerTransport(dialer bridge.Dialer) *http.Transport {
	t := directTransport()
	t.Proxy = nil
	t.DialContext = dialer.DialContext
	return t
}

// RoundTrip sends req over the current transport.
func (d *downloadTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	d.mu.Lock()
	t, refused := d.current, d.refused
	d.mu.Unlock()
	if t == nil {
		if req.Body != nil {
			req.Body.Close()
		}
		return nil, refused
	}
	return t.RoundTrip(req)
}

// use switches to the dialer build makes for key, or to a direct connection for an empty key, and tells whether it
// switched. An unchanged key keeps the current transport. Downloads in flight finish on the old one, or fail and are
// resumed on the new one.
func (d *downloadTransport) use(key string, build func(ctx context.Context) (bridge.Dialer, error)) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if key == d.key {
		return false, nil
	}
	next := directTransport()
	var cancel context.CancelFunc
	if key != "" {
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.Background())
		dialer, err := build(ctx)
		if err != nil {
			cancel()
			return false, err
		}
		next = dialerTransport(dialer)
	}
	d.swap(key, next, cancel)
	return true, nil
}

// refusedKey is the key of a transport that refuse made, which no use matches.
const refusedKey = "\x00refused"

// refuse makes every download fail with err until use switches to a chain: a rule whose chain could not be built must
// not leave the downloads it is named for to a direct connection.
func (d *downloadTransport) refuse(err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.swap(refusedKey, nil, nil)
	d.refused = err
}

// close drops the current rule's chain.
func (d *downloadTransport) close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.swap("", directTransport(), nil)
}

// swap replaces the current transport with next, which dials what key identifies through the chain that cancel ends,
// and drops the idle connections and the chain of the one before. Call it with mu held.
func (d *downloadTransport) swap(key string, next *http.Transport, cancel context.CancelFunc) {
	if d.current != nil {
		d.current.CloseIdleConnections()
	}
	if d.cancel != nil {
		d.cancel()
	}
	d.key, d.current, d.cancel, d.refused = key, next, cancel, nil
}

// configureGeoDownload points the database downloads at ip_location.download_rule, rebuilding
// its chain only when the rule's forward way, with its routes, or the no-proxy list changed.
func (e *Engine) configureGeoDownload(conf *config.Config, policy rulePolicy) error {
	rule, ok := conf.DownloadRule()
	_, err := e.useDownloadRule(e.geoDownload, "IP location databases", rule, ok, policy, policy.noProxy)
	return err
}

// useDownloadRule points t at the forward way of rule, built with policy, or at a direct connection unless ok, and
// tells whether it switched: it rebuilds the chain only when the rule, its forward way, whether it is metered or the
// list keyNoProxy changed. what names the downloads in the log.
func (e *Engine) useDownloadRule(t *downloadTransport, what string, rule config.Rule, ok bool, policy rulePolicy, keyNoProxy []string) (bool, error) {
	rs := e.metrics.Rule(rule.Name)
	key := ""
	if ok {
		// A rule that starts or stops running gains or loses its traffic counters.
		definition, err := json.Marshal(struct {
			Name    string
			Forward config.Forward
			NoProxy []string
			Metered bool
		}{rule.Name, rule.Forward, keyNoProxy, rs != nil})
		if err != nil {
			return false, err
		}
		key = string(definition)
	}
	return t.use(key, func(ctx context.Context) (bridge.Dialer, error) {
		log.Info(what+" download through a rule", "rule", rule.Name)
		return e.buildDialer(ctx, rule, rs, policy, nil)
	})
}

// configureGeo points the resolver at the configured databases, cached under the config
// directory and downloaded through ip_location.download_rule. Unchanged settings keep the loaded
// databases; a changed download rule does not reload them either.
func (e *Engine) configureGeo(conf *config.Config, policy rulePolicy) error {
	e.geo.SetProxyHosts(conf.ProxyHosts())
	settings, err := conf.IPLocation.Settings(e.store.Dir())
	if err == nil {
		err = e.configureGeoDownload(conf, policy)
	}
	if err == nil {
		settings.Transport = e.geoDownload
		err = e.geo.Configure(settings)
	}
	if err != nil {
		return fmt.Errorf("ip_location: %w", err)
	}
	return nil
}
