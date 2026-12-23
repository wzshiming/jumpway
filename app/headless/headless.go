// Package headless runs JumpWay without a desktop: the controller of package control, its runtime and its web UI, with no tray, no
// desktop alerts and the system proxy left alone, as the OS service does.
package headless

import (
	"context"
	"path/filepath"
	"time"

	"github.com/wzshiming/jumpway/app/boot"
	"github.com/wzshiming/jumpway/app/control"
	"github.com/wzshiming/jumpway/daemon"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/settings"
)

// Server is the runtime and web UI of the config in a store.
type Server struct {
	store   *settings.Store
	control *control.Controller
	// logDir, unless empty, is where the log is written.
	logDir string
	// waitRules waits for the rules that the controller stopped to exit.
	waitRules func()
	// runDir, unless empty, is where keepalive records whether the run ends cleanly, to back off from failures in a
	// row.
	runDir string
	// stopWatchdog stops the watchdog of the controller.
	stopWatchdog context.CancelFunc
}

// New returns the server of the config in store, which logs under its directory.
func New(store *settings.Store) *Server {
	c := control.New(store, control.Options{NoSystemProxy: true, Startup: daemon.Startup{}})
	return &Server{
		store:     store,
		control:   c,
		logDir:    filepath.Join(store.Dir(), "logs"),
		waitRules: c.Wait,
		runDir:    store.Dir(),
	}
}

// Start logs to a new file, creates the config unless it exists, and applies it, serving the web UI it configures;
// it does not wait for the rules to listen.
func (s *Server) Start() error {
	log.DisableAlerts()
	_, stopWatchdog, err := boot.Start(s.store, s.control, s.logDir)
	if err != nil {
		return err
	}
	s.stopWatchdog = stopWatchdog
	if s.runDir != "" {
		s.control.StartAfterFailures(s.runDir)
	} else {
		s.control.Start()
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
	s.control.Stop()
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
		boot.End(s.runDir)
	}
	if s.logDir != "" {
		if err := log.Close(); err != nil {
			// The log writes to stderr once closed.
			log.Warn("Close the log file", "err", err)
		}
	}
}
