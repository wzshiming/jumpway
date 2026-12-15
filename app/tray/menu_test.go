package tray

import (
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/gogpu/systray"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine"
	"github.com/wzshiming/jumpway/i18n"
)

// ttState is the state a test tray shows, as its engine would report it.
type ttState struct {
	mu sync.Mutex
	engine.Snapshot
}

func (s *ttState) get() engine.Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot := s.Snapshot
	snapshot.Rules = slices.Clone(snapshot.Rules)
	return snapshot
}

func (s *ttState) set(fn func(*engine.Snapshot)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.Snapshot)
}

// ttMenuApp is a tray, without a system tray, showing state.
func ttMenuApp(state *ttState) *App {
	return &App{snapshot: state.get}
}

func TestMenuModelRules(test *testing.T) {
	rules := []engine.Rule{
		{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, Running: true},
		{Name: "beta", Address: "127.0.0.1:1099", HTTP: true, Attempt: 3},
		{Name: "remote", Address: "0.0.0.0:2097", Remote: true, HTTP: true, Running: true},
		{Name: "database", Address: "127.0.0.1:15432", Target: "10.0.0.5:5432"},
		{Name: "wildcard", ListenAddress: "0.0.0.0:1197", HTTP: true},
		{Name: "socks", Address: "127.0.0.1:1081", Running: true},
	}
	want := []ruleMenuEntry{
		{
			name: "alpha", address: "127.0.0.1:1097", label: "alpha (127.0.0.1:1097)",
			status: "\u25cf alpha \u00b7 127.0.0.1:1097 \u00b7 " + i18n.Running(), running: true, localProxy: true,
		},
		{
			name: "beta", address: "127.0.0.1:1099", label: "beta (127.0.0.1:1099)",
			status: "\u25d0 beta \u00b7 127.0.0.1:1099 \u00b7 " + i18n.Retrying(3), localProxy: true,
		},
		{
			name: "remote", address: "0.0.0.0:2097", label: "remote (0.0.0.0:2097)",
			status: "\u25cf remote \u00b7 0.0.0.0:2097 \u00b7 " + i18n.Running() + " \u00b7 " + i18n.Remote(), running: true,
		},
		{
			name: "database", address: "127.0.0.1:15432", label: "database (127.0.0.1:15432)",
			status: "\u25cb database \u00b7 127.0.0.1:15432 \u2192 10.0.0.5:5432 \u00b7 " + i18n.Stopped(),
		},
		{
			name: "wildcard", address: "127.0.0.1:1197", label: "wildcard (127.0.0.1:1197)",
			status: "\u25cb wildcard \u00b7 127.0.0.1:1197 \u00b7 " + i18n.Stopped(), localProxy: true,
		},
		{
			name: "socks", address: "127.0.0.1:1081", label: "socks (127.0.0.1:1081)",
			status: "\u25cf socks \u00b7 127.0.0.1:1081 \u00b7 " + i18n.Running(), running: true,
		},
	}
	if got := menuModel(rules); !reflect.DeepEqual(got, want) {
		test.Fatalf("menu model = %#v, want %#v", got, want)
	}
}

func TestBuildMenuRuleItems(test *testing.T) {
	state := &ttState{Snapshot: engine.Snapshot{
		WebAddress: "127.0.0.1:1098",
		Rules: []engine.Rule{
			{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, Running: true},
			{Name: "beta", Address: "127.0.0.1:1099", HTTP: true, Running: true},
			{Name: "remote", Address: "127.0.0.1:2097", Remote: true, HTTP: true},
			{Name: "database", Address: "127.0.0.1:15432", Target: "10.0.0.5:5432"},
			{Name: "socks", Address: "127.0.0.1:1081", Running: true},
		},
	}}
	app := ttMenuApp(state)
	if app.buildMenu() == nil {
		test.Fatal("missing menu")
	}
	items := app.menuItems
	if items == nil || items.header == nil || !items.header.IsDisabled() || len(items.rules) != 5 {
		test.Fatalf("missing status items: %+v", items)
	}
	if items.web == nil || items.web.IsDisabled() {
		test.Fatal("the Web UI entry cannot be opened while the Web UI listens")
	}
	for name, item := range items.rules {
		if item.IsDisabled() {
			test.Fatalf("rule %q cannot be clicked to copy its address", name)
		}
	}
	if len(items.proxies) != 2 || len(items.exports) != 2 || !items.manual.IsChecked() || items.noLocalRule != nil {
		test.Fatalf("unexpected proxy/export structure: %+v", items)
	}
	for _, name := range []string{"alpha", "beta"} {
		if items.proxies[name] == nil || items.exports[name] == nil || items.proxies[name].IsChecked() {
			test.Fatalf("missing or selected local proxy %q", name)
		}
	}
	state.set(func(s *engine.Snapshot) { s.SystemProxyRule = "beta" })
	app.buildMenu()
	if app.menuItems == items || app.menuItems.manual.IsChecked() || !app.menuItems.proxies["beta"].IsChecked() || app.menuItems.proxies["alpha"].IsChecked() {
		test.Fatal("rebuild lost the exclusive proxy selection")
	}
	if label := app.menuSnapshot().proxy; label != i18n.SystemProxy()+" \u00b7 beta" {
		test.Fatalf("system proxy entry = %q", label)
	}
	if address := app.snapshot().LocalProxyAddress("beta"); address != "127.0.0.1:1099" {
		test.Fatalf("rule address = %q", address)
	}
	state.set(func(s *engine.Snapshot) { s.Rules[1].Address = "127.0.0.1:1199" })
	if address := app.snapshot().LocalProxyAddress("beta"); address != "127.0.0.1:1199" {
		test.Fatalf("export retained a stale address: %q", address)
	}
	for _, name := range []string{"remote", "database", "socks", "missing"} {
		if address := app.snapshot().LocalProxyAddress(name); address != "" {
			test.Fatalf("non-local proxy address of %q was exported: %q", name, address)
		}
	}
}

func TestBuildMenuSingleLocalProxy(test *testing.T) {
	app := ttMenuApp(&ttState{Snapshot: engine.Snapshot{Rules: []engine.Rule{
		{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, Running: true},
		{Name: "socks", Address: "127.0.0.1:1081", Running: true},
	}}})
	app.buildMenu()
	items := app.menuItems
	if len(items.proxies) != 1 || items.proxies["alpha"] == nil || items.noLocalRule != nil {
		test.Fatalf("unexpected proxy structure: %+v", items)
	}
	// The export commands of the only local proxy sit right in the Copy Proxy Command submenu.
	if len(items.exports) != 0 {
		test.Fatalf("the only local proxy has a submenu of its own: %v", items.exports)
	}
}

func TestBuildMenuNoLocalProxy(test *testing.T) {
	for _, rules := range [][]engine.Rule{nil, {
		{Name: "remote", Remote: true, HTTP: true},
		{Name: "forward", Target: "127.0.0.1:5432"},
		{Name: "virtual", Address: "virtual://x", Virtual: true, HTTP: true, Running: true},
		{Name: "socks", Address: "127.0.0.1:1081", Running: true},
	}} {
		app := ttMenuApp(&ttState{Snapshot: engine.Snapshot{Rules: rules}})
		app.buildMenu()
		items := app.menuItems
		if !items.manual.IsChecked() || len(items.proxies) != 0 || len(items.exports) != 0 || items.noLocalRule == nil || !items.noLocalRule.IsDisabled() {
			test.Fatalf("unexpected empty proxy/export menu: %+v", items)
		}
		if items.web == nil || !items.web.IsDisabled() {
			test.Fatal("the Web UI entry can be opened before the Web UI listens")
		}
	}
}

func TestMenuSnapshotStatus(test *testing.T) {
	ttForceCaptureSupported(test)
	state := &ttState{Snapshot: engine.Snapshot{
		WebAddress: "127.0.0.1:1098",
		Rules: []engine.Rule{
			{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, Running: true},
			{Name: "socks", Address: "127.0.0.1:1081"},
		},
	}}
	app := ttMenuApp(state)
	before := app.menuSnapshot()
	if want := "JumpWay \u00b7 " + i18n.RulesRunning(1, 2); before.header != want {
		test.Fatalf("header = %q, want %q", before.header, want)
	}
	if want := i18n.OpenWebUI() + " \u00b7 127.0.0.1:1098"; before.web != want || !before.webReady {
		test.Fatalf("web = %q (ready %v), want %q", before.web, before.webReady, want)
	}
	off := " \u00b7 " + i18n.Off()
	if before.proxy != i18n.SystemProxy()+off || before.tunLabel != i18n.TUN()+off || before.tproxyLabel != i18n.TPROXY()+off {
		test.Fatalf("mode entries = %q / %q / %q", before.proxy, before.tunLabel, before.tproxyLabel)
	}
	wantTooltip := strings.Join([]string{
		"JumpWay \u00b7 " + i18n.RulesRunning(1, 2),
		i18n.SystemProxy() + ": " + i18n.Off(),
		i18n.TUN() + ": " + i18n.Off(),
		i18n.TPROXY() + ": " + i18n.Off(),
	}, "\n")
	if before.tooltip != wantTooltip {
		test.Fatalf("tooltip = %q, want %q", before.tooltip, wantTooltip)
	}

	state.set(func(s *engine.Snapshot) {
		s.Rules[0].Running, s.Rules[0].Attempt = false, 4
		s.WebErr = errors.New("bind failed")
		s.SystemProxyRule, s.TUNRule = "alpha", "socks"
	})
	after := app.menuSnapshot()
	if want := i18n.WebUI() + " \u00b7 bind failed"; after.web != want || after.webReady {
		test.Fatalf("web = %q (ready %v), want %q", after.web, after.webReady, want)
	}
	if after.rules[0].status != "\u25d0 alpha \u00b7 127.0.0.1:1097 \u00b7 "+i18n.Retrying(4) {
		test.Fatalf("rule status = %q", after.rules[0].status)
	}
	if after.proxy != i18n.SystemProxy()+" \u00b7 alpha" || after.tunLabel != i18n.TUN()+" \u00b7 socks" {
		test.Fatalf("mode entries = %q / %q", after.proxy, after.tunLabel)
	}
	if !strings.Contains(after.tooltip, "\n\u26a0 bind failed\n") || !strings.Contains(after.tooltip, i18n.TUN()+": socks") {
		test.Fatalf("tooltip = %q", after.tooltip)
	}

	state.set(func(s *engine.Snapshot) { s.LastErr = errors.New("config broken\nat line 3") })
	if header := app.menuSnapshot().header; header != "\u26a0 config broken\u2026" {
		test.Fatalf("header with a config error = %q", header)
	}
	state.set(func(s *engine.Snapshot) { s.Rules, s.LastErr = nil, nil })
	if header := app.menuSnapshot().header; header != "JumpWay \u00b7 "+i18n.NoRules() {
		test.Fatalf("header without rules = %q", header)
	}
}

func TestUpdateStatusRelabels(test *testing.T) {
	ttForceCaptureSupported(test)
	state := &ttState{Snapshot: engine.Snapshot{Rules: []engine.Rule{
		{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true},
	}}}
	labels := map[*systray.MenuItem]string{}
	previous := setItemLabel
	setItemLabel = func(item *systray.MenuItem, label string) { labels[item] = label }
	test.Cleanup(func() { setItemLabel = previous })
	app := ttMenuApp(state)
	app.buildMenu()
	items := app.menuItems
	state.set(func(s *engine.Snapshot) {
		s.WebAddress = "127.0.0.1:1098"
		s.Rules[0].Running = true
		s.SystemProxyRule, s.TPROXYRule = "alpha", "alpha"
	})
	app.updateStatus()
	snapshot := app.menuSnapshot()
	for _, check := range []struct {
		item *systray.MenuItem
		want string
	}{
		{items.header, snapshot.header},
		{items.web, snapshot.web},
		{items.proxy, i18n.SystemProxy() + " \u00b7 alpha"},
		{items.tunMenu, i18n.TUN() + " \u00b7 " + i18n.Off()},
		{items.tproxyMenu, i18n.TPROXY() + " \u00b7 alpha"},
		{items.rules["alpha"], snapshot.rules[0].status},
	} {
		if labels[check.item] != check.want {
			test.Errorf("label = %q, want %q", labels[check.item], check.want)
		}
	}
	if items.web.IsDisabled() {
		test.Fatal("the Web UI entry stayed disabled once the Web UI listened")
	}
	if app.tooltip != snapshot.tooltip {
		test.Fatalf("tooltip = %q, want %q", app.tooltip, snapshot.tooltip)
	}
}

func TestCopyAddress(test *testing.T) {
	written := captureClipboard(test)
	app := ttMenuApp(&ttState{Snapshot: engine.Snapshot{Rules: []engine.Rule{
		{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true},
		{Name: "remote", Address: "example.com:2097", Remote: true},
	}}})
	for _, name := range []string{"alpha", "remote", "missing"} {
		app.copyAddress(name)
	}
	if want := []string{"127.0.0.1:1097", "example.com:2097"}; !reflect.DeepEqual(*written, want) {
		test.Fatalf("clipboard = %q, want %q", *written, want)
	}
}

func TestTruncate(test *testing.T) {
	long := strings.Repeat("\u4e2d", maxLabel+1)
	for text, want := range map[string]string{
		"short":           "short",
		"first\nsecond":   "first\u2026",
		long:              strings.Repeat("\u4e2d", maxLabel-1) + "\u2026",
		long[:3*maxLabel]: long[:3*maxLabel],
	} {
		if got := truncate(text); got != want {
			test.Errorf("truncate(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestUpdateStatusConcurrentRebuild(test *testing.T) {
	state := &ttState{Snapshot: engine.Snapshot{Rules: []engine.Rule{{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true}}}}
	app := ttMenuApp(state)
	app.updateStatus()
	app.buildMenu()
	var workers sync.WaitGroup
	workers.Add(1)
	go func() {
		defer workers.Done()
		for attempt := 1; attempt <= 20; attempt++ {
			state.set(func(s *engine.Snapshot) { s.Rules[0].Attempt = attempt })
			app.updateStatus()
		}
	}()
	for rebuild := 0; rebuild < 5; rebuild++ {
		app.buildMenu()
	}
	workers.Wait()
	if len(app.menuItems.rules) != 1 {
		test.Fatal("status item lost during rebuild")
	}
}

func TestUpdateStatusRemovedSelection(test *testing.T) {
	state := &ttState{Snapshot: engine.Snapshot{
		SystemProxyRule: "alpha",
		Rules:           []engine.Rule{{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true}},
	}}
	app := ttMenuApp(state)
	app.buildMenu()
	if !app.menuItems.proxies["alpha"].IsChecked() || app.menuItems.manual.IsChecked() {
		test.Fatal("initial selection missing")
	}
	state.set(func(s *engine.Snapshot) { s.Rules = nil })
	app.updateStatus()
	if app.menuItems.proxies["alpha"].IsChecked() || !app.menuItems.manual.IsChecked() {
		test.Fatal("removed selection left two checked items before rebuild")
	}
}

func TestBuildMenuTUNItems(test *testing.T) {
	ttForceCaptureSupported(test)
	tunSupported = func() bool { return false }
	state := &ttState{Snapshot: engine.Snapshot{Rules: []engine.Rule{
		{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, Running: true},
		{Name: "database", Address: "127.0.0.1:15432", Target: "10.0.0.5:5432"},
		{Name: "socks", Address: "127.0.0.1:1081", Running: true},
		{Name: "remote", Address: "0.0.0.0:2097", Remote: true, HTTP: true},
		{Name: "virtual", Address: "virtual://x", Virtual: true, HTTP: true, Running: true},
	}, TUNRule: "database"}}
	app := ttMenuApp(state)
	app.buildMenu()
	if items := app.menuItems; items.tunOff != nil || len(items.tun) != 0 {
		test.Fatalf("unsupported platform: TUN Off = %v, TUN items = %v; want none", items.tunOff, items.tun)
	}
	tunSupported = func() bool { return true }
	app.buildMenu()
	// Remote rules cannot carry the TUN; a rule on an in-process channel can, as a router behind entries.
	ttAssertCaptureMenu(test, "TUN", app.menuItems.tunOff, app.menuItems.tun, "database", "alpha", "database", "socks", "virtual")
	state.set(func(s *engine.Snapshot) { s.TUNRule = "" })
	app.updateStatus()
	ttAssertCaptureMenu(test, "TUN", app.menuItems.tunOff, app.menuItems.tun, "", "alpha", "database", "socks", "virtual")
	// A selection the menu does not list checks Off.
	state.set(func(s *engine.Snapshot) { s.TUNRule = "remote" })
	app.updateStatus()
	ttAssertCaptureMenu(test, "TUN", app.menuItems.tunOff, app.menuItems.tun, "", "alpha", "database", "socks", "virtual")
}

func TestBuildMenuTPROXYItems(test *testing.T) {
	ttForceCaptureSupported(test)
	tproxySupported = func() bool { return false }
	state := &ttState{Snapshot: engine.Snapshot{Rules: []engine.Rule{
		{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, Running: true},
		{Name: "beta", Address: "127.0.0.1:1099", HTTP: true, Running: true},
		{Name: "remote", Address: "0.0.0.0:2097", Remote: true, HTTP: true},
	}, TPROXYRule: "beta"}}
	app := ttMenuApp(state)
	app.buildMenu()
	if items := app.menuItems; items.tproxyOff != nil || len(items.tproxy) != 0 {
		test.Fatalf("unsupported platform: TPROXY Off = %v, TPROXY items = %v; want none", items.tproxyOff, items.tproxy)
	}
	tproxySupported = func() bool { return true }
	app.buildMenu()
	ttAssertCaptureMenu(test, "TPROXY", app.menuItems.tproxyOff, app.menuItems.tproxy, "beta", "alpha", "beta")
	// The TUN entry's selection leaves the TPROXY entry's alone.
	ttAssertCaptureMenu(test, "TUN", app.menuItems.tunOff, app.menuItems.tun, "", "alpha", "beta")
	state.set(func(s *engine.Snapshot) { s.TPROXYRule, s.TUNRule = "", "alpha" })
	app.updateStatus()
	ttAssertCaptureMenu(test, "TPROXY", app.menuItems.tproxyOff, app.menuItems.tproxy, "", "alpha", "beta")
	ttAssertCaptureMenu(test, "TUN", app.menuItems.tunOff, app.menuItems.tun, "alpha", "alpha", "beta")
}

func TestQuitStopsTheEngine(test *testing.T) {
	app := NewApp(config.NewStore(test.TempDir()), nil)
	app.Quit()
	if !app.engine.Stopped() {
		test.Fatal("Quit left the engine running")
	}
	app.Quit()
}

// ttForceCaptureSupported makes both capture entries supported until the test ends.
func ttForceCaptureSupported(test *testing.T) {
	previousTUN, previousTPROXY := tunSupported, tproxySupported
	tunSupported = func() bool { return true }
	tproxySupported = func() bool { return true }
	test.Cleanup(func() { tunSupported, tproxySupported = previousTUN, previousTPROXY })
}

// ttAssertCaptureMenu fails unless the submenu of a capture entry holds exactly an item per name, with only selected
// checked, or Off when selected is empty.
func ttAssertCaptureMenu(test *testing.T, label string, off *systray.MenuItem, items map[string]*systray.MenuItem, selected string, names ...string) {
	test.Helper()
	if off == nil {
		test.Fatalf("menu has no %s Off item", label)
	}
	if checked := off.IsChecked(); checked != (selected == "") {
		test.Fatalf("%s Off checked = %v with %q selected", label, checked, selected)
	}
	if got := slices.Sorted(maps.Keys(items)); !slices.Equal(got, slices.Sorted(slices.Values(names))) {
		test.Fatalf("%s items = %v, want %v", label, got, names)
	}
	for _, name := range names {
		if checked := items[name].IsChecked(); checked != (name == selected) {
			test.Fatalf("%s item %q checked = %v with %q selected", label, name, checked, selected)
		}
	}
}

func TestSIGTERMQueuesQuit(test *testing.T) {
	if os.Getenv("JUMPWAY_TEST_SIGTERM_CHILD") != "" {
		app := NewApp(config.NewStore(test.TempDir()), nil)
		app.engine.Init()
		entered, release := make(chan struct{}), make(chan struct{})
		finished := make(chan bool)
		app.do(func() {
			close(entered)
			<-release
			finished <- app.engine.Stopped()
		})
		<-entered
		delivered := make(chan os.Signal, 1)
		signal.Notify(delivered, syscall.SIGTERM)
		process, err := os.FindProcess(os.Getpid())
		if err != nil {
			test.Fatal(err)
		}
		if err := process.Signal(syscall.SIGTERM); err != nil {
			test.Fatal(err)
		}
		<-delivered
		close(release)
		if <-finished {
			test.Fatal("Quit ran while another action was in flight")
		}
		deadline := time.Now().Add(5 * time.Second)
		for !app.engine.Stopped() {
			if time.Now().After(deadline) {
				test.Fatal("SIGTERM did not queue Quit behind the in-flight action")
			}
			time.Sleep(10 * time.Millisecond)
		}
		return
	}
	if runtime.GOOS == "windows" {
		test.Skip("Process.Signal(SIGTERM) is not supported on Windows")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+test.Name()+"$", "-test.count=1", "-test.timeout=20s")
	command.WaitDelay = time.Second
	command.Env = append(os.Environ(), "JUMPWAY_TEST_SIGTERM_CHILD=1")
	if output, err := command.CombinedOutput(); err != nil {
		test.Fatalf("SIGTERM child: %v\n%s", err, output)
	}
}
