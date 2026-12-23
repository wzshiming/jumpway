// Package control drives the runtime, which package supervisor runs, by the settings in a store, and does what the runtime
// leaves to the program around it: it applies the settings and what the user selects of them, points the system proxy
// at a rule, serves the web UI, sets the language, launches JumpWay at startup, and starts after failures in a row.
// The tray and the headless service drive it, and the tray observes it through an Observer.
package control

import (
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/app/supervisor"
	"github.com/wzshiming/jumpway/app/systemproxy"
	"github.com/wzshiming/jumpway/app/traffic"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
)

// Runtime is all this program asks of the runtime, which runs in a process of its own, see package supervisor.
type Runtime interface {
	api.Inspector
	api.Prober

	// Init readies the runtime; Apply has it run a configuration, which it keeps and which is that of the store.
	Init()
	Apply(conf *config.Config) error
	Snapshot() api.Snapshot
	Traffic() *traffic.Source
	// PID is the process it runs in, 0 while there is none.
	PID() int
	// Resumed waits for Init and tells whether the runtime ran already, left by an earlier run of this program.
	Resumed() bool
	// Replaces waits for Init and tells whether another one, left by an earlier run, runs, or is to be started again after
	// it failed, until Apply replaces it.
	Replaces() bool
	// Serves tells whether one runs by now, whichever run of this program it is of.
	Serves() bool
	// Leave lets go of the runtime, which runs on for the next run of this program to take up.
	Leave()
	// Stop stops what runs, and Wait waits for it to exit.
	Stop()
	Wait()
}

var _ Runtime = (*supervisor.Supervisor)(nil)

// Observer is told what the controller changes, as a tray relabels its menu.
type Observer interface {
	// Rebuild follows every reload, applied or not; an error joins the reload's.
	Rebuild() error
	// Update follows every change of what Snapshot reports.
	Update()
}

// Options configure a Controller.
type Options struct {
	// NoSystemProxy leaves the system proxy alone, as a headless service with no desktop must.
	NoSystemProxy bool
	// Startup launches JumpWay at startup, as daemon.Startup does; nil offers no launch at startup.
	Startup Startup
}

// Controller applies the settings in a store to the runtime and to this system. Every change runs on its actions
// worker, one at a time.
type Controller struct {
	// Inspector is runtime.
	api.Inspector
	runtime Runtime
	store   *settings.Store

	// actions is the queue of the actions worker, which serializes every change.
	actions    chan func()
	workerOnce sync.Once
	// queue holds the actions do queued that the worker has not taken yet, oldest first, and feeding tells that a
	// goroutine hands them over; both are guarded by queueMu.
	queueMu sync.Mutex
	queue   []func()
	feeding bool

	// web is the handler the web UI serves; see webui.go.
	web http.Handler
	// observer, unless nil, is told of every reload and status change.
	observer Observer
	// noSystemProxy leaves the system proxy alone.
	noSystemProxy bool
	// startup, unless nil, launches JumpWay at startup.
	startup Startup

	// proxyMu serializes the changes of the system proxy, so that none follows Stop turning it off.
	proxyMu sync.Mutex
	stopped bool
	// delayedStart is the start that StartAfterFailures put off, which Stop cancels; guarded by proxyMu.
	delayedStart *time.Timer

	// mu guards the fields from here up to halted, which is atomic. The runtime is never called with it held.
	mu sync.Mutex
	webUIState
	// lastErr is why the last reload applied nothing.
	lastErr error
	// systemProxyRule names the rule the system proxy points at, and systemProxyApplied is what it was last set to.
	systemProxyRule    string
	systemProxyApplied systemProxyWant
	// systemProxySettings are the system_proxy settings the last reload applied.
	systemProxySettings settings.SystemProxy
	// language is the language the config sets, which the last reload applied with i18n.SetLanguage.
	language string
	// startupState is whether JumpWay can launch at startup here and whether it does, as readStartup last found.
	startupState appapi.Startup

	// halted is set by Stop before it takes mu, so that a start under mu that comes after it sees it: a retry that
	// was under way when Stop came then leaves nothing running.
	halted atomic.Bool
}

var _ appapi.Control = (*Controller)(nil)

// New returns the controller of the settings in store, with a runtime of its own that logs in the language of the
// user; Init starts it.
func New(store *settings.Store, options Options) *Controller {
	c := &Controller{
		actions:       make(chan func()),
		store:         store,
		noSystemProxy: options.NoSystemProxy,
		startup:       options.Startup,
	}
	c.use(newRuntime(supervisor.Options{
		Dir:      store.Dir(),
		Observer: runtimeObserver{c},
		Logs: func() string {
			if path := log.Path(); path != "" {
				return filepath.Dir(path)
			}
			return ""
		},
	}))
	return c
}

// newRuntime makes the runtime of a Controller; the tests have it run in this process.
var newRuntime = func(options supervisor.Options) Runtime { return supervisor.New(options) }

// use has the controller drive runtime.
func (c *Controller) use(runtime Runtime) {
	c.Inspector, c.runtime = runtime, runtime
}

// Runtime is the runtime the controller drives.
func (c *Controller) Runtime() Runtime { return c.runtime }

// SetObserver makes o told of every reload and status change; call it before Init.
func (c *Controller) SetObserver(o Observer) { c.observer = o }

// Init creates the config unless it exists, readies the runtime, finds whether JumpWay launches at startup, and starts
// the actions worker.
func (c *Controller) Init() error {
	if err := c.store.Init(); err != nil {
		return err
	}
	c.runtime.Init()
	// Before a tray builds its menu, which shows it.
	c.readStartup()
	c.startWorker()
	return nil
}

// Start turns the system proxy off, unless the controller leaves it alone, or, when the rules ran on without the
// controller, points it at the rule it pointed at, and applies the config, on the actions worker.
func (c *Controller) Start() {
	c.do(func() {
		served := c.runtime.Resumed() || c.runtime.Replaces()
		if !c.noSystemProxy {
			c.startSystemProxy(served)
		} else if !served {
			// A run with a tray may have left it on.
			c.putBackSystemProxy()
		}
		_ = c.reload()
		c.checkSystemProxyLeft()
	})
}

// Stopped reports whether Stop ran.
func (c *Controller) Stopped() bool {
	c.proxyMu.Lock()
	defer c.proxyMu.Unlock()
	return c.stopped
}

// Stop turns the system proxy off and stops the runtime and the web UI; nothing restarts them.
func (c *Controller) Stop() { c.end(false) }

// Leave stops the web UI and what else is of this program, for it to quit, and leaves the runtime running and the
// system proxy pointing at its rule. The next run takes both up. After Stop it does nothing, and Stop nothing after it.
func (c *Controller) Leave() { c.end(true) }

// end is Leave, or Stop when leave is false.
func (c *Controller) end(leave bool) {
	c.halted.Store(true)
	c.proxyMu.Lock()
	again := c.stopped
	c.stopped = true
	if c.delayedStart != nil {
		c.delayedStart.Stop()
	}
	c.mu.Lock()
	if c.webRetry != nil {
		c.webRetry.Stop()
	}
	server, fallback := c.webServer, c.webFallbackServer
	systemProxyAddress := c.systemProxyApplied.Address
	c.systemProxyApplied = systemProxyWant{}
	if !leave {
		c.systemProxyRule = ""
	}
	c.mu.Unlock()
	switch {
	case leave || again:
	case systemProxyAddress != "":
		c.putSystemProxy(systemProxyWant{}, "")
	case c.store != nil:
		// An earlier run may have left it on.
		if err := systemproxy.PutBack(c.store.Dir(), systemProxy.system); err != nil {
			log.Warn("Put the system proxy back", "err", err)
		}
	}
	c.proxyMu.Unlock()
	if again {
		return
	}
	if leave {
		c.runtime.Leave()
	} else {
		c.runtime.Stop()
	}
	for _, server := range []*http.Server{server, fallback} {
		if server != nil {
			server.Close()
		}
	}
}

// Wait waits for the rules Stop stopped to exit.
func (c *Controller) Wait() { c.runtime.Wait() }

// runtimeObserver is the Observer of the runtime of a Controller.
type runtimeObserver struct{ c *Controller }

var _ supervisor.Observer = runtimeObserver{}

func (o runtimeObserver) StatusChanged() { o.c.updateStatus() }

// Reapplied puts the system proxy back and has the tray rebuilt, as after a reload: the rules may have changed.
func (o runtimeObserver) Reapplied(error) {
	o.c.do(func() {
		if o.c.halted.Load() {
			return
		}
		_ = o.c.refresh()
		o.c.updateStatus()
	})
}

// Stopped has the system proxy point at no rule, none of which serves, and has the tray rebuilt.
func (o runtimeObserver) Stopped() {
	o.c.do(func() {
		if o.c.halted.Load() {
			return
		}
		if !o.c.noSystemProxy {
			o.c.putBackSystemProxy()
		}
		_ = o.c.refresh()
		o.c.updateStatus()
	})
}

// ListFormatDetected writes the format into the config, as though chosen: the config then says how the source is read,
// and the next reload reads it so. A config changed since the source was configured keeps its change.
func (o runtimeObserver) ListFormatDetected(name string, index int, source config.ListSource, format string) {
	saved, err := o.c.store.SaveListFormat(name, index, source, format)
	if err != nil {
		log.Warn(i18n.List(), "list", name, "source", index+1, "format", format, "err", err)
		return
	}
	if saved {
		log.Info(i18n.List(), "list", name, "source", index+1, "format", format, "saved", true)
	}
}
