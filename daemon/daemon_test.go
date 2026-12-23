package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"

	"github.com/kardianos/service"
	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/settings"
)

type fakeService struct {
	service.Service
	installed, running bool
	calls              []string
	program            service.Interface
	keepAliveErr       error
	// installErr and uninstallErr are what Install and Uninstall fail with, leaving the service as it is.
	installErr, uninstallErr error
}

func (f *fakeService) Status() (service.Status, error) {
	f.calls = append(f.calls, "status")
	switch {
	case !f.installed:
		return service.StatusUnknown, service.ErrNotInstalled
	case f.running:
		return service.StatusRunning, nil
	}
	return service.StatusStopped, nil
}

func (f *fakeService) Install() error {
	f.calls = append(f.calls, "install")
	if f.installErr != nil {
		return f.installErr
	}
	f.installed = true
	return nil
}

func (f *fakeService) Uninstall() error {
	f.calls = append(f.calls, "uninstall")
	if f.uninstallErr != nil {
		return f.uninstallErr
	}
	f.installed = false
	return nil
}

func (f *fakeService) Start() error {
	f.calls = append(f.calls, "start")
	f.running = true
	return nil
}

func (f *fakeService) Stop() error {
	f.calls = append(f.calls, "stop")
	f.running = false
	return nil
}

type fakeSystem struct {
	configs []*service.Config
}

func (*fakeSystem) String() string    { return "fake" }
func (*fakeSystem) Detect() bool      { return true }
func (*fakeSystem) Interactive() bool { return true }

func (s *fakeSystem) New(program service.Interface, c *service.Config) (service.Service, error) {
	s.configs = append(s.configs, c)
	return &fakeService{program: program}, nil
}

// Run runs the program as a service manager would: started, then stopped.
func (f *fakeService) Run() error {
	f.calls = append(f.calls, "run")
	if err := f.program.Start(f); err != nil {
		return err
	}
	return f.program.Stop(f)
}

func useFake(t *testing.T, installed, running bool) *fakeService {
	fake := &fakeService{installed: installed, running: running}
	previous, previousLogs := globalDaemon, logDirectory
	previousApply, previousRemove := applyKeepAlive, removeKeepAlive
	logs := filepath.Join(t.TempDir(), "logs")
	globalDaemon, logDirectory = func() (service.Service, error) { return fake, nil }, func() string { return logs }
	applyKeepAlive = func(name string, user bool) (bool, error) {
		if name != jumpway.AppName || user != (runtime.GOOS == "darwin") {
			t.Errorf("keepalive.Apply(%q, %v)", name, user)
		}
		fake.calls = append(fake.calls, "keepalive")
		return true, fake.keepAliveErr
	}
	removeKeepAlive = func(name string) error {
		if name != jumpway.AppName {
			t.Errorf("keepalive.Remove(%q)", name)
		}
		fake.calls = append(fake.calls, "unkeep")
		return nil
	}
	t.Cleanup(func() {
		globalDaemon, logDirectory = previous, previousLogs
		applyKeepAlive, removeKeepAlive = previousApply, previousRemove
	})
	return fake
}

func useSystems(t *testing.T, systems ...service.System) {
	previous, previousDaemon := service.AvailableSystems(), globalDaemon
	service.ChooseSystem(systems...)
	globalDaemon = sync.OnceValues(newDaemon)
	t.Cleanup(func() {
		service.ChooseSystem(previous...)
		globalDaemon = previousDaemon
	})
}

func TestInstallCreatesLogDirectory(t *testing.T) {
	useFake(t, false, false)
	Install()
	if _, err := os.Stat(logDirectory()); err != nil {
		t.Fatal(err)
	}
}

func TestIsInstalled(t *testing.T) {
	for _, tt := range []struct {
		name               string
		installed, running bool
		want               bool
	}{
		{"missing", false, false, false},
		{"stopped", true, false, true},
		{"running", true, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fake := useFake(t, tt.installed, tt.running)
			if got := IsInstalled(); got != tt.want || !reflect.DeepEqual(fake.calls, []string{"status"}) {
				t.Fatalf("IsInstalled() = %v, calls = %q, want %v", got, fake.calls, tt.want)
			}
		})
	}
}

// install and remove are Install and Remove for a table of actions, which have no result.
func install() { _ = Install() }
func remove()  { _ = Remove() }

func TestManagerCalls(t *testing.T) {
	for _, tt := range []struct {
		name               string
		action             func()
		installed, running bool
		want               []string
	}{
		{"install missing", install, false, false, []string{"status", "install", "keepalive"}},
		{"install stopped", install, true, false, []string{"status", "keepalive"}},
		{"install running", install, true, true, []string{"status", "keepalive"}},

		{"start stopped", startService, true, false, []string{"status", "start"}},
		{"start running", startService, true, true, []string{"status"}},
		{"stop missing", stopService, false, false, []string{"status"}},
		{"stop stopped", stopService, true, false, []string{"status"}},
		{"stop running", stopService, true, true, []string{"status", "stop"}},
		{"remove missing", remove, false, false, []string{"status"}},
		{"remove stopped", remove, true, false, []string{"status", "unkeep", "uninstall"}},
		{"remove running", remove, true, true, []string{"status", "unkeep", "uninstall"}},
		{"status missing", logStatus, false, false, []string{"status"}},
		{"status running", logStatus, true, true, []string{"status"}},
		{"run start missing", func() { Exec("start") }, false, false, []string{"status", "install", "keepalive", "status", "start"}},
		{"run start stopped", func() { Exec("start") }, true, false, []string{"status", "keepalive", "status", "start"}},
		{"run remove running", func() { Exec("remove") }, true, true, []string{"status", "stop", "status", "unkeep", "uninstall"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fake := useFake(t, tt.installed, tt.running)
			tt.action()
			if !reflect.DeepEqual(fake.calls, tt.want) {
				t.Fatalf("calls = %q, want %q", fake.calls, tt.want)
			}
		})
	}
}

func TestRefresh(t *testing.T) {
	for _, tt := range []struct {
		name                     string
		user, service, installed bool
		want                     []string
	}{
		{"login item missing", true, false, false, []string{"status"}},
		{"login item", true, false, true, []string{"status", "keepalive"}},
		{"system service itself", false, true, true, []string{"status", "keepalive"}},
		{"system service missing", false, true, false, []string{"status"}},
		{"tray beside a system service", false, false, true, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fake := useFake(t, tt.installed, tt.installed)
			previousUser, previousService := userService, runAsService
			userService, runAsService = tt.user, func() bool { return tt.service }
			t.Cleanup(func() { userService, runAsService = previousUser, previousService })
			// useFake checks the user service flag that Apply gets against the OS.
			applyKeepAlive = func(string, bool) (bool, error) {
				fake.calls = append(fake.calls, "keepalive")
				return true, nil
			}
			Refresh()
			if !reflect.DeepEqual(fake.calls, tt.want) {
				t.Fatalf("calls = %q, want %q", fake.calls, tt.want)
			}
		})
	}
}

func TestInstallAndRemoveReturnTheServiceManagersError(t *testing.T) {
	fake := useFake(t, false, false)
	fake.installErr = errors.New("permission denied")
	if err := Install(); !errors.Is(err, fake.installErr) {
		t.Fatalf("Install() = %v, want %v", err, fake.installErr)
	}
	fake = useFake(t, true, false)
	fake.uninstallErr = errors.New("permission denied")
	if err := Remove(); !errors.Is(err, fake.uninstallErr) {
		t.Fatalf("Remove() = %v, want %v", err, fake.uninstallErr)
	}
	// Nothing to remove is no failure.
	useFake(t, false, false)
	if err := Remove(); err != nil {
		t.Fatalf("Remove() of no service = %v", err)
	}
}

func TestStartup(t *testing.T) {
	fake := useFake(t, false, false)
	var startup Startup
	if !startup.Supported() || startup.Installed() {
		t.Fatalf("Supported() = %v, Installed() = %v; want a service manager without the service", startup.Supported(), startup.Installed())
	}
	if err := startup.Install(); err != nil || !fake.installed || !startup.Installed() {
		t.Fatalf("Install() = %v, installed = %v", err, fake.installed)
	}
	if err := startup.Remove(); err != nil || fake.installed || startup.Installed() {
		t.Fatalf("Remove() = %v, installed = %v", err, fake.installed)
	}
}

func TestInstallStillStartsWhenKeepAliveFails(t *testing.T) {
	fake := useFake(t, false, false)
	fake.keepAliveErr = errors.New("permission denied")
	Exec("start")
	if want := []string{"status", "install", "keepalive", "status", "start"}; !reflect.DeepEqual(fake.calls, want) {
		t.Fatalf("calls = %q, want %q", fake.calls, want)
	}
}

func TestNewDaemonOnDemand(t *testing.T) {
	system := &fakeSystem{}
	useSystems(t, system)
	dir, err := settings.DefaultDir()
	if err != nil {
		t.Fatal(err)
	}
	logs := filepath.Join(dir, "logs")
	want := &service.Config{
		Name:        jumpway.AppName,
		DisplayName: jumpway.AppName,
		Description: jumpway.AppDescription,
		Option: service.KeyValue{
			"UserService":  runtime.GOOS == "darwin",
			"RunAtLoad":    true,
			"KeepAlive":    false,
			"LogDirectory": logs,
		},
	}
	IsInstalled()
	IsInstalled()
	if len(system.configs) != 1 {
		t.Fatalf("created %d services for two queries", len(system.configs))
	}
	if !reflect.DeepEqual(system.configs[0], want) || logDirectory() != logs {
		t.Fatalf("config = %+v, log directory = %q", *system.configs[0], logDirectory())
	}
}

func TestNoServiceSystem(t *testing.T) {
	useSystems(t)
	stopService()
	if err := Remove(); err != nil {
		t.Fatalf("Remove() without a service manager = %v", err)
	}
	if Supported() {
		t.Fatal("Supported() without a service manager")
	}
	if IsInstalled() {
		t.Fatal("IsInstalled() without a service manager")
	}
	if _, err := globalDaemon(); !errors.Is(err, service.ErrNoServiceSystemDetected) {
		t.Fatalf("initialization error = %v", err)
	}
}

func TestRunStartsThenStops(t *testing.T) {
	system := &fakeSystem{}
	useSystems(t, system)
	var calls []string
	err := Run(func() error {
		calls = append(calls, "start")
		return nil
	}, func() { calls = append(calls, "stop") })
	if err != nil || !reflect.DeepEqual(calls, []string{"start", "stop"}) {
		t.Fatalf("Run = %v, calls = %q", err, calls)
	}
	if len(system.configs) != 1 || system.configs[0].Name != jumpway.AppName {
		t.Fatalf("service configs = %+v", system.configs)
	}

	failed := errors.New("tt start failed")
	calls = nil
	if err := Run(func() error { return failed }, func() { calls = append(calls, "stop") }); !errors.Is(err, failed) || len(calls) != 0 {
		t.Fatalf("Run with a failing start = %v, calls = %q", err, calls)
	}
}
