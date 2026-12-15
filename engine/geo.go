package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/log"
)

// downloadTransport is the one transport the IP location databases download over. It switches
// between a direct connection and a rule's forward way behind a stable value, so changing
// ip_location.download_rule does not reload the databases.
type downloadTransport struct {
	mu sync.Mutex
	// key identifies what current dials through; empty for a direct connection.
	key     string
	current *http.Transport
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
	t := d.current
	d.mu.Unlock()
	return t.RoundTrip(req)
}

// use switches to the dialer build makes for key, or to a direct connection for an empty key.
// An unchanged key keeps the current transport. Downloads in flight finish on the old one, or
// fail and are resumed on the new one.
func (d *downloadTransport) use(key string, build func(ctx context.Context) (bridge.Dialer, error)) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if key == d.key {
		return nil
	}
	next := directTransport()
	var cancel context.CancelFunc
	if key != "" {
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.Background())
		dialer, err := build(ctx)
		if err != nil {
			cancel()
			return err
		}
		next = dialerTransport(dialer)
	}
	d.swap(key, next, cancel)
	return nil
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
	d.current.CloseIdleConnections()
	if d.cancel != nil {
		d.cancel()
	}
	d.key, d.current, d.cancel = key, next, cancel
}

// configureGeoDownload points the database downloads at ip_location.download_rule, rebuilding
// its chain only when the rule's forward way or the no-proxy list changed.
func (a *Engine) configureGeoDownload(conf *config.Config, policy exit) error {
	rule, ok := conf.DownloadRule()
	rs := a.metrics.Rule(rule.Name)
	key := ""
	if ok {
		// A rule that starts or stops running gains or loses its traffic counters.
		definition, err := json.Marshal(struct {
			Name    string
			Forward config.Forward
			NoProxy []string
			Metered bool
		}{rule.Name, rule.Forward, policy.noProxy, rs != nil})
		if err != nil {
			return err
		}
		key = string(definition)
	}
	return a.geoDownload.use(key, func(ctx context.Context) (bridge.Dialer, error) {
		log.Info("IP location databases download through a rule", "rule", rule.Name)
		return a.buildDialer(ctx, rule, rs, policy)
	})
}
