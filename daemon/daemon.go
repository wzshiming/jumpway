package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/kardianos/service"
	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
)

var (
	globalDaemon = sync.OnceValues(newDaemon)

	// logDirectory is where the OS service writes JumpWay's output; tests replace it.
	logDirectory = defaultLogDirectory

	// applyKeepAlive and removeKeepAlive have the OS service restart JumpWay after it fails or crashes.
	applyKeepAlive  = keepalive.Apply
	removeKeepAlive = keepalive.Remove
)

// userService tells whether the OS service is a login item of the user's session rather than a system service.
var userService = runtime.GOOS == "darwin"

// NoDesktop tells whether JumpWay runs as a system service of Linux or Windows, which has no desktop to show a tray
// on. The service of macOS is a login item of the user's session, which has one.
func NoDesktop() bool { return runtime.GOOS != "darwin" && !service.Interactive() }

// defaultLogDirectory is the logs directory of JumpWay's config directory, or empty when there is none.
func defaultLogDirectory() string {
	dir, err := config.DefaultDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "logs")
}

// serviceConfig is the OS service that runs JumpWay, writing its output to logDir unless it is empty.
func serviceConfig(logDir string) *service.Config {
	option := service.KeyValue{
		"UserService": userService,
		"RunAtLoad":   true,
		// keepalive replaces it after the install with a KeepAlive that restarts JumpWay only after a failure, so
		// that a Quit from the tray stays quit.
		"KeepAlive": false,
	}
	if logDir != "" {
		option["LogDirectory"] = logDir
	}
	return &service.Config{
		Name:        jumpway.AppName,
		DisplayName: jumpway.AppName,
		Description: jumpway.AppDescription,
		Option:      option,
	}
}

func newDaemon() (service.Service, error) {
	// nil Interface: this handle only controls the OS service, Run is never called.
	return service.New(nil, serviceConfig(logDirectory()))
}

// program runs start and stop as the OS service's program.
type program struct {
	start func() error
	stop  func()
}

func (p program) Start(service.Service) error { return p.start() }

func (p program) Stop(service.Service) error {
	p.stop()
	return nil
}

// Run calls start, then stop when the OS service manager stops the service or, run from a terminal, on an interrupt
// or termination signal. start must not block.
func Run(start func() error, stop func()) error {
	svc, err := service.New(program{start: start, stop: stop}, serviceConfig(logDirectory()))
	if err != nil {
		return err
	}
	return svc.Run()
}

func lookup() (service.Service, service.Status, error) {
	svc, err := globalDaemon()
	if err != nil {
		return nil, service.StatusUnknown, err
	}
	status, err := svc.Status()
	return svc, status, err
}

// IsInstalled reports whether the OS service exists; it logs, but does not return, whether it is running.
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
		Install()
		startService()
	case "stop":
		stopService()
	case "install":
		Install()
	case "remove":
		stopService()
		Remove()
	case "status":
		logStatus()
	default:
		// A mistyped command is no failure of JumpWay: it is logged without a desktop alert.
		log.Warn("Command not defined", "command", command)
	}
}

// Install installs the OS service, unless it is installed, and keeps its restart behaviour current.
func Install() {
	svc, err := globalDaemon()
	if err != nil {
		log.Error(err, "daemon install")
		return
	}
	if _, err := svc.Status(); err == nil {
		log.Info("daemon install", "status", "already installed")
		refresh()
		return
	}
	if dir := logDirectory(); dir != "" {
		err = os.MkdirAll(dir, 0755)
	}
	if err == nil {
		err = svc.Install()
	}
	if err != nil {
		log.Error(err, "daemon install")
		return
	}
	log.Info("daemon install", "status", "installed")
	refresh()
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

// Remove uninstalls the OS service.
func Remove() {
	svc, _, err := lookup()
	if err != nil {
		log.Info("daemon remove", "status", "not installed", "err", err)
		return
	}
	if err := removeKeepAlive(jumpway.AppName); err != nil {
		log.Warn("daemon remove", "keepalive", err)
	}
	if err := svc.Uninstall(); err != nil {
		log.Error(err, "daemon remove")
		return
	}
	log.Info("daemon remove", "status", "removed")
}

// logStatus logs whether the OS service is installed and whether it runs.
func logStatus() {
	_, status, err := lookup()
	if err != nil && !errors.Is(err, service.ErrNotInstalled) {
		log.Error(err, "daemon status")
	}
	log.Info("daemon status", "installed", err == nil, "running", status == service.StatusRunning)
}
