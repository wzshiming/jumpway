// Package engine is the JumpWay runtime, free of any user interface: it loads and reloads the config, builds,
// starts and stops the rules, sets the system proxy, runs the TUN or TPROXY capture its config selects, serves the
// web UI handler it is given, downloads the IP location databases and reports its status. The tray and the headless
// service drive it, and observe it through an Observer.
package engine

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wzshiming/elevate"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/geoip"
	"github.com/wzshiming/jumpway/metrics"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
	"github.com/wzshiming/tun"
	tunelevated "github.com/wzshiming/tun/elevated"
)

// Observer is told what the engine changes, as a tray relabels its menu.
type Observer interface {
	// Rebuild follows every reload, applied or not; an error joins the reload's.
	Rebuild() error
	// Update follows every change of what Snapshot reports.
	Update()
}

// Options configure an Engine.
type Options struct {
	// NoSystemProxy leaves the system proxy alone, as a headless service with no desktop must.
	NoSystemProxy bool
	// Launcher starts the TUN and TPROXY helpers with administrator privileges when JumpWay has none, as
	// privileged.Launcher does; nil puts up the administrator prompt each time.
	Launcher elevate.Launcher
}

// Engine is the JumpWay runtime; New makes one.
type Engine struct {
	// actions is the queue of the actions worker, which serializes every change.
	actions chan func()
	store   *config.Store
	web     http.Handler
	metrics *metrics.Registry
	// geo locates IP addresses for the web UI, and is where geographic routing will look them up.
	geo *geoip.Resolver
	// geoDownload carries the database downloads, through ip_location.download_rule.
	geoDownload *downloadTransport
	openTUN     func(context.Context, tun.Config) (*tun.Device, error)
	// runTPROXY runs the packet filter capture of the TPROXY entry, with Options.Launcher unless JumpWay has administrator privileges.
	runTPROXY func(ctx context.Context, args []string, out io.Writer, run tproxyelevated.RunFunc) error
	// reconfigureTUN changes the routes of the open TUN; nil means (*tun.Device).Reconfigure.
	reconfigureTUN func(context.Context, *tun.Device, tun.Config) ([]string, error)
	// tproxyEscape opens JumpWay's own sockets out of the TPROXY capture while it runs.
	tproxyEscape tproxyelevated.Escape
	// tunRoutes are the destinations the TUN captures, which every rule's bypass keeps out of it.
	tunRoutes liveRoutes
	// observer, unless nil, is told of every reload and status change.
	observer Observer
	// noSystemProxy leaves the system proxy alone.
	noSystemProxy bool

	root          context.Context
	cancel        context.CancelFunc
	metricsCancel context.CancelFunc
	wg            sync.WaitGroup
	workerOnce    sync.Once

	proxyMu sync.Mutex
	stopped bool
	// delayedStart is the start that StartAfterFailures put off, which Stop cancels; guarded by proxyMu.
	delayedStart *time.Timer

	// virtual is guarded by its own mutex.
	virtual virtualNetwork

	// mu guards the fields from here up to halted, which is atomic.
	mu sync.Mutex
	// webListener is the web UI's listener while it listens, and webErr why it does not.
	webListener net.Listener
	webErr      error
	webUIState
	// lastErr is why the last reload applied nothing.
	lastErr  error
	rules    []*ruleState
	runtimes map[string]*ruleRuntime
	// systemProxyRule names the rule the system proxy points at, and systemProxyAddress the address it was set to.
	systemProxyRule    string
	systemProxyAddress string
	// tunRule and tproxyRule are the rules the TUN and the TPROXY entries run from, as the config's capture selects them.
	tunRule    string
	tproxyRule string
	// dropped is a capture selection the engine turned off because its rule could no longer carry it; the config keeps
	// naming it until it changes, and it stays off until then, as if the selection had been cleared.
	dropped config.Capture
	// noProxy is the no_proxy list the last reload applied.
	noProxy []string
	// captureFailures counts the failures in a row of the capture of each rule, and captureRetry is the reload that
	// starts it again; see recover.go.
	captureFailures map[string]int
	captureRetry    *time.Timer

	// halted is set by Stop before it takes mu, so that a start under mu that comes after it sees it: a retry that
	// was under way when Stop came then leaves nothing running.
	halted atomic.Bool
}

// webUIState is the rest of the web UI listener's state, which no reload or capture code reads; guarded by Engine.mu.
type webUIState struct {
	// webListenAddress is the configured address, and webAddress the bound one, or the configured one before it
	// binds, made dialable.
	webListenAddress string
	webAddress       string
	webServer        *http.Server
	// webAttempt counts the failures in a row of the web UI, and webRetry is its next listen; see recover.go.
	webAttempt int
	webRetry   *time.Timer
}

type ruleRuntime struct {
	fingerprint string
	state       *ruleState
	cancel      context.CancelFunc
	done        chan struct{}
	// capture, unless nil, is the TUN or the TPROXY capture the rule serves.
	capture *liveCapture
}

type ruleState struct {
	name          string
	listenAddress string
	address       string
	tun           string
	// tproxy is the redirect backend while the rule's TPROXY half is up.
	tproxy  string
	target  string
	remote  bool
	virtual bool
	http    bool
	running bool
	attempt int
	err     error
}

// localProxy reports whether the rule is an HTTP proxy on this machine, usable as the system proxy.
func (r ruleState) localProxy() bool { return r.view().LocalProxy() }

// tunCapable reports whether the rule runs on this machine and so can serve the TUN or the TPROXY entry.
func (r ruleState) tunCapable() bool { return r.view().TUNCapable() }

// view is the rule as a user interface shows it.
func (r ruleState) view() Rule {
	return Rule{
		Name: r.name, ListenAddress: r.listenAddress, Address: r.address, Tun: r.tun, TProxy: r.tproxy, Target: r.target,
		Remote: r.remote, Virtual: r.virtual, HTTP: r.http, Running: r.running, Attempt: r.attempt, Err: r.err,
	}
}

// Rule is what a user interface shows of an enabled rule.
type Rule struct {
	Name string
	// ListenAddress is the configured listen address; Address the bound one, or ListenAddress before the first bind.
	ListenAddress, Address string
	// Tun is the TUN's interface while the rule's TUN half is up; TProxy the packet filter backend while its TPROXY half is.
	Tun, TProxy string
	// Target is the fixed destination of a port-forward rule.
	Target  string
	Remote  bool
	Virtual bool
	// HTTP tells that the rule serves the HTTP proxy protocol.
	HTTP    bool
	Running bool
	Attempt int
	Err     error
}

// LocalProxy reports whether the rule is an HTTP proxy on this machine, usable as the system proxy.
func (r Rule) LocalProxy() bool {
	return !r.Remote && !r.Virtual && r.Target == "" && r.HTTP
}

// TUNCapable reports whether the rule runs on this machine and so can serve the TUN or the TPROXY entry.
func (r Rule) TUNCapable() bool { return !r.Remote && !r.Virtual }

// DisplayAddress is the bound address, or the configured one before the first bind, made dialable for local rules.
func (r Rule) DisplayAddress() string {
	address := r.Address
	if address == "" {
		address = r.ListenAddress
	}
	if !r.Remote {
		address = formatAddress(address)
	}
	return address
}

// Snapshot is the state a user interface shows.
type Snapshot struct {
	// WebAddress is the address the web UI listens on.
	WebAddress string
	// WebErr is why the web UI does not listen; LastErr why the last reload applied nothing.
	WebErr, LastErr error
	// SystemProxyRule names the rule the system proxy points at; empty in manual mode.
	SystemProxyRule string
	// TUNRule and TPROXYRule name the rules the capture entries run from; empty when off.
	TUNRule, TPROXYRule string
	Rules               []Rule
}

// LocalProxyAddress is the address of the named rule when it is a local HTTP proxy, else empty.
func (s Snapshot) LocalProxyAddress(name string) string {
	for _, rule := range s.Rules {
		if rule.Name == name && rule.LocalProxy() {
			return rule.DisplayAddress()
		}
	}
	return ""
}

var _ api.Runtime = (*Engine)(nil)

// New returns the engine of the config in store; Init starts it.
func New(store *config.Store, options Options) *Engine {
	return &Engine{
		actions:     make(chan func()),
		store:       store,
		metrics:     metrics.NewRegistry(),
		geo:         geoip.NewResolver(),
		geoDownload: newDownloadTransport(),
		openTUN: func(ctx context.Context, cfg tun.Config) (*tun.Device, error) {
			return tunelevated.Open(ctx, options.Launcher, cfg)
		},
		runTPROXY: func(ctx context.Context, args []string, out io.Writer, run tproxyelevated.RunFunc) error {
			return tproxyelevated.Run(ctx, options.Launcher, args, out, run)
		},
		noSystemProxy: options.NoSystemProxy,
	}
}

// Metrics are the engine's traffic counters.
func (a *Engine) Metrics() *metrics.Registry { return a.metrics }

// Geo locates IP addresses.
func (a *Engine) Geo() *geoip.Resolver { return a.geo }

// SetObserver makes o told of every reload and status change; call it before Init.
func (a *Engine) SetObserver(o Observer) { a.observer = o }

// SetWebHandler makes the web UI listener serve h; call it before Start.
func (a *Engine) SetWebHandler(h http.Handler) { a.web = h }

// Init creates the config unless it exists and starts the metrics and the actions worker.
func (a *Engine) Init() error {
	if err := a.store.Init(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.metricsCancel = cancel
	a.mu.Unlock()
	go a.metrics.Run(ctx)
	a.startWorker()
	return nil
}

func (a *Engine) startWorker() {
	a.workerOnce.Do(func() {
		go func() {
			for fn := range a.actions {
				fn()
			}
		}()
	})
}

// Start turns the system proxy off, unless the engine leaves it alone, and applies the config, on the actions worker.
func (a *Engine) Start() {
	a.do(func() {
		if !a.noSystemProxy {
			a.selectSystemProxy("")
		}
		_ = a.reload()
	})
}

// Do runs fn on the actions worker, which serializes every change, without waiting for it.
func (a *Engine) Do(fn func()) { a.do(fn) }

// do runs fn on a dedicated worker so callers, such as menu callbacks, neither block the UI
// thread nor overlap with each other.
func (a *Engine) do(fn func()) {
	go func() {
		a.actions <- fn
	}()
}

// doSync runs fn on the actions worker and waits; never call it from the worker itself.
func (a *Engine) doSync(fn func() error) error {
	result := make(chan error, 1)
	a.actions <- func() {
		result <- fn()
	}
	return <-result
}

// Reload applies the stored config on the actions worker and waits for it.
func (a *Engine) Reload() error {
	return a.doSync(a.reload)
}

// ReloadAsync applies the stored config on the actions worker without waiting.
func (a *Engine) ReloadAsync() {
	a.do(func() { _ = a.reload() })
}

// SelectSystemProxy points the system proxy at the named local HTTP proxy rule, or turns it off for an empty name, on the actions worker.
func (a *Engine) SelectSystemProxy(name string) {
	a.do(func() { a.selectSystemProxy(name) })
}

// SelectTUN makes the named rule carry the TUN entry, or turns it off for an empty name, saving the selection in the config, on the actions worker.
func (a *Engine) SelectTUN(name string) {
	a.do(func() { a.selectTUN(name) })
}

// SelectTPROXY makes the named rule carry the TPROXY entry, or turns it off for an empty name, saving the selection in the config, on the actions worker.
func (a *Engine) SelectTPROXY(name string) {
	a.do(func() { a.selectTPROXY(name) })
}

// Status is what the web UI shows of the engine, copied.
func (a *Engine) Status() api.Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	status := api.Status{
		Address: a.webAddress,
		Running: a.webListener != nil && a.webErr == nil,
		Rules:   make([]api.RuleStatus, 0, len(a.rules)),
	}
	if a.lastErr != nil {
		status.Error = a.lastErr.Error()
	} else if a.webErr != nil {
		status.Error = a.webErr.Error()
	}
	for _, rule := range a.rules {
		state := api.RuleStatus{
			Name:    rule.name,
			Address: rule.address,
			Tun:     rule.tun,
			TProxy:  rule.tproxy,
			Target:  rule.target,
			Remote:  rule.remote,
			Running: rule.running,
			Attempt: rule.attempt,
		}
		if rule.err != nil {
			state.Error = rule.err.Error()
		}
		status.Rules = append(status.Rules, state)
	}
	return status
}

// Snapshot is the state a user interface shows, copied.
func (a *Engine) Snapshot() Snapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	snapshot := Snapshot{
		WebAddress: a.webAddress, WebErr: a.webErr, LastErr: a.lastErr,
		SystemProxyRule: a.systemProxyRule, TUNRule: a.tunRule, TPROXYRule: a.tproxyRule,
		Rules: make([]Rule, 0, len(a.rules)),
	}
	for _, rule := range a.rules {
		snapshot.Rules = append(snapshot.Rules, rule.view())
	}
	return snapshot
}

// primaryAddress is the address of the first running local HTTP proxy rule, or else the dialable listen address of
// the first one; only the tests call it.
func (a *Engine) primaryAddress() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var fallback string
	for _, rule := range a.rules {
		if !rule.localProxy() {
			continue
		}
		if rule.running {
			return rule.address
		}
		if fallback == "" {
			fallback = formatAddress(rule.listenAddress)
		}
	}
	return fallback
}

// WebURL is the URL of the web UI.
func (a *Engine) WebURL() string { return a.webURL() }

func (a *Engine) webURL() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return "http://" + a.webAddress
}

// formatAddress replaces an unspecified host with loopback so the address is dialable from this machine.
func formatAddress(address string) string {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return address
	}
	if net.ParseIP(host).IsUnspecified() {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

// refresh tells the observer of a reload, after putting the system proxy back on the selected rule's address; an error
// is recorded with the reload's.
func (a *Engine) refresh() error {
	// With no observer it returns before restoring the system proxy: the headless service, which has none, relies on
	// this to leave the system proxy alone.
	if a.observer == nil {
		return nil
	}
	a.restoreSystemProxy()
	err := a.observer.Rebuild()
	if err == nil {
		return nil
	}
	a.mu.Lock()
	a.lastErr = errors.Join(a.lastErr, err)
	a.mu.Unlock()
	return err
}

// updateStatus tells the observer the status changed.
func (a *Engine) updateStatus() {
	if a.observer != nil {
		a.observer.Update()
	}
}

// Stopped reports whether Stop ran.
func (a *Engine) Stopped() bool {
	a.proxyMu.Lock()
	defer a.proxyMu.Unlock()
	return a.stopped
}

// Stop turns the system proxy off and stops the rules, the capture, the metrics, the downloads and the web UI; nothing restarts them.
func (a *Engine) Stop() { a.stop() }

func (a *Engine) stop() {
	a.halted.Store(true)
	a.proxyMu.Lock()
	a.stopped = true
	if a.delayedStart != nil {
		a.delayedStart.Stop()
	}
	a.stopRetries()
	a.mu.Lock()
	cancel, server := a.cancel, a.webServer
	metricsCancel := a.metricsCancel
	systemProxyAddress := a.systemProxyAddress
	a.systemProxyRule, a.systemProxyAddress = "", ""
	a.tunRule, a.tproxyRule = "", ""
	a.mu.Unlock()
	if systemProxyAddress != "" {
		setSystemProxy("")
	}
	a.proxyMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if metricsCancel != nil {
		metricsCancel()
	}
	if a.geoDownload != nil {
		a.geoDownload.close()
	}
	if server != nil {
		server.Close()
	}
}

// Wait waits for the rules Stop stopped to exit.
func (a *Engine) Wait() { a.wg.Wait() }
