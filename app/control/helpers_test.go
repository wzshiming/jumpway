package control

import (
	"net"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/app/supervisor/supervisortest"
	"github.com/wzshiming/jumpway/app/web"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"

	// The local network the rules and the web UI listen on, as cmd/jumpway registers it.
	_ "github.com/wzshiming/permuteproxy/protocols/all"
)

func TestMain(m *testing.M) {
	supervisortest.Main()
	os.Exit(m.Run())
}

// ttWait is how long the tests wait for what happens in the background.
const ttWait = 10 * time.Second

// newTestApp returns the controller of conf, serving its web UI, stopped when the test ends.
func newTestApp(test *testing.T, conf *settings.Settings) *Controller {
	test.Helper()
	store := settings.NewStore(test.TempDir())
	if err := store.Save(conf); err != nil {
		test.Fatal(err)
	}
	app := New(store, Options{})
	app.SetWebHandler(web.NewRuntimeHandler(store, app, app.Prober(), app.runtime.Traffic(), app))
	if err := app.Init(); err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() {
		app.Stop()
		app.Wait()
	})
	return app
}

func ttWaitUntil(test *testing.T, what string, ready func() bool) {
	test.Helper()
	deadline := time.Now().Add(ttWait)
	for !ready() {
		if time.Now().After(deadline) {
			test.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func ttWaitStatus(test *testing.T, app *Controller, ready func(appapi.Status) bool) appapi.Status {
	test.Helper()
	var status appapi.Status
	ttWaitUntil(test, "the status to converge", func() bool {
		status = app.Status()
		return ready(status)
	})
	return status
}

func occupyPort(test *testing.T) net.Listener {
	test.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { listener.Close() })
	return listener
}

func assertListenerClosed(test *testing.T, address string) {
	test.Helper()
	connection, err := net.DialTimeout("tcp", address, 100*time.Millisecond)
	if err == nil {
		connection.Close()
		test.Errorf("stale listener at %s", address)
	}
}

// fakeRuntime is a Runtime that runs rules, each at the address it has, and nothing else.
type fakeRuntime struct {
	Runtime
	mu    sync.Mutex
	rules []api.Rule
	// tunRule is the rule the TUN runs from.
	tunRule string
	stopped bool
	// resumed is what Resumed tells, replaces what Replaces does and serves what Serves does, and left is set by Leave.
	resumed, replaces, serves, left bool
}

func (r *fakeRuntime) setRules(rules ...api.Rule) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rules = rules
}

func (r *fakeRuntime) Snapshot() api.Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return api.Snapshot{Rules: slices.Clone(r.rules), TUNRule: r.tunRule}
}

func (r *fakeRuntime) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopped = true
}

func (r *fakeRuntime) Resumed() bool { return r.resumed }

func (r *fakeRuntime) Replaces() bool { return r.replaces }

func (r *fakeRuntime) Serves() bool { return r.serves }

func (r *fakeRuntime) Apply(*config.Config) error { return nil }

func (r *fakeRuntime) Leave() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.left = true
}

func (r *fakeRuntime) Wait() {}

// ttFakeApp is a controller of a runtime that runs rules, without a store.
func ttFakeApp(rules ...api.Rule) (*Controller, *fakeRuntime) {
	runtime := &fakeRuntime{rules: rules}
	app := &Controller{}
	app.use(runtime)
	return app, runtime
}
