package engine

import (
	"errors"

	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

// Startup is the OS service that launches JumpWay at startup: a login item of the user on macOS, a system service on
// Linux and Windows, as package daemon installs it.
type Startup interface {
	// Supported tells whether this system has a service manager to install the service with.
	Supported() bool
	// Installed tells whether the service is installed.
	Installed() bool
	// Install installs the service, and Remove removes it; each does nothing when there is nothing to do.
	Install() error
	Remove() error
}

// errNoStartup refuses a launch at startup where JumpWay cannot have one.
var errNoStartup = errors.New("launching at startup is not offered here")

// readStartup finds whether JumpWay can launch at startup here, and whether it does, for the status.
func (e *Engine) readStartup() {
	var state api.Startup
	if e.startup != nil && e.startup.Supported() {
		state = api.Startup{Supported: true, Enabled: e.startup.Installed()}
	}
	e.mu.Lock()
	e.startupState = state
	e.mu.Unlock()
}

// setStartup installs the OS service that launches JumpWay at startup, or removes it, then tells the observer what
// it finds. The error is the service manager's, logged.
func (e *Engine) setStartup(enabled bool) error {
	if e.startup == nil {
		return errNoStartup
	}
	log.Info(i18n.LaunchAtStartup(), "enabled", enabled)
	var err error
	if enabled {
		err = e.startup.Install()
	} else {
		err = e.startup.Remove()
	}
	e.readStartup()
	e.updateStatus()
	return err
}
