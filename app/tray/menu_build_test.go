package tray

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/gogpu/systray"
	"github.com/wzshiming/jumpway/engine"
	"github.com/wzshiming/jumpway/i18n"
)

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
	if label := app.view().proxy; label != i18n.SystemProxy()+" \u00b7 beta" {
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

func TestBuildMenuTUNItems(test *testing.T) {
	ttForceCaptureSupported(test)
	tunSupported = func() bool { return false }
	state := &ttState{Snapshot: engine.Snapshot{Rules: []engine.Rule{
		{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, Running: true},
		{Name: "database", Address: "127.0.0.1:15432", Target: "10.0.0.5:5432"},
		{Name: "socks", Address: "127.0.0.1:1081", Running: true},
		{Name: "remote", Address: "0.0.0.0:2097", Remote: true, HTTP: true},
		{Name: "virtual", Address: "virtual://x", Virtual: true, HTTP: true, Running: true},
	}, TUNRule: "socks"}}
	app := ttMenuApp(state)
	app.buildMenu()
	if items := app.menuItems; items.tunOff != nil || len(items.tun) != 0 {
		test.Fatalf("unsupported platform: TUN Off = %v, TUN items = %v; want none", items.tunOff, items.tun)
	}
	tunSupported = func() bool { return true }
	app.buildMenu()
	// Remote and virtual rules cannot carry the TUN, nor a port forward, which is no proxy.
	ttAssertCaptureMenu(test, "TUN", app.menuItems.tunOff, app.menuItems.tun, "socks", "alpha", "socks")
	state.set(func(s *engine.Snapshot) { s.TUNRule = "" })
	app.updateStatus()
	ttAssertCaptureMenu(test, "TUN", app.menuItems.tunOff, app.menuItems.tun, "", "alpha", "socks")
	// A selection the menu does not list checks Off.
	for _, unlisted := range []string{"remote", "database"} {
		state.set(func(s *engine.Snapshot) { s.TUNRule = unlisted })
		app.updateStatus()
		ttAssertCaptureMenu(test, "TUN", app.menuItems.tunOff, app.menuItems.tun, "", "alpha", "socks")
	}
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

func TestBuildMenuLanguageItems(test *testing.T) {
	state := &ttState{Snapshot: engine.Snapshot{}}
	app := ttMenuApp(state)
	for _, setting := range []string{"", i18n.Chinese, i18n.English} {
		state.set(func(s *engine.Snapshot) { s.Language = setting })
		app.buildMenu()
		items := app.menuItems.languages
		if got, want := slices.Sorted(maps.Keys(items)), []string{"", i18n.English, i18n.Chinese}; !slices.Equal(got, want) {
			test.Fatalf("language items = %q, want %q", got, want)
		}
		for code, item := range items {
			if checked := item.IsChecked(); checked != (code == setting) {
				test.Fatalf("language %q checked = %v with %q set", code, checked, setting)
			}
		}
	}
}

func TestMenuViewCaptureUp(test *testing.T) {
	ttForceCaptureSupported(test)
	state := &ttState{Snapshot: engine.Snapshot{
		TUNRule: "alpha",
		Rules: []engine.Rule{
			{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, Running: true},
			{Name: "beta", Address: "127.0.0.1:1099", HTTP: true, Running: true},
		},
	}}
	app := ttMenuApp(state)
	// Selected, but not up yet: the rule alone.
	if label := app.view().tunLabel; label != i18n.TUN()+" \u00b7 alpha" {
		test.Fatalf("TUN entry before it is up = %q", label)
	}
	state.set(func(s *engine.Snapshot) { s.Rules[0].Tun = "utun4" })
	view := app.view()
	if want := i18n.TUN() + " \u00b7 alpha (utun4)"; view.tunLabel != want {
		test.Fatalf("TUN entry once up = %q, want %q", view.tunLabel, want)
	}
	if !strings.Contains(view.tooltip, i18n.TUN()+": alpha (utun4)") || !strings.Contains(view.tooltip, i18n.TPROXY()+": "+i18n.Off()) {
		test.Fatalf("tooltip = %q", view.tooltip)
	}
	state.set(func(s *engine.Snapshot) {
		s.Rules[0].Tun, s.TUNRule = "", ""
		s.Rules[1].TProxy, s.TPROXYRule = "nftables", "beta"
	})
	if view = app.view(); view.tproxyLabel != i18n.TPROXY()+" \u00b7 beta (nftables)" || view.tunLabel != i18n.TUN()+" \u00b7 "+i18n.Off() {
		test.Fatalf("entries = %q / %q", view.tunLabel, view.tproxyLabel)
	}
}

func TestMenuViewKillSwitch(test *testing.T) {
	ttForceCaptureSupported(test)
	state := &ttState{Snapshot: engine.Snapshot{TUNRule: "alpha", Rules: []engine.Rule{{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, Running: true}}}}
	app := ttMenuApp(state)
	if view := app.view(); view.killSwitch || view.killSwitchLabel != i18n.KillSwitch() || strings.Contains(view.tooltip, i18n.KillSwitch()) {
		test.Fatalf("kill switch off = %v %q, tooltip %q", view.killSwitch, view.killSwitchLabel, view.tooltip)
	}
	state.set(func(s *engine.Snapshot) { s.KillSwitch = true })
	if view := app.view(); !view.killSwitch || view.killSwitchLabel != i18n.KillSwitch() {
		test.Fatalf("kill switch on, not blocking = %v %q", view.killSwitch, view.killSwitchLabel)
	}
	state.set(func(s *engine.Snapshot) { s.KillSwitchBlocking = true })
	want := i18n.KillSwitch() + " \u00b7 " + i18n.Blocking()
	if view := app.view(); view.killSwitchLabel != want || !strings.Contains(view.tooltip, want) {
		test.Fatalf("kill switch blocking = %q, tooltip %q, want %q", view.killSwitchLabel, view.tooltip, want)
	}
	state.set(func(s *engine.Snapshot) { s.KillSwitchBlocking, s.KillSwitchErr = false, errors.New("tt denied") })
	if view := app.view(); view.killSwitchLabel != i18n.KillSwitch()+" \u00b7 \u26a0 tt denied" {
		test.Fatalf("kill switch that failed = %q", view.killSwitchLabel)
	}
	app.buildMenu()
	if item := app.menuItems.killSwitch; item == nil || !item.IsChecked() {
		test.Fatalf("kill switch item = %v, want it checked", item)
	}
}
