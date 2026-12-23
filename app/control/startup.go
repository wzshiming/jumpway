package control

import (
	"errors"

	"github.com/wzshiming/jumpway/app/appapi"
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
func (c *Controller) readStartup() {
	var state appapi.Startup
	if c.startup != nil && c.startup.Supported() {
		state = appapi.Startup{Supported: true, Enabled: c.startup.Installed()}
	}
	c.mu.Lock()
	c.startupState = state
	c.mu.Unlock()
}

// setStartup installs the OS service that launches JumpWay at startup, or removes it, then tells the observer what
// it finds. The error is the service manager's, logged.
func (c *Controller) setStartup(enabled bool) error {
	if c.startup == nil {
		return errNoStartup
	}
	log.Info(i18n.LaunchAtStartup(), "enabled", enabled)
	var err error
	if enabled {
		err = c.startup.Install()
	} else {
		err = c.startup.Remove()
	}
	c.readStartup()
	c.updateStatus()
	return err
}
