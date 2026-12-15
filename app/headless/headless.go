// Package headless runs JumpWay without a desktop: the runtime of package engine and its web UI, with no tray, no
// desktop alerts and the system proxy left alone, as the OS service does.
package headless

import (
	"context"
	"path/filepath"
	"time"

	"github.com/wzshiming/elevate"

	"github.com/wzshiming/jumpway/app/web"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/watchdog"
)

// Server is the runtime and web UI of the config in a store.
type Server struct {
	store  *config.Store
	engine *engine.Engine
	// logDir, unless empty, is where the log is written.
	logDir string
	// waitRules waits for the rules that the engine stopped to exit.
	waitRules func()
	// runDir, unless empty, is where keepalive records whether the run ends cleanly, to back off from failures in a
	// row.
	runDir string
	// stopWatchdog stops the watchdog of the engine.
	stopWatchdog context.CancelFunc
}

// New returns the server of the config in store, which logs under its directory and starts the TUN and TPROXY helpers
// with launcher, see engine.Options.
func New(store *config.Store, launcher elevate.Launcher) *Server {
	e := engine.New(store, engine.Options{NoSystemProxy: true, Launcher: launcher})
	return &Server{
		store:     store,
		engine:    e,
		logDir:    filepath.Join(store.Dir(), "logs"),
		waitRules: e.Wait,
		runDir:    store.Dir(),
	}
}

// Start logs to a new file, creates the config unless it exists, and applies it, serving the web UI it configures;
// it does not wait for the rules to listen.
func (s *Server) Start() error {
	log.DisableAlerts()
	if s.logDir != "" {
		if _, err := log.RedirectDir(s.logDir); err != nil {
			log.Error(err, i18n.RedirectLog())
			return err
		}
		log.KeepCrashes(s.logDir)
	}
	if err := s.engine.Init(); err != nil {
		log.Error(err, i18n.InitConfig())
		return err
	}
	s.engine.SetWebHandler(web.NewRuntimeHandler(s.store, s.engine, s.engine.Metrics(), s.engine.Geo()))
	ctx, cancel := context.WithCancel(context.Background())
	s.stopWatchdog = cancel
	go watchdog.Run(ctx, s.engine.Probes()...)
	if s.runDir != "" {
		s.engine.StartAfterFailures(s.runDir)
	} else {
		s.engine.Start()
	}
	return nil
}

// stopTimeout is how long Stop waits for the rules to exit. A rule that takes longer must not keep the service from
// stopping, which the service manager would end by killing it, and so take for a failure. It is a variable so that
// tests can shorten it.
var stopTimeout = 10 * time.Second

// Stop stops the rules, the capture and the web UI, waits for the rules to exit, for stopTimeout at most, and closes
// the log file.
func (s *Server) Stop() {
	if s.stopWatchdog != nil {
		s.stopWatchdog()
	}
	s.engine.Stop()
	exited := make(chan struct{})
	go func() {
		s.waitRules()
		close(exited)
	}()
	select {
	case <-exited:
	case <-time.After(stopTimeout):
		log.Warn("Stop without waiting for the rules any longer", "waited", stopTimeout)
	}
	if s.runDir != "" {
		if err := keepalive.End(s.runDir); err != nil {
			log.Warn("Record the clean exit", "err", err)
		}
	}
	if s.logDir != "" {
		if err := log.Close(); err != nil {
			// The log writes to stderr once closed.
			log.Warn("Close the log file", "err", err)
		}
	}
}
