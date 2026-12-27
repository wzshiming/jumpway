package control

import (
	"slices"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/settings"
)

func TestStartTurnsTheSystemProxyOffUnlessLeftAlone(test *testing.T) {
	for _, scenario := range []struct {
		name    string
		options Options
		want    []string
	}{
		{name: "tray", want: []string{""}},
		{name: "headless", options: Options{NoSystemProxy: true}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			recorded := ttRecordSystemProxy(test)
			store := settings.NewStore(test.TempDir())
			if err := store.Save(&settings.Settings{}); err != nil {
				test.Fatal(err)
			}
			e := New(store, scenario.options)
			if err := e.Init(); err != nil {
				test.Fatal(err)
			}
			test.Cleanup(func() {
				e.Stop()
				e.Wait()
			})
			e.Start()
			deadline := time.Now().Add(5 * time.Second)
			for !e.Status().Running {
				if time.Now().After(deadline) {
					test.Fatalf("the web UI never listened: %+v", e.Status())
				}
				time.Sleep(10 * time.Millisecond)
			}
			if calls := recorded(); !slices.Equal(calls, scenario.want) {
				test.Fatalf("system proxy calls = %q, want %q", calls, scenario.want)
			}
		})
	}
}

// TestReappliedRebuildsTheTray checks that the runtime applying its configuration again by itself, as a capture that
// failed has it do, puts the system proxy back where the rules moved and has the tray rebuilt.
func TestReappliedRebuildsTheTray(test *testing.T) {
	recorded := ttRecordSystemProxy(test)
	app, runtime := ttFakeApp(api.Rule{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true})
	app.actions = make(chan func())
	app.startWorker()
	observer := &ttObserver{}
	app.SetObserver(observer)
	_ = app.doSync(func() error { app.selectSystemProxy("alpha"); return nil })
	runtime.setRules(api.Rule{Name: "alpha", Address: "127.0.0.1:1197", HTTP: true})
	runtimeObserver{app}.Reapplied(nil)
	_ = app.doSync(func() error { return nil })
	if calls := recorded(); !slices.Equal(calls, []string{"127.0.0.1:1097", "127.0.0.1:1197"}) || observer.rebuilds.Load() != 1 {
		test.Fatalf("system proxy calls %q, %d rebuilds", calls, observer.rebuilds.Load())
	}
	app.Stop()
	runtimeObserver{app}.Reapplied(nil)
	_ = app.doSync(func() error { return nil })
	if observer.rebuilds.Load() != 1 {
		test.Fatal("the tray was rebuilt after Stop")
	}
}
