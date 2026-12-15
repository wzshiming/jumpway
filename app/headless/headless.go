// Package headless runs JumpWay without a desktop: the runtime of package engine and its web UI, with no tray, no
// desktop alerts and the system proxy left alone, as the OS service does.
package headless

import (
	"github.com/wzshiming/elevate"
	"path/filepath"

	"github.com/wzshiming/jumpway/app/web"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

// Server is the runtime and web UI of the config in a store.
type Server struct {
	store  *config.Store
	engine *engine.Engine
	// logDir, unless empty, is where the log is written.
	logDir string
}

// New returns the server of the config in store, which logs under its directory and starts the TUN and TPROXY helpers
// with launcher, see engine.Options.
func New(store *config.Store, launcher elevate.Launcher) *Server {
	return &Server{
		store:  store,
		engine: engine.New(store, engine.Options{NoSystemProxy: true, Launcher: launcher}),
		logDir: filepath.Join(store.Dir(), "logs"),
	}
}

// Engine is the server's runtime.
func (s *Server) Engine() *engine.Engine { return s.engine }

// Start logs to a new file, creates the config unless it exists, and applies it, serving the web UI it configures;
// it does not wait for the rules to listen.
func (s *Server) Start() error {
	log.DisableAlerts()
	if s.logDir != "" {
		if _, err := log.RedirectDir(s.logDir); err != nil {
			log.Error(err, i18n.RedirectLog())
			return err
		}
	}
	if err := s.engine.Init(); err != nil {
		log.Error(err, i18n.InitConfig())
		return err
	}
	s.engine.SetWebHandler(web.NewRuntimeHandler(s.store, s.engine, s.engine.Metrics(), s.engine.Geo()))
	s.engine.Start()
	return nil
}

// Stop stops the rules, the capture and the web UI, waits for the rules to exit, and closes the log file.
func (s *Server) Stop() {
	s.engine.Stop()
	s.engine.Wait()
	if s.logDir != "" {
		log.Close()
	}
}
