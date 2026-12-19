package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
// its chain only when the rule's forward way, with its routes, or the no-proxy list changed.
func (e *Engine) configureGeoDownload(conf *config.Config, policy rulePolicy) error {
	rule, ok := conf.DownloadRule()
	key := ""
	if ok {
		var err error
		if key, err = e.downloadKey(rule, policy); err != nil {
			return err
		}
	}
	return e.geoDownload.use(key, func(ctx context.Context) (bridge.Dialer, error) {
		log.Info("IP location databases download through a rule", "rule", rule.Name)
		return e.buildDialer(ctx, rule, e.metrics.Rule(rule.Name), policy, nil)
	})
}

// downloadKey tells the way rule downloads through apart: a downloadTransport keeps its chain while the key of its rule
// is the same, its forward way with its routes, the no-proxy list and whether it is metered.
func (e *Engine) downloadKey(rule config.Rule, policy rulePolicy) (string, error) {
	// A rule that starts or stops running gains or loses its traffic counters.
	definition, err := json.Marshal(struct {
		Name    string
		Forward config.Forward
		NoProxy []string
		Metered bool
	}{rule.Name, rule.Forward, policy.noProxy, e.metrics.Rule(rule.Name) != nil})
	return string(definition), err
}

// configureListDownloads makes the downloads of the lists of conf that name a download_rule go through the forward way
// of that rule, rebuilding its chain only when it changed, and drops those of the rules no list names any more.
func (e *Engine) configureListDownloads(conf *config.Config, policy rulePolicy) error {
	named := map[string]config.Rule{}
	use := func(url, via string) {
		if rule, ok := conf.RuleNamed(via); ok && via != "" && url != "" {
			named[rule.Name] = rule
		}
	}
	for _, list := range conf.Lists {
		for _, source := range list.Sources {
			use(source.URL, source.DownloadRule)
		}
	}
	for _, group := range conf.DNS.Groups {
		for _, file := range group.HostsFiles {
			use(file.URL, file.DownloadRule)
		}
	}
	e.closeListDownloads(named)
	var failures []error
	for name, rule := range named {
		key, err := e.downloadKey(rule, policy)
		if err == nil {
			e.listMu.Lock()
			transport := e.listDownloads[name]
			if transport == nil {
				transport = newDownloadTransport()
				if e.listDownloads == nil {
					e.listDownloads = map[string]*downloadTransport{}
				}
				e.listDownloads[name] = transport
			}
			e.listMu.Unlock()
			err = transport.use(key, func(ctx context.Context) (bridge.Dialer, error) {
				return e.buildDialer(ctx, rule, e.metrics.Rule(rule.Name), policy, nil)
			})
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("lists: download_rule %q: %w", name, err))
		}
	}
	return errors.Join(failures...)
}

// closeListDownloads drops the list downloads of the rules keep does not hold.
func (e *Engine) closeListDownloads(keep map[string]config.Rule) {
	e.listMu.Lock()
	defer e.listMu.Unlock()
	for name, transport := range e.listDownloads {
		if _, ok := keep[name]; !ok {
			transport.close()
			delete(e.listDownloads, name)
		}
	}
}

// listTransport is the transport of the lists that download through the rule name, nil while no list names it.
func (e *Engine) listTransport(name string) http.RoundTripper {
	e.listMu.Lock()
	defer e.listMu.Unlock()
	if transport, ok := e.listDownloads[name]; ok {
		return transport
	}
	return nil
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
