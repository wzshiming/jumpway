package engine

import (
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"
)

// ttRecordSystemProxy has setSystemProxy, for the rest of the test, record the addresses it is given instead of
// changing the system's proxy; the function it returns reports them so far.
func ttRecordSystemProxy(test *testing.T) func() []string {
	var mu sync.Mutex
	var calls []string
	previous := setSystemProxy
	setSystemProxy = func(address string) {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, address)
	}
	test.Cleanup(func() { setSystemProxy = previous })
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(calls)
	}
}

func TestSystemProxySelectionReload(test *testing.T) {
	app := &Engine{
		systemProxyRule: "alpha",
		rules: []*ruleState{
			{name: "alpha", address: "127.0.0.1:1097", http: true},
			{name: "beta", address: "127.0.0.1:1099", http: true},
		},
	}
	address, changed, removed := app.syncSystemProxySelection()
	if address != "127.0.0.1:1097" || !changed || removed != "" || app.Snapshot().SystemProxyRule != "alpha" {
		test.Fatalf("initial selection = %q, %v, %q", address, changed, removed)
	}
	if _, changed, _ := app.syncSystemProxySelection(); changed {
		test.Fatal("unchanged address reapplied")
	}
	app.rules[0].address = "127.0.0.1:1197"
	if address, changed, _ := app.syncSystemProxySelection(); address != "127.0.0.1:1197" || !changed || app.systemProxyRule != "alpha" {
		test.Fatalf("moved selection = %q, %v", address, changed)
	}
	app.rules = app.rules[1:]
	address, changed, removed = app.syncSystemProxySelection()
	if address != "" || !changed || removed != "alpha" || app.systemProxyRule != "" || app.Snapshot().SystemProxyRule != "" {
		test.Fatalf("removed selection = %q, %v, %q", address, changed, removed)
	}
	for _, rule := range []*ruleState{{name: "beta", remote: true, http: true}, {name: "beta", target: "127.0.0.1:5432"}, {name: "beta", address: "virtual://x", virtual: true, http: true, running: true}, {name: "beta", address: "127.0.0.1:1081", running: true}} {
		app.rules, app.systemProxyRule = []*ruleState{rule}, "beta"
		if address, _, removed := app.syncSystemProxySelection(); address != "" || removed != "beta" || app.systemProxyRule != "" {
			test.Fatalf("non-local or non-HTTP proxy %+v remained selected", rule)
		}
	}
}

func TestStopDisablesSystemProxy(test *testing.T) {
	recorded := ttRecordSystemProxy(test)

	app := &Engine{rules: []*ruleState{{name: "alpha", address: "127.0.0.1:1097", http: true}}}
	app.selectSystemProxy("alpha")
	if calls := recorded(); !reflect.DeepEqual(calls, []string{"127.0.0.1:1097"}) {
		test.Fatalf("selection calls = %q", calls)
	}
	app.stop()
	if calls := recorded(); !reflect.DeepEqual(calls, []string{"127.0.0.1:1097", ""}) || app.systemProxyRule != "" || app.systemProxyAddress != "" {
		test.Fatalf("stop left the system proxy on: calls = %q, selection = %q/%q", calls, app.systemProxyRule, app.systemProxyAddress)
	}
	app.stop()
	app.stop()
	app.selectSystemProxy("alpha")
	(&Engine{}).stop()
	if calls := recorded(); len(calls) != 2 {
		test.Fatalf("repeated stop, manual-mode stop or a late selection changed the system proxy: calls = %q", calls)
	}

	app = &Engine{systemProxyRule: "alpha", systemProxyAddress: "127.0.0.1:1097"}
	var stops sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		stops.Add(1)
		go func() {
			defer stops.Done()
			app.stop()
		}()
	}
	stops.Wait()
	if calls := recorded(); !reflect.DeepEqual(calls, []string{"127.0.0.1:1097", "", ""}) {
		test.Fatalf("concurrent stops changed the system proxy more than once: calls = %q", calls)
	}
}

func TestStopWaitsForPendingSystemProxy(test *testing.T) {
	var mu sync.Mutex
	var calls []string
	entered, release := make(chan struct{}, 1), make(chan struct{})
	previous := setSystemProxy
	setSystemProxy = func(address string) {
		if address != "" {
			entered <- struct{}{}
			<-release
		}
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, address)
	}
	test.Cleanup(func() { setSystemProxy = previous })
	var pending sync.WaitGroup
	var released sync.Once
	test.Cleanup(func() {
		released.Do(func() { close(release) })
		pending.Wait()
	})

	app := &Engine{rules: []*ruleState{{name: "alpha", address: "127.0.0.1:1097", http: true}}}
	pending.Add(1)
	go func() {
		defer pending.Done()
		app.selectSystemProxy("alpha")
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		test.Fatal("selection never turned the system proxy on")
	}
	stopped := make(chan struct{})
	pending.Add(1)
	go func() {
		defer pending.Done()
		defer close(stopped)
		app.stop()
	}()
	select {
	case <-stopped:
		test.Fatal("stop finished while the system proxy was still being turned on")
	case <-time.After(200 * time.Millisecond):
	}
	released.Do(func() { close(release) })
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		test.Fatal("stop did not finish once the system proxy was on")
	}
	pending.Wait()
	if !reflect.DeepEqual(calls, []string{"127.0.0.1:1097", ""}) || app.systemProxyRule != "" || app.systemProxyAddress != "" {
		test.Fatalf("stop raced the pending selection: calls = %q, selection = %q/%q", calls, app.systemProxyRule, app.systemProxyAddress)
	}
}
