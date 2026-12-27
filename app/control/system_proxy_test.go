package control

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"

	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/wzshiming/sysproxy"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/settings"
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
	app, runtime := ttFakeApp(
		api.Rule{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true},
		api.Rule{Name: "beta", Address: "127.0.0.1:1099", HTTP: true},
	)
	app.systemProxyRule = "alpha"
	want, changed, removed := app.syncSystemProxySelection()
	address := want.Address
	if address != "127.0.0.1:1097" || !changed || removed != "" || app.Snapshot().SystemProxyRule != "alpha" {
		test.Fatalf("initial selection = %q, %v, %q", address, changed, removed)
	}
	if _, changed, _ := app.syncSystemProxySelection(); changed {
		test.Fatal("unchanged address reapplied")
	}
	runtime.setRules(api.Rule{Name: "alpha", Address: "127.0.0.1:1197", HTTP: true})
	if want, changed, _ := app.syncSystemProxySelection(); want.Address != "127.0.0.1:1197" || !changed || app.systemProxyRule != "alpha" {
		test.Fatalf("moved selection = %q, %v", address, changed)
	}
	runtime.setRules(api.Rule{Name: "beta", Address: "127.0.0.1:1099", HTTP: true})
	want, changed, removed = app.syncSystemProxySelection()
	address = want.Address
	if address != "" || !changed || removed != "alpha" || app.systemProxyRule != "" || app.Snapshot().SystemProxyRule != "" {
		test.Fatalf("removed selection = %q, %v, %q", address, changed, removed)
	}
	for _, rule := range []api.Rule{{Name: "beta", Remote: true, HTTP: true}, {Name: "beta", Target: "127.0.0.1:5432"}, {Name: "beta", Address: "virtual://x", Virtual: true, HTTP: true, Running: true}, {Name: "beta", Address: "127.0.0.1:1081", Running: true}} {
		runtime.setRules(rule)
		app.systemProxyRule = "beta"
		if want, _, removed := app.syncSystemProxySelection(); want.Address != "" || removed != "beta" || app.systemProxyRule != "" {
			test.Fatalf("non-local or non-HTTP proxy %+v remained selected", rule)
		}
	}
}

func TestStopDisablesSystemProxy(test *testing.T) {
	recorded := ttRecordSystemProxy(test)

	app, _ := ttFakeApp(api.Rule{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true})
	app.selectSystemProxy("alpha")
	if calls := recorded(); !reflect.DeepEqual(calls, []string{"127.0.0.1:1097"}) {
		test.Fatalf("selection calls = %q", calls)
	}
	app.Stop()
	if calls := recorded(); !reflect.DeepEqual(calls, []string{"127.0.0.1:1097", ""}) || app.systemProxyRule != "" || app.systemProxyApplied.Address != "" {
		test.Fatalf("stop left the system proxy on: calls = %q, selection = %q/%q", calls, app.systemProxyRule, app.systemProxyApplied.Address)
	}
	app.Stop()
	app.Stop()
	app.selectSystemProxy("alpha")
	manual, _ := ttFakeApp()
	manual.Stop()
	if calls := recorded(); len(calls) != 2 {
		test.Fatalf("repeated stop, manual-mode stop or a late selection changed the system proxy: calls = %q", calls)
	}

	app, _ = ttFakeApp()
	app.systemProxyRule, app.systemProxyApplied = "alpha", systemProxyWant{Address: "127.0.0.1:1097", HTTP: true, HTTPS: true}
	var stops sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		stops.Add(1)
		go func() {
			defer stops.Done()
			app.Stop()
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

	app, _ := ttFakeApp(api.Rule{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true})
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
		app.Stop()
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
	httpOnly, both := api.Rule{HTTP: true}, api.Rule{HTTP: true, SOCKS: true}
	for _, scenario := range []struct {
		name     string
		address  string
		rule     api.Rule
		settings settings.SystemProxy
		want     systemProxyWant
	}{
		{name: "off", rule: both, settings: settings.SystemProxy{Bypass: true}},
		{name: "default", address: "127.0.0.1:1087", rule: both,
			want: systemProxyWant{Address: "127.0.0.1:1087", HTTP: true, HTTPS: true}},
		{name: "socks", address: "127.0.0.1:1087", rule: both, settings: settings.SystemProxy{Protocols: []string{"socks"}},
			want: systemProxyWant{Address: "127.0.0.1:1087", SOCKS: true}},
		{name: "no socks served", address: "127.0.0.1:1087", rule: httpOnly, settings: settings.SystemProxy{Protocols: []string{"http", "socks"}},
			want: systemProxyWant{Address: "127.0.0.1:1087", HTTP: true}},
		{name: "bypass", address: "127.0.0.1:1087", rule: both, settings: settings.SystemProxy{Bypass: true},
			want: systemProxyWant{Address: "127.0.0.1:1087", HTTP: true, HTTPS: true, NoProxy: noProxy}},
		{name: "every setting", address: "127.0.0.1:1087", rule: both, settings: settings.SystemProxy{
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
	app, _ := ttFakeApp(api.Rule{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, SOCKS: true})
	app.systemProxyRule = "alpha"
	if _, changed, _ := app.syncSystemProxySelection(); !changed {
		test.Fatal("first selection unchanged")
	}
	if _, changed, _ := app.syncSystemProxySelection(); changed {
		test.Fatal("same settings reapplied")
	}
	app.systemProxySettings = settings.SystemProxy{Protocols: []string{"socks"}}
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

// What goes as another process follows the system proxy JumpWay sets, for the schemes it is set for, and dials plainly
// with none set.
func TestProbeAsAnotherProcess(test *testing.T) {
	const address = "127.0.0.1:1080"
	for _, tc := range []struct {
		name        string
		want        systemProxyWant
		http, https string
	}{
		{"none set", systemProxyWant{}, "", ""},
		{"both", systemProxyWant{Address: address, HTTP: true, HTTPS: true}, "http://" + address, "http://" + address},
		{"HTTPS alone", systemProxyWant{Address: address, HTTPS: true}, "", "http://" + address},
		{"SOCKS for the rest", systemProxyWant{Address: address, HTTP: true, SOCKS: true}, "http://" + address, "socks5h://" + address},
	} {
		app := &Controller{systemProxyApplied: tc.want}
		for target, want := range map[string]string{"http://example.com/": tc.http, "https://example.com/": tc.https} {
			request, err := http.NewRequest(http.MethodGet, target, nil)
			if err != nil {
				test.Fatal(err)
			}
			got, err := app.processProxy(request)
			if err != nil {
				test.Fatal(err)
			}
			if s := fmt.Sprint(got); (want == "" && got != nil) || (want != "" && s != want) {
				test.Errorf("%s: proxy of %s = %v, want %q", tc.name, target, got, want)
			}
		}
	}
}

// TestTheSystemProxyOutlivesTheApp has it point at the rule while the app is gone, the next run take it up, and turn it
// off to what the system had before the first.
func TestTheSystemProxyOutlivesTheApp(test *testing.T) {
	system := &fakeProxySystem{settings: sysproxy.Settings{HTTP: "proxy.example:3128", NoProxy: []string{"a.example"}}}
	before := system.settings
	useSystem := func() { systemProxy = systemProxyState{system: system} }
	previous := systemProxy.system
	useSystem()
	test.Cleanup(func() { systemProxy = systemProxyState{system: previous} })
	store := settings.NewStore(test.TempDir())
	newRun := func(resumed bool) (*Controller, *fakeRuntime) {
		app, runtime := ttFakeApp(api.Rule{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true})
		app.store, runtime.resumed = store, resumed
		return app, runtime
	}

	first, runtime := newRun(false)
	first.startSystemProxy(false)
	first.selectSystemProxy("alpha")
	first.Leave()
	first.Stop()
	if !runtime.left || runtime.stopped || system.settings.HTTP != "127.0.0.1:1097" {
		test.Fatalf("left %v, stopped %v, system proxy %+v after Leave", runtime.left, runtime.stopped, system.settings)
	}

	useSystem()
	second, _ := newRun(true)
	second.startSystemProxy(true)
	second.restoreSystemProxy()
	if second.systemProxyRule != "alpha" || system.settings.HTTP != "127.0.0.1:1097" {
		test.Fatalf("rule %q, system proxy %+v once taken up", second.systemProxyRule, system.settings)
	}
	second.Stop()
	if !reflect.DeepEqual(system.settings, before) {
		test.Errorf("system proxy = %+v after Stop, want %+v", system.settings, before)
	}

	// The rules went down with the runtime meanwhile.
	useSystem()
	third, _ := newRun(false)
	third.startSystemProxy(false)
	third.selectSystemProxy("alpha")
	third.Leave()
	useSystem()
	fourth, _ := newRun(false)
	fourth.startSystemProxy(false)
	if fourth.systemProxyRule != "" || !reflect.DeepEqual(system.settings, before) {
		test.Errorf("rule %q, system proxy %+v with no runtime left, want %+v", fourth.systemProxyRule, system.settings, before)
	}
}

// refusedSettings are refused, and have the web UI at a port of its own all the same.
const refusedSettings = "web_ui: {host: 127.0.0.1}\nrules: ["

// TestTheSystemProxyFollowsTheEndOfTheRules has the rules stop for good under the app, and be gone at its start: what
// others changed since is left alone.
func TestTheSystemProxyFollowsTheEndOfTheRules(test *testing.T) {
	const address = "127.0.0.1:1097"
	system := &fakeProxySystem{}
	useSystem := func() { systemProxy = systemProxyState{system: system} }
	previous := systemProxy.system
	useSystem()
	test.Cleanup(func() { systemProxy = systemProxyState{system: previous} })
	store := settings.NewStore(test.TempDir())
	if err := store.SaveRaw([]byte(refusedSettings)); err != nil {
		test.Fatal(err)
	}
	newRun := func() (*Controller, *fakeRuntime) {
		app, runtime := ttFakeApp(api.Rule{Name: "alpha", Address: address, HTTP: true})
		app.store, app.actions = store, make(chan func())
		app.startWorker()
		test.Cleanup(app.Stop)
		return app, runtime
	}
	settle := func(app *Controller) { _ = app.doSync(func() error { return nil }) }

	app, _ := newRun()
	app.selectSystemProxy("alpha")
	system.settings.HTTPS = "other.example:3128"
	runtimeObserver{app}.Stopped()
	settle(app)
	if want := (sysproxy.Settings{HTTPS: "other.example:3128"}); !reflect.DeepEqual(system.settings, want) || app.Snapshot().SystemProxyRule != "" {
		test.Errorf("rule %q, system proxy %+v once the rules stopped, want %+v", app.Snapshot().SystemProxyRule, system.settings, want)
	}
	// It is the user who points it at the rule again.
	runtimeObserver{app}.Reapplied(nil)
	settle(app)
	if system.settings.HTTP != "" {
		test.Errorf("system proxy %+v once the rules serve again", system.settings)
	}

	for _, headless := range []bool{false, true} {
		system.settings = sysproxy.Settings{}
		useSystem()
		app, _ = newRun()
		app.selectSystemProxy("alpha")
		app.Leave()

		// One that serves until it is replaced keeps it.
		useSystem()
		replacing, runtime := newRun()
		replacing.noSystemProxy, runtime.replaces = headless, true
		replacing.Start()
		settle(replacing)
		if system.settings.HTTP != address {
			test.Errorf("headless %v: system proxy %+v while the runtime is replaced", headless, system.settings)
		}

		system.settings.HTTPS = "other.example:3128"
		useSystem()
		app, _ = newRun()
		app.noSystemProxy = headless
		app.Start()
		settle(app)
		if want := (sysproxy.Settings{HTTPS: "other.example:3128"}); !reflect.DeepEqual(system.settings, want) {
			test.Errorf("headless %v: system proxy %+v with no runtime left, want %+v", headless, system.settings, want)
		}
	}
}

// TestTheSystemProxyOfAnEarlierRun has a run find the system proxy at a rule of an earlier one, and end, or begin with
// settings that are refused.
func TestTheSystemProxyOfAnEarlierRun(test *testing.T) {
	alpha := api.Rule{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true}
	before := sysproxy.Settings{HTTP: "proxy.example:3128"}
	previous := systemProxy.system
	test.Cleanup(func() { systemProxy = systemProxyState{system: previous} })
	for _, scenario := range []struct {
		name string
		// contents are the settings, those of a new store when empty.
		contents string
		runtime  *fakeRuntime
		run      func(app *Controller)
		kept     bool
	}{
		{name: "stopped before the start", runtime: &fakeRuntime{}, run: (*Controller).Stop},
		{name: "stopped after the start", runtime: &fakeRuntime{resumed: true, serves: true, rules: []api.Rule{alpha}}, run: func(app *Controller) {
			app.Start()
			app.Stop()
		}},
		{name: "left", runtime: &fakeRuntime{}, run: func(app *Controller) {
			app.Leave()
			app.Stop()
		}, kept: true},
		{name: "taken up", runtime: &fakeRuntime{resumed: true, serves: true, rules: []api.Rule{alpha}}, run: (*Controller).Start, kept: true},
		{name: "the rule is gone", runtime: &fakeRuntime{replaces: true, serves: true, rules: []api.Rule{{Name: "beta"}}}, run: (*Controller).Start},
		{name: "no rule is left", runtime: &fakeRuntime{replaces: true, serves: true}, run: (*Controller).Start},
		{name: "refused while another build serves", contents: refusedSettings, runtime: &fakeRuntime{replaces: true, serves: true}, run: (*Controller).Start, kept: true},
		{name: "refused once the runtime failed", contents: refusedSettings, runtime: &fakeRuntime{replaces: true}, run: (*Controller).Start},
	} {
		for _, headless := range []bool{false, true} {
			system := &fakeProxySystem{settings: before}
			systemProxy = systemProxyState{system: system}
			store := settings.NewStore(test.TempDir())
			first, _ := ttFakeApp(alpha)
			first.store = store
			first.selectSystemProxy("alpha")
			first.Leave()

			systemProxy = systemProxyState{system: system}
			if err := store.SaveRaw([]byte(cmp.Or(scenario.contents, "web_ui: {host: 127.0.0.1}\n"))); err != nil {
				test.Fatal(err)
			}
			app := &Controller{}
			app.use(scenario.runtime)
			app.store, app.actions, app.noSystemProxy = store, make(chan func()), headless
			if !headless {
				app.observer = nopObserver{}
			}
			app.startWorker()
			scenario.run(app)
			_ = app.doSync(func() error { return nil })
			want := before
			if scenario.kept {
				want.HTTP, want.HTTPS = alpha.Address, alpha.Address
			}
			if !reflect.DeepEqual(system.settings, want) {
				test.Errorf("%s, headless %v: system proxy %+v, want %+v", scenario.name, headless, system.settings, want)
			}
			app.Stop()
		}
	}
}

type nopObserver struct{}

func (nopObserver) Rebuild() error { return nil }
func (nopObserver) Update()        {}
