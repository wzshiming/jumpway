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

// Engine is the runtime: it owns the rules, the system proxy, the capture, the web UI listener and the counters.
// Every change runs on its actions worker, one at a time.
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
func (e *Engine) Metrics() *metrics.Registry { return e.metrics }

// Geo locates IP addresses.
func (e *Engine) Geo() *geoip.Resolver { return e.geo }

// SetObserver makes o told of every reload and status change; call it before Init.
func (e *Engine) SetObserver(o Observer) { e.observer = o }

// SetWebHandler makes the web UI listener serve h; call it before Start.
func (e *Engine) SetWebHandler(h http.Handler) { e.web = h }

// Init creates the config unless it exists and starts the metrics and the actions worker.
func (e *Engine) Init() error {
	if err := e.store.Init(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.mu.Lock()
	e.metricsCancel = cancel
	e.mu.Unlock()
	go e.metrics.Run(ctx)
	e.startWorker()
	return nil
}

func (e *Engine) startWorker() {
	e.workerOnce.Do(func() {
		go func() {
			for fn := range e.actions {
				fn()
			}
		}()
	})
}

// Start turns the system proxy off, unless the engine leaves it alone, and applies the config, on the actions worker.
func (e *Engine) Start() {
	e.do(func() {
		if !e.noSystemProxy {
			e.selectSystemProxy("")
		}
		_ = e.reload()
	})
}

// Do runs fn on the actions worker, which serializes every change, without waiting for it.
func (e *Engine) Do(fn func()) { e.do(fn) }

// do runs fn on a dedicated worker so callers, such as menu callbacks, neither block the UI
// thread nor overlap with each other.
func (e *Engine) do(fn func()) {
	go func() {
		e.actions <- fn
	}()
}

// doSync runs fn on the actions worker and waits; never call it from the worker itself.
func (e *Engine) doSync(fn func() error) error {
	result := make(chan error, 1)
	e.actions <- func() {
		result <- fn()
	}
	return <-result
}

// Reload applies the stored config on the actions worker and waits for it.
func (e *Engine) Reload() error {
	return e.doSync(e.reload)
}

// ReloadAsync applies the stored config on the actions worker without waiting.
func (e *Engine) ReloadAsync() {
	e.do(func() { _ = e.reload() })
}

// SelectSystemProxy points the system proxy at the named local HTTP proxy rule, or turns it off for an empty name, on the actions worker.
func (e *Engine) SelectSystemProxy(name string) {
	e.do(func() { e.selectSystemProxy(name) })
}

// SelectTUN makes the named rule carry the TUN entry, or turns it off for an empty name, saving the selection in the config, on the actions worker.
func (e *Engine) SelectTUN(name string) {
	e.do(func() { e.selectTUN(name) })
}

// SelectTPROXY makes the named rule carry the TPROXY entry, or turns it off for an empty name, saving the selection in the config, on the actions worker.
func (e *Engine) SelectTPROXY(name string) {
	e.do(func() { e.selectTPROXY(name) })
}

// Status is what the user interfaces show of the runtime: the web UI listener and every enabled rule.
func (e *Engine) Status() api.Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	status := api.Status{
		Address: e.webAddress,
		Running: e.webListener != nil && e.webErr == nil,
		Rules:   make([]api.RuleStatus, 0, len(e.rules)),
	}
	if e.lastErr != nil {
		status.Error = e.lastErr.Error()
	} else if e.webErr != nil {
		status.Error = e.webErr.Error()
	}
	for _, rule := range e.rules {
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
func (e *Engine) Snapshot() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	snapshot := Snapshot{
		WebAddress: e.webAddress, WebErr: e.webErr, LastErr: e.lastErr,
		SystemProxyRule: e.systemProxyRule, TUNRule: e.tunRule, TPROXYRule: e.tproxyRule,
		Rules: make([]Rule, 0, len(e.rules)),
	}
	for _, rule := range e.rules {
		snapshot.Rules = append(snapshot.Rules, rule.view())
	}
	return snapshot
}

// primaryAddress is the address of the first running local HTTP proxy rule, or else the dialable listen address of
// the first one; only the tests call it.
func (e *Engine) primaryAddress() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var fallback string
	for _, rule := range e.rules {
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
func (e *Engine) WebURL() string { return e.webURL() }

func (e *Engine) webURL() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return "http://" + e.webAddress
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
func (e *Engine) refresh() error {
	// With no observer it returns before restoring the system proxy: the headless service, which has none, relies on
	// this to leave the system proxy alone.
	if e.observer == nil {
		return nil
	}
	e.restoreSystemProxy()
	err := e.observer.Rebuild()
	if err == nil {
		return nil
	}
	e.mu.Lock()
	e.lastErr = errors.Join(e.lastErr, err)
	e.mu.Unlock()
	return err
}

// updateStatus tells the observer the status changed.
func (e *Engine) updateStatus() {
	if e.observer != nil {
		e.observer.Update()
	}
}

// Stopped reports whether Stop ran.
func (e *Engine) Stopped() bool {
	e.proxyMu.Lock()
	defer e.proxyMu.Unlock()
	return e.stopped
}

// Stop turns the system proxy off and stops the rules, the capture, the metrics, the downloads and the web UI; nothing restarts them.
func (e *Engine) Stop() { e.stop() }

func (e *Engine) stop() {
	e.halted.Store(true)
	e.proxyMu.Lock()
	e.stopped = true
	if e.delayedStart != nil {
		e.delayedStart.Stop()
	}
	e.stopRetries()
	e.mu.Lock()
	cancel, server := e.cancel, e.webServer
	metricsCancel := e.metricsCancel
	systemProxyAddress := e.systemProxyAddress
	e.systemProxyRule, e.systemProxyAddress = "", ""
	e.tunRule, e.tproxyRule = "", ""
	e.mu.Unlock()
	if systemProxyAddress != "" {
		setSystemProxy("")
	}
	e.proxyMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if metricsCancel != nil {
		metricsCancel()
	}
	if e.geoDownload != nil {
		e.geoDownload.close()
	}
	if server != nil {
		server.Close()
	}
}

// Wait waits for the rules Stop stopped to exit.
func (e *Engine) Wait() { e.wg.Wait() }
