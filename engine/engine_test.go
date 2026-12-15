package engine

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/config"
)

func TestStartTurnsTheSystemProxyOffUnlessLeftAlone(test *testing.T) {
	var mu sync.Mutex
	var calls []string
	previous := setSystemProxy
	setSystemProxy = func(address string) {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, address)
	}
	test.Cleanup(func() { setSystemProxy = previous })
	for _, scenario := range []struct {
		name    string
		options Options
		want    []string
	}{
		{name: "tray", want: []string{""}},
		{name: "headless", options: Options{NoSystemProxy: true}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			mu.Lock()
			calls = nil
			mu.Unlock()
			store := config.NewStore(test.TempDir())
			if err := store.Save(&config.Config{}); err != nil {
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
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(calls, scenario.want) {
				test.Fatalf("system proxy calls = %q, want %q", calls, scenario.want)
			}
		})
	}
}

func TestSnapshotCopiesTheState(test *testing.T) {
	e := &Engine{
		webAddress: "127.0.0.1:1098", systemProxyRule: "alpha", tunRule: "beta",
		rules: []*ruleState{
			{name: "alpha", listenAddress: "0.0.0.0:1097", http: true},
			{name: "beta", address: "127.0.0.1:1099", running: true, tun: "utun9"},
		},
	}
	snapshot := e.Snapshot()
	e.rules[0].running = true
	want := []Rule{
		{Name: "alpha", ListenAddress: "0.0.0.0:1097", HTTP: true},
		{Name: "beta", Address: "127.0.0.1:1099", Running: true, Tun: "utun9"},
	}
	if snapshot.WebAddress != "127.0.0.1:1098" || snapshot.SystemProxyRule != "alpha" || snapshot.TUNRule != "beta" || snapshot.TPROXYRule != "" || !slices.Equal(snapshot.Rules, want) {
		test.Fatalf("snapshot = %+v", snapshot)
	}
	if address := snapshot.LocalProxyAddress("alpha"); address != "127.0.0.1:1097" {
		test.Fatalf("local proxy address of alpha = %q, want the listen address made dialable", address)
	}
	if address := snapshot.LocalProxyAddress("beta"); address != "" {
		test.Fatalf("local proxy address of the non-HTTP beta = %q", address)
	}
}
