package control

import (
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/settings"
)

// ttStartup is an OS service that launches JumpWay at startup, installed and removed in memory.
type ttStartup struct {
	mu          sync.Mutex
	unsupported bool
	installed   bool
	// err is what Install and Remove fail with, leaving the service as it is.
	err   error
	calls []string
}

func (s *ttStartup) Supported() bool { return !s.unsupported }

func (s *ttStartup) Installed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.installed
}

func (s *ttStartup) Install() error { return s.change("install", true) }
func (s *ttStartup) Remove() error  { return s.change("remove", false) }

func (s *ttStartup) change(call string, installed bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, call)
	if s.err != nil {
		return s.err
	}
	s.installed = installed
	return nil
}

// called are the calls to Install and Remove, in order.
func (s *ttStartup) called() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...)
}

// ttUpdates counts the status changes an observer is told of.
type ttUpdates struct{ updates atomic.Int32 }

func (*ttUpdates) Rebuild() error { return nil }
func (o *ttUpdates) Update()      { o.updates.Add(1) }

func TestSetStartup(test *testing.T) {
	startup := &ttStartup{}
	app := newTestApp(test, &settings.Settings{})
	app.startup = startup
	observer := &ttUpdates{}
	app.SetObserver(observer)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if got := app.Status().Startup; got != (appapi.Startup{Supported: true}) {
		test.Fatalf("startup before installing = %+v", got)
	}

	if err := app.SetStartup(true); err != nil {
		test.Fatal(err)
	}
	if got := app.Status().Startup; got != (appapi.Startup{Supported: true, Enabled: true}) {
		test.Fatalf("startup after installing = %+v", got)
	}
	// The tray is told, to check its item.
	if observer.updates.Load() == 0 {
		test.Fatal("the observer was not told of the launch at startup")
	}

	startup.err = errors.New("permission denied")
	if err := app.SetStartup(false); !errors.Is(err, startup.err) {
		test.Fatalf("SetStartup(false) = %v, want the service manager's error", err)
	}
	if got := app.Status().Startup; !got.Enabled {
		test.Fatalf("a failed removal shows the service removed: %+v", got)
	}

	startup.err = nil
	if err := app.SetStartup(false); err != nil {
		test.Fatal(err)
	}
	if got := app.Status().Startup; got != (appapi.Startup{Supported: true}) {
		test.Fatalf("startup after removing = %+v", got)
	}
	if want := []string{"install", "remove", "remove"}; !reflect.DeepEqual(startup.called(), want) {
		test.Fatalf("calls = %q, want %q", startup.called(), want)
	}
}

func TestStartupInstalledElsewhereShowsAfterAReload(test *testing.T) {
	startup := &ttStartup{}
	app := newTestApp(test, &settings.Settings{})
	app.startup = startup
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	// As `jumpway install` would.
	startup.mu.Lock()
	startup.installed = true
	startup.mu.Unlock()
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if got := app.Status().Startup; got != (appapi.Startup{Supported: true, Enabled: true}) {
		test.Fatalf("startup after a reload = %+v", got)
	}
}

func TestSetStartupRefusedWhereNotOffered(test *testing.T) {
	for name, startup := range map[string]Startup{
		"no startup":         nil,
		"no service manager": &ttStartup{unsupported: true},
	} {
		test.Run(name, func(test *testing.T) {
			app := newTestApp(test, &settings.Settings{})
			app.startup = startup
			if err := app.Reload(); err != nil {
				test.Fatal(err)
			}
			if got := app.Status().Startup; got != (appapi.Startup{}) {
				test.Fatalf("startup = %+v, want it not offered", got)
			}
			if err := app.SetStartup(true); !errors.Is(err, errNoStartup) {
				test.Fatalf("SetStartup(true) = %v, want it refused", err)
			}
			if fake, ok := startup.(*ttStartup); ok && len(fake.called()) != 0 {
				test.Fatalf("a refused launch at startup called %q", fake.called())
			}
		})
	}
}
