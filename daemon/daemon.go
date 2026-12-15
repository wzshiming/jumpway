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
	"github.com/wzshiming/jumpway/log"
)

var (
	globalDaemon = sync.OnceValues(newDaemon)
	logDirectory string
)

// HeadlessCommand is the command line argument that runs JumpWay without a tray: the runtime and its web UI.
const HeadlessCommand = "headless"

// serviceArguments are the arguments the OS service runs JumpWay with. On Linux and Windows it is a system service with
// no desktop, so it runs headless; on macOS it is a login item of the user's session, so it runs as JumpWay started
// without a command does: with the tray, unless the config's tray is false.
func serviceArguments(goos string) []string {
	if goos == "darwin" {
		return nil
	}
	return []string{HeadlessCommand}
}

func serviceConfig() *service.Config {
	option := service.KeyValue{
		"UserService": runtime.GOOS == "darwin",
		"RunAtLoad":   true,
		"KeepAlive":   false,
	}
	if dir, err := config.DefaultDir(); err == nil {
		logDirectory = filepath.Join(dir, "logs")
		option["LogDirectory"] = logDirectory
	}
	return &service.Config{
		Name:        jumpway.AppName,
		DisplayName: jumpway.AppName,
		Description: jumpway.AppDescription,
		Arguments:   serviceArguments(runtime.GOOS),
		Option:      option,
	}
}

func newDaemon() (service.Service, error) {
	// nil Interface: this handle only controls the OS service, Run is never called.
	return service.New(nil, serviceConfig())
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
	svc, err := service.New(program{start: start, stop: stop}, serviceConfig())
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
		Start()
		return
	case "stop":
		Stop()
		return
	case "install":
		Install()
		return
	case "remove":
		Stop()
		Remove()
		return
	case "status":
		Status()
		return
	default:
		log.Error(nil, "Command not defined", "command", command)
		return
	}
}

func Install() {
	svc, err := globalDaemon()
	if err != nil {
		log.Error(err, "daemon install")
		return
	}
	if _, err := svc.Status(); err == nil {
		log.Info("daemon install", "status", "already installed")
		return
	}
	if logDirectory != "" {
		err = os.MkdirAll(logDirectory, 0755)
	}
	if err == nil {
		err = svc.Install()
	}
	if err != nil {
		log.Error(err, "daemon install")
		return
	}
	log.Info("daemon install", "status", "installed")
}

func Start() {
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

func Stop() {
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

func Remove() {
	svc, _, err := lookup()
	if err != nil {
		log.Info("daemon remove", "status", "not installed", "err", err)
		return
	}
	if err := svc.Uninstall(); err != nil {
		log.Error(err, "daemon remove")
		return
	}
	log.Info("daemon remove", "status", "removed")
}

func Status() {
	_, status, err := lookup()
	if err != nil && !errors.Is(err, service.ErrNotInstalled) {
		log.Error(err, "daemon status")
	}
	log.Info("daemon status", "installed", err == nil, "running", status == service.StatusRunning)
}
