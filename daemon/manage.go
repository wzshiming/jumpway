package daemon

import (
	"errors"
	"os"

	"github.com/kardianos/service"

	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
)

var (
	// applyKeepAlive and removeKeepAlive have the OS service restart JumpWay after it fails or crashes.
	applyKeepAlive  = keepalive.Apply
	removeKeepAlive = keepalive.Remove
)

// lookup returns the OS service and its status, with the error of getting either.
func lookup() (service.Service, service.Status, error) {
	svc, err := globalDaemon()
	if err != nil {
		return nil, service.StatusUnknown, err
	}
	status, err := svc.Status()
	return svc, status, err
}

// IsInstalled reports whether the OS service exists. Each call also logs "daemon status" at info level: whether the
// service is running, or the error of the lookup.
func IsInstalled() bool {
	_, status, err := lookup()
	if err != nil {
		log.Info("daemon status", "err", err)
		return false
	}
	log.Info("daemon status", "running", status == service.StatusRunning)
	return true
}

// Exec runs one service management command from the command line.
func Exec(command string) {
	switch command {
	case "start":
		_ = Install()
		startService()
	case "stop":
		stopService()
	case "install":
		_ = Install()
	case "remove":
		stopService()
		_ = Remove()
	case "status":
		logStatus()
	default:
		// A mistyped command is no failure of JumpWay: it is logged without a desktop alert.
		log.Warn("Command not defined", "command", command)
	}
}

// Supported tells whether this system has a service manager to install the OS service with.
func Supported() bool {
	_, err := globalDaemon()
	return err == nil
}

// Install installs the OS service, unless it is installed, and keeps its restart behaviour current. It logs the error
// it returns.
func Install() error {
	svc, err := globalDaemon()
	if err != nil {
		log.Error(err, "daemon install")
		return err
	}
	if _, err := svc.Status(); err == nil {
		log.Info("daemon install", "status", "already installed")
		refresh()
		return nil
	}
	if dir := logDirectory(); dir != "" {
		err = os.MkdirAll(dir, 0755)
	}
	if err == nil {
		err = svc.Install()
	}
	if err != nil {
		log.Error(err, "daemon install")
		return err
	}
	log.Info("daemon install", "status", "installed")
	refresh()
	return nil
}

// Refresh brings the restart behaviour of the OS service, when it is installed, up to date with this JumpWay, as
// after an update from one that installed it without it or with another. It changes only what differs.
//
// It does so only where this process may change the service: on macOS, whose service is a login item of the user,
// and in the system service of Linux and Windows itself, which runs as root or LocalSystem and so brings itself up
// to date when it starts. A tray of a user beside a system service leaves it alone; `jumpway install`, run with the
// privileges that installed the service, updates it too.
func Refresh() {
	if !userService && !runAsService() {
		return
	}
	if _, _, err := lookup(); err != nil {
		return
	}
	refresh()
}

// runAsService tells whether the OS service manager started this process.
var runAsService = func() bool { return !service.Interactive() }

func refresh() {
	changed, err := applyKeepAlive(jumpway.AppName, userService)
	if err != nil {
		log.Warn("Keep the service running after a failure", "err", err,
			"hint", "run `jumpway install` with the privileges that installed the service")
		return
	}
	if changed {
		log.Info("daemon keepalive", "status", "updated")
	}
}

// startService starts the installed OS service unless it runs already.
func startService() {
	svc, status, err := lookup()
	if err != nil {
		log.Error(err, "daemon start")
		return
	}
	if status == service.StatusRunning {
		log.Info("daemon start", "status", "already running")
		return
	}
	if err := svc.Start(); err != nil {
		log.Error(err, "daemon start")
		return
	}
	log.Info("daemon start", "status", "started")
}

// stopService stops the OS service if it runs.
func stopService() {
	svc, status, err := lookup()
	if err != nil || status != service.StatusRunning {
		log.Info("daemon stop", "status", "not running", "err", err)
		return
	}
	if err := svc.Stop(); err != nil {
		log.Error(err, "daemon stop")
		return
	}
	log.Info("daemon stop", "status", "stopped")
}

// Remove uninstalls the OS service, unless it is not installed. It logs the error it returns.
func Remove() error {
	svc, _, err := lookup()
	if err != nil {
		log.Info("daemon remove", "status", "not installed", "err", err)
		if svc == nil || errors.Is(err, service.ErrNotInstalled) {
			// No service manager, or no service: there is nothing to remove.
			return nil
		}
		return err
	}
	if err := removeKeepAlive(jumpway.AppName); err != nil {
		log.Warn("daemon remove", "keepalive", err)
	}
	if err := svc.Uninstall(); err != nil {
		log.Error(err, "daemon remove")
		return err
	}
	log.Info("daemon remove", "status", "removed")
	return nil
}

// logStatus logs whether the OS service is installed and whether it runs.
func logStatus() {
	_, status, err := lookup()
	if err != nil && !errors.Is(err, service.ErrNotInstalled) {
		log.Error(err, "daemon status")
	}
	log.Info("daemon status", "installed", err == nil, "running", status == service.StatusRunning)
}

// Startup launches JumpWay at startup through the OS service, a login item on macOS and a system service elsewhere,
// as control.Options.Startup takes it.
type Startup struct{}

func (Startup) Supported() bool { return Supported() }
func (Startup) Installed() bool { return IsInstalled() }
func (Startup) Install() error  { return Install() }
func (Startup) Remove() error   { return Remove() }
