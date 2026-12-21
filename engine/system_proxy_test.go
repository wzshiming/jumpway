package engine

import (
	"errors"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/sysproxy"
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
	setSystemProxy = func(want systemProxyWant) {
		address := want.Address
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
		rules: []*Rule{
			{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true},
			{Name: "beta", Address: "127.0.0.1:1099", HTTP: true},
		},
	}
	want, changed, removed := app.syncSystemProxySelection()
	address := want.Address
	if address != "127.0.0.1:1097" || !changed || removed != "" || app.Snapshot().SystemProxyRule != "alpha" {
		test.Fatalf("initial selection = %q, %v, %q", address, changed, removed)
	}
	if _, changed, _ := app.syncSystemProxySelection(); changed {
		test.Fatal("unchanged address reapplied")
	}
	app.rules[0].Address = "127.0.0.1:1197"
	if want, changed, _ := app.syncSystemProxySelection(); want.Address != "127.0.0.1:1197" || !changed || app.systemProxyRule != "alpha" {
		test.Fatalf("moved selection = %q, %v", address, changed)
	}
	app.rules = app.rules[1:]
	want, changed, removed = app.syncSystemProxySelection()
	address = want.Address
	if address != "" || !changed || removed != "alpha" || app.systemProxyRule != "" || app.Snapshot().SystemProxyRule != "" {
		test.Fatalf("removed selection = %q, %v, %q", address, changed, removed)
	}
	for _, rule := range []*Rule{{Name: "beta", Remote: true, HTTP: true}, {Name: "beta", Target: "127.0.0.1:5432"}, {Name: "beta", Address: "virtual://x", Virtual: true, HTTP: true, Running: true}, {Name: "beta", Address: "127.0.0.1:1081", Running: true}} {
		app.rules, app.systemProxyRule = []*Rule{rule}, "beta"
		if want, _, removed := app.syncSystemProxySelection(); want.Address != "" || removed != "beta" || app.systemProxyRule != "" {
			test.Fatalf("non-local or non-HTTP proxy %+v remained selected", rule)
		}
	}
}

func TestStopDisablesSystemProxy(test *testing.T) {
	recorded := ttRecordSystemProxy(test)

	app := &Engine{rules: []*Rule{{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true}}}
	app.selectSystemProxy("alpha")
	if calls := recorded(); !reflect.DeepEqual(calls, []string{"127.0.0.1:1097"}) {
		test.Fatalf("selection calls = %q", calls)
	}
	app.stop()
	if calls := recorded(); !reflect.DeepEqual(calls, []string{"127.0.0.1:1097", ""}) || app.systemProxyRule != "" || app.systemProxyApplied.Address != "" {
		test.Fatalf("stop left the system proxy on: calls = %q, selection = %q/%q", calls, app.systemProxyRule, app.systemProxyApplied.Address)
	}
	app.stop()
	app.stop()
	app.selectSystemProxy("alpha")
	(&Engine{}).stop()
	if calls := recorded(); len(calls) != 2 {
		test.Fatalf("repeated stop, manual-mode stop or a late selection changed the system proxy: calls = %q", calls)
	}

	app = &Engine{systemProxyRule: "alpha", systemProxyApplied: systemProxyWant{Address: "127.0.0.1:1097", HTTP: true, HTTPS: true}}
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
	setSystemProxy = func(want systemProxyWant) {
		address := want.Address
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

	app := &Engine{rules: []*Rule{{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true}}}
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
	if !reflect.DeepEqual(calls, []string{"127.0.0.1:1097", ""}) || app.systemProxyRule != "" || app.systemProxyApplied.Address != "" {
		test.Fatalf("stop raced the pending selection: calls = %q, selection = %q/%q", calls, app.systemProxyRule, app.systemProxyApplied.Address)
	}
}

func TestSystemProxyWantOf(test *testing.T) {
	// The bypass list is written as is on every system but Windows, which
	// TestSystemBypass covers.
	defer func(goos string) { systemProxyGOOS = goos }(systemProxyGOOS)
	systemProxyGOOS = "linux"
	noProxy := []string{"localhost", "10.0.0.0/8"}
	httpOnly, both := Rule{HTTP: true}, Rule{HTTP: true, SOCKS: true}
	for _, scenario := range []struct {
		name     string
		address  string
		rule     Rule
		settings config.SystemProxy
		want     systemProxyWant
	}{
		{name: "off", rule: both, settings: config.SystemProxy{Bypass: true}},
		{name: "default", address: "127.0.0.1:1087", rule: both,
			want: systemProxyWant{Address: "127.0.0.1:1087", HTTP: true, HTTPS: true}},
		{name: "socks", address: "127.0.0.1:1087", rule: both, settings: config.SystemProxy{Protocols: []string{"socks"}},
			want: systemProxyWant{Address: "127.0.0.1:1087", SOCKS: true}},
		{name: "no socks served", address: "127.0.0.1:1087", rule: httpOnly, settings: config.SystemProxy{Protocols: []string{"http", "socks"}},
			want: systemProxyWant{Address: "127.0.0.1:1087", HTTP: true}},
		{name: "bypass", address: "127.0.0.1:1087", rule: both, settings: config.SystemProxy{Bypass: true},
			want: systemProxyWant{Address: "127.0.0.1:1087", HTTP: true, HTTPS: true, NoProxy: noProxy}},
		{name: "every setting", address: "127.0.0.1:1087", rule: both, settings: config.SystemProxy{
			Protocols: []string{"ftp", "socks"}, PAC: "http://{address}/proxy.pac", AutoDetect: true, Exclusive: true},
			want: systemProxyWant{Address: "127.0.0.1:1087", SOCKS: true, FTP: true, PAC: "http://127.0.0.1:1087/proxy.pac",
				AutoDetect: true, Exclusive: true}},
	} {
		got := systemProxyWantOf(scenario.address, scenario.rule, scenario.settings, noProxy)
		if !got.equal(scenario.want) {
			test.Errorf("%s: want = %+v, expected %+v", scenario.name, got, scenario.want)
		}
	}
	if (systemProxyWant{Address: "a", NoProxy: []string{}}).equal(systemProxyWant{Address: "a"}) {
		test.Error("an empty bypass list equals keeping the system's")
	}
}

func TestSystemProxySettingsChangeReapplies(test *testing.T) {
	app := &Engine{systemProxyRule: "alpha", rules: []*Rule{{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, SOCKS: true}}}
	if _, changed, _ := app.syncSystemProxySelection(); !changed {
		test.Fatal("first selection unchanged")
	}
	if _, changed, _ := app.syncSystemProxySelection(); changed {
		test.Fatal("same settings reapplied")
	}
	app.systemProxySettings = config.SystemProxy{Protocols: []string{"socks"}}
	if want, changed, _ := app.syncSystemProxySelection(); !changed || !want.SOCKS || want.HTTP {
		test.Fatalf("changed settings = %+v, %v", want, changed)
	}
}

// fakeProxySystem is a proxySystem whose settings are those of a field, which records the calls to it.
type fakeProxySystem struct {
	settings sysproxy.Settings
	getErr   error
	calls    []string
	each     []sysproxy.Settings
}

func (f *fakeProxySystem) Get() (sysproxy.Settings, error) {
	f.calls = append(f.calls, "get")
	return f.settings, f.getErr
}

func (f *fakeProxySystem) Set(s sysproxy.Settings) error {
	f.calls = append(f.calls, "set")
	f.settings = s
	return nil
}

func (f *fakeProxySystem) Each(s sysproxy.Settings, off bool) error {
	f.calls = append(f.calls, map[bool]string{true: "off", false: "on"}[off])
	f.each = append(f.each, s)
	return nil
}

func TestSystemProxyStateSavesAndRestores(test *testing.T) {
	own := sysproxy.Settings{HTTP: "10.0.0.1:3128", SOCKS: "10.0.0.1:1080", PAC: "http://wpad/p.pac", NoProxy: []string{"corp"}}
	system := &fakeProxySystem{settings: own}
	state := systemProxyState{system: system}
	const address = "127.0.0.1:1087"

	state.apply(systemProxyWant{Address: address, HTTP: true, HTTPS: true})
	want := own
	want.HTTP, want.HTTPS = address, address
	if !reflect.DeepEqual(system.settings, want) {
		test.Fatalf("on keeps the rest of the system's settings: %+v, want %+v", system.settings, want)
	}
	// Another rule, and settings that set everything and turn the rest off.
	state.apply(systemProxyWant{Address: "127.0.0.1:1099", FTP: true, NoProxy: []string{"localhost"}, AutoDetect: true, Exclusive: true})
	want = sysproxy.Settings{FTP: "127.0.0.1:1099", NoProxy: []string{"localhost"}, AutoDetect: true}
	if !reflect.DeepEqual(system.settings, want) {
		test.Fatalf("exclusive = %+v, want %+v", system.settings, want)
	}
	state.apply(systemProxyWant{})
	if !reflect.DeepEqual(system.settings, own) || !slices.Equal(system.calls, []string{"get", "set", "set", "set"}) {
		test.Fatalf("off put back %+v with calls %q, want %+v", system.settings, system.calls, own)
	}
	if state.saved != nil || state.set != nil {
		test.Fatal("off kept the saved settings")
	}

	// The proxy a run that did not turn it off left at the address is not saved as the system's.
	system.settings = sysproxy.Settings{HTTP: address, HTTPS: address, PAC: "http://wpad/p.pac"}
	state.apply(systemProxyWant{Address: address, HTTP: true})
	state.apply(systemProxyWant{})
	if want := (sysproxy.Settings{PAC: "http://wpad/p.pac"}); !reflect.DeepEqual(system.settings, want) {
		test.Fatalf("leftover proxy restored: %+v", system.settings)
	}
}

func TestSystemProxyStateWithoutSettings(test *testing.T) {
	system := &fakeProxySystem{getErr: errors.New("gsettings missing")}
	state := systemProxyState{system: system}
	state.apply(systemProxyWant{Address: "127.0.0.1:1087", HTTP: true, SOCKS: true, PAC: "http://p/p.pac"})
	state.apply(systemProxyWant{Address: "127.0.0.1:1087", HTTP: true, NoProxy: []string{}})
	state.apply(systemProxyWant{})
	wantCalls := []string{"get", "on", "off", "on", "off"}
	wantEach := []sysproxy.Settings{
		{HTTP: "127.0.0.1:1087", SOCKS: "127.0.0.1:1087", PAC: "http://p/p.pac"},
		// What the second no longer sets is turned off.
		{SOCKS: "127.0.0.1:1087", PAC: "http://p/p.pac"},
		{HTTP: "127.0.0.1:1087", NoProxy: []string{}},
		{HTTP: "127.0.0.1:1087", NoProxy: []string{}},
	}
	if !slices.Equal(system.calls, wantCalls) || !reflect.DeepEqual(system.each, wantEach) {
		test.Fatalf("calls %q with %+v, want %q with %+v", system.calls, system.each, wantCalls, wantEach)
	}
	// With nothing known, off turns off the HTTP and HTTPS proxies, as JumpWay sets them by default.
	system.calls, system.each = nil, nil
	state.apply(systemProxyWant{})
	if !slices.Equal(system.calls, []string{"off"}) || !reflect.DeepEqual(system.each, []sysproxy.Settings{{HTTP: "on", HTTPS: "on"}}) {
		test.Fatalf("off of nothing = %q %+v", system.calls, system.each)
	}
}
