package daemon

import (
	"path/filepath"
	"runtime"
	"sync"

	"github.com/kardianos/service"

	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/appimage"
	"github.com/wzshiming/jumpway/config"
)

var (
	// globalDaemon is the handle that controls the OS service, made on first use.
	globalDaemon = sync.OnceValues(newDaemon)

	// logDirectory is where the OS service writes JumpWay's output; tests replace it.
	logDirectory = defaultLogDirectory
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

// serviceConfig is the OS service that runs JumpWay, writing its output to logDir unless it is empty: this executable,
// or the AppImage it runs from.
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
		// The AppImage JumpWay runs from, as its mount goes away with this process; empty, outside an AppImage, is
		// this executable.
		Executable: appimage.File(),
		Option:     option,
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
