// Package engine is the JumpWay runtime, free of any user interface: it loads and reloads the config, builds,
// starts and stops the rules, sets the system proxy, runs the TUN or TPROXY capture its config selects, serves the
// web UI handler it is given, downloads the IP location databases and reports its status. The tray and the headless
// service drive it, and observe it through an Observer.
package engine

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wzshiming/elevate"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/fakeip"
	"github.com/wzshiming/jumpway/geoip"
	"github.com/wzshiming/jumpway/hosts"
	"github.com/wzshiming/jumpway/lists"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/jumpway/plugin"
	"github.com/wzshiming/jumpway/proxy"
	"github.com/wzshiming/jumpway/tunproxy"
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
	// Startup launches JumpWay at startup, as daemon.Startup does; nil offers no launch at startup.
	Startup Startup
}

// Engine is the runtime: it owns the rules, the system proxy, the capture, the web UI listener and the counters.
// Every change runs on its actions worker, one at a time.
type Engine struct {
	// actions is the queue of the actions worker, which serializes every change.
	actions chan func()
	store   *config.Store
	// web is the handler the web UI serves; see webui.go.
	web     http.Handler
	metrics *metrics.Registry
	// geo locates IP addresses for the web UI, and is where geographic routing will look them up.
	geo *geoip.Resolver
	// geoDownload carries the database downloads, through ip_location.download_rule or else the default download_rule.
	geoDownload *downloadTransport
	openTUN     func(context.Context, tun.Config) (*tun.Device, error)
	// lists are the lists of the config, which the routes of the rules match by name.
	lists *lists.Manager
	// hostsFiles are the hosts files of the DNS of the config, by the name of the DNS.
	hostsFiles *lists.Manager
	// listDownloads carry the downloads of the lists and the hosts files that download through a rule, their
	// download_rule or the default one, by the name of the rule; listMu guards it.
	listMu sync.Mutex
	// routedRules are the rules of the config by name, which the routes may hand connections to.
	routedRules   atomic.Pointer[map[string]config.Rule]
	listDownloads map[string]*downloadTransport
	// runTPROXY runs the packet filter capture of the TPROXY entry, with Options.Launcher unless JumpWay has administrator privileges.
	runTPROXY func(ctx context.Context, args []string, out io.Writer, run tproxyelevated.RunFunc) error
	// reconfigureTUN changes the routes of the open TUN; nil means (*tun.Device).Reconfigure.
	reconfigureTUN func(context.Context, *tun.Device, tun.Config) ([]string, error)
	// tproxyEscape opens JumpWay's own sockets out of the TPROXY capture while it runs.
	tproxyEscape tproxyelevated.Escape
	// captureEpoch counts what may take a socket of JumpWay that was open before: a capture that came up, stopped or
	// took other rules. The rules start before the capture is up, and a hop that keeps its connection, as one over quic
	// does, would go on with a socket the capture then takes, and serve nothing until the connection timed out.
	captureEpoch proxy.Epoch
	// tunRoutes are the destinations the TUN captures, which every rule's bypass keeps out of it.
	tunRoutes liveRoutes
	// fakeIP is the pool of the fake addresses of the running capture, whose addresses the dials of every rule
	// translate; nil while no capture gives fake addresses.
	fakeIP atomic.Pointer[fakeip.Pool]
	// sharedFake is the pool the captures that run share, see openFakeIP.
	sharedFake sharedFakeIP
	// hosts are those of each DNS the last reload applied, by the name of the DNS, which the queries the DNS answers are
	// answered by first, see setHosts; nil before the first.
	hosts atomic.Pointer[map[string]hosts.Sources]
	// observer, unless nil, is told of every reload and status change.
	observer Observer
	// noSystemProxy leaves the system proxy alone.
	noSystemProxy bool
	// startup, unless nil, launches JumpWay at startup.
	startup Startup

	root          context.Context
	cancel        context.CancelFunc
	metricsCancel context.CancelFunc
	wg            sync.WaitGroup
	workerOnce    sync.Once

	// queue holds the actions do queued that the worker has not taken yet, oldest first, and feeding tells that a
	// goroutine hands them over; both are guarded by queueMu.
	queueMu sync.Mutex
	queue   []func()
	feeding bool

	proxyMu sync.Mutex
	stopped bool
	// delayedStart is the start that StartAfterFailures put off, which Stop cancels; guarded by proxyMu.
	delayedStart *time.Timer

	// probe is what the probes of the diagnostics build their ways by, as the last reload applied it; nil before it.
	probe atomic.Pointer[probeState]

	// virtual is guarded by its own mutex.
	virtual virtualNetwork

	// mu guards the fields from here up to halted, which is atomic.
	mu sync.Mutex
	webUIState
	// lastErr is why the last reload applied nothing.
	lastErr  error
	rules    []*Rule
	runtimes map[string]*ruleRuntime
	// systemProxyRule names the rule the system proxy points at, and systemProxyApplied is what it was last set to.
	systemProxyRule    string
	systemProxyApplied systemProxyWant
	// systemProxySettings are the system_proxy settings the last reload applied.
	systemProxySettings config.SystemProxy
	// tunRule and tproxyRule are the rules the TUN and the TPROXY entries run from, as the config's capture selects them.
	tunRule    string
	tproxyRule string
	// language is the language the config sets, which the last reload applied with i18n.SetLanguage.
	language string
	// startupState is whether JumpWay can launch at startup here and whether it does, as readStartup last found.
	startupState api.Startup
	// dropped is a capture selection the engine turned off because its rule could no longer carry it; the config keeps
	// naming it until it changes, and it stays off until then, as if the selection had been cleared.
	dropped config.Capture
	// noProxy is the no_proxy list the last reload applied, plugins the plugins it enabled, and fakeRanges the ranges
	// of the fake addresses its capture gives, none when off.
	noProxy    []string
	plugins    []plugin.Plugin
	fakeRanges []netip.Prefix
	// tunHosts are the TUN's own addresses the last reload applied, the set config.TUNAddressesSet.
	tunHosts []netip.Prefix
	// captureMode is the mode of the transparent proxy the last reload applied, see config.Capture.Mode.
	captureMode string
	// captureIP is the IP families the last reload applied, see config.IP.
	captureIP config.IP
	// captureFailures counts the failures in a row of the capture of each rule, and captureRetry is the reload that
	// starts it again; see recover.go.
	captureFailures map[string]int
	captureRetry    *time.Timer

	// halted is set by Stop before it takes mu, so that a start under mu that comes after it sees it: a retry that
	// was under way when Stop came then leaves nothing running.
	halted atomic.Bool
}

var _ api.Runtime = (*Engine)(nil)

// New returns the engine of the config in store; Init starts it.
func New(store *config.Store, options Options) *Engine {
	e := &Engine{
		actions:     make(chan func()),
		store:       store,
		metrics:     metrics.NewRegistry(),
		geo:         geoip.NewResolver(),
		geoDownload: newDownloadTransport(),
		lists:       lists.New(nil, logList),
		hostsFiles:  lists.NewHosts(nil, logHostsFile),
		openTUN: func(ctx context.Context, cfg tun.Config) (*tun.Device, error) {
			return tunelevated.Open(ctx, options.Launcher, cfg)
		},
		runTPROXY: func(ctx context.Context, args []string, out io.Writer, _ tproxyelevated.RunFunc) error {
			// With administrator privileges the helper runs here: JumpWay's own relay, which keeps its sockets off
			// the TUN that runs beside the capture, as in the capture helper.
			return tproxyelevated.Run(ctx, options.Launcher, args, out, tunproxy.RunRelay)
		},
		noSystemProxy: options.NoSystemProxy,
		startup:       options.Startup,
	}
	e.lists.Via(e.listTransport)
	e.lists.OnDetect(func(name string, index int, source lists.Source, format string) {
		go e.saveListFormat(name, index, source, format)
	})
	e.hostsFiles.Via(e.listTransport)
	return e
}

// Metrics are the engine's traffic counters.
func (e *Engine) Metrics() *metrics.Registry { return e.metrics }

// Geo locates IP addresses.
func (e *Engine) Geo() *geoip.Resolver { return e.geo }

// SetObserver makes o told of every reload and status change; call it before Init.
func (e *Engine) SetObserver(o Observer) { e.observer = o }

// Init creates the config unless it exists, finds whether JumpWay launches at startup, and starts the metrics and
// the actions worker.
func (e *Engine) Init() error {
	if err := e.store.Init(); err != nil {
		return err
	}
	loadSSHHostKey(e.store.Dir())
	ctx, cancel := context.WithCancel(context.Background())
	e.mu.Lock()
	e.metricsCancel = cancel
	e.mu.Unlock()
	go e.metrics.Run(ctx)
	// Before a tray builds its menu, which shows it.
	e.readStartup()
	e.startWorker()
	return nil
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
	cancel, server, fallback := e.cancel, e.webServer, e.webFallbackServer
	metricsCancel := e.metricsCancel
	systemProxyAddress := e.systemProxyApplied.Address
	e.systemProxyRule, e.systemProxyApplied = "", systemProxyWant{}
	e.tunRule, e.tproxyRule = "", ""
	e.mu.Unlock()
	if systemProxyAddress != "" {
		setSystemProxy(systemProxyWant{})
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
	e.closeListDownloads(nil)
	if e.lists != nil {
		e.lists.Close()
	}
	if e.hostsFiles != nil {
		e.hostsFiles.Close()
	}
	for _, server := range []*http.Server{server, fallback} {
		if server != nil {
			server.Close()
		}
	}
}

// Wait waits for the rules Stop stopped to exit.
func (e *Engine) Wait() { e.wg.Wait() }
