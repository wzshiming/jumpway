package tray

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/gogpu/systray"
	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/app/control"
	"github.com/wzshiming/jumpway/i18n"
)

func TestBuildMenuRuleItems(test *testing.T) {
	state := &ttState{Snapshot: control.Snapshot{
		WebAddress: "127.0.0.1:1098",
		Rules: []api.Rule{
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
	state.set(func(s *control.Snapshot) { s.SystemProxyRule = "beta" })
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
	state.set(func(s *control.Snapshot) { s.Rules[1].Address = "127.0.0.1:1199" })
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
	app := ttMenuApp(&ttState{Snapshot: control.Snapshot{Rules: []api.Rule{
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
	for _, rules := range [][]api.Rule{nil, {
		{Name: "remote", Remote: true, HTTP: true},
		{Name: "forward", Target: "127.0.0.1:5432"},
		{Name: "virtual", Address: "virtual://x", Virtual: true, HTTP: true, Running: true},
		{Name: "socks", Address: "127.0.0.1:1081", Running: true},
	}} {
		app := ttMenuApp(&ttState{Snapshot: control.Snapshot{Rules: rules}})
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

func TestBuildMenuTransparentProxyItems(test *testing.T) {
	ttForceCaptureSupported(test)
	transparentSupported = func() bool { return false }
	state := &ttState{Snapshot: control.Snapshot{Rules: []api.Rule{
		{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, Running: true},
		{Name: "database", Address: "127.0.0.1:15432", Target: "10.0.0.5:5432"},
		{Name: "socks", Address: "127.0.0.1:1081", Running: true},
		{Name: "remote", Address: "0.0.0.0:2097", Remote: true, HTTP: true},
		{Name: "virtual", Address: "virtual://x", Virtual: true, HTTP: true, Running: true},
	}, TUNRule: "socks"}}
	app := ttMenuApp(state)
	app.buildMenu()
	if items := app.menuItems; items.transparentOff != nil || len(items.transparent) != 0 {
		test.Fatalf("unsupported platform: Off = %v, items = %v; want none", items.transparentOff, items.transparent)
	}
	transparentSupported = func() bool { return true }
	app.buildMenu()
	// Remote and virtual rules cannot carry the transparent proxy, nor a port forward, which is no proxy.
	ttAssertCaptureMenu(test, "Transparent Proxy", app.menuItems.transparentOff, app.menuItems.transparent, "socks", "alpha", "socks")
	// The rule of the TPROXY entry alone, as of the preset tproxy, is that of the transparent proxy as well.
	state.set(func(s *control.Snapshot) { s.TUNRule, s.TPROXYRule = "", "alpha" })
	app.updateStatus()
	ttAssertCaptureMenu(test, "Transparent Proxy", app.menuItems.transparentOff, app.menuItems.transparent, "alpha", "alpha", "socks")
	state.set(func(s *control.Snapshot) { s.TPROXYRule = "" })
	app.updateStatus()
	ttAssertCaptureMenu(test, "Transparent Proxy", app.menuItems.transparentOff, app.menuItems.transparent, "", "alpha", "socks")
	// A selection the menu does not list checks Off.
	for _, unlisted := range []string{"remote", "database"} {
		state.set(func(s *control.Snapshot) { s.TUNRule = unlisted })
		app.updateStatus()
		ttAssertCaptureMenu(test, "Transparent Proxy", app.menuItems.transparentOff, app.menuItems.transparent, "", "alpha", "socks")
	}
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
	state := &ttState{Snapshot: control.Snapshot{}}
	app := ttMenuApp(state)
	for _, setting := range []string{"", i18n.Chinese, i18n.English} {
		state.set(func(s *control.Snapshot) { s.Language = setting })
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

func TestBuildMenuStartupItem(test *testing.T) {
	state := &ttState{}
	app := ttMenuApp(state)
	app.buildMenu()
	if app.menuItems.startup != nil {
		test.Fatal("Launch at Startup is offered without a service manager")
	}
	for _, enabled := range []bool{false, true} {
		state.set(func(s *control.Snapshot) { s.Startup = appapi.Startup{Supported: true, Enabled: enabled} })
		app.buildMenu()
		item := app.menuItems.startup
		if item == nil || item.IsChecked() != enabled {
			test.Fatalf("Launch at Startup item = %v with the service installed = %v", item, enabled)
		}
		// A change from the web UI checks the item of the menu as it is.
		state.set(func(s *control.Snapshot) { s.Startup.Enabled = !enabled })
		app.updateStatus()
		if item.IsChecked() == enabled {
			test.Fatalf("Launch at Startup checked = %v once the service installed = %v", item.IsChecked(), !enabled)
		}
	}
}

func TestMenuViewCaptureUp(test *testing.T) {
	ttForceCaptureSupported(test)
	state := &ttState{Snapshot: control.Snapshot{
		TUNRule: "alpha",
		Rules: []api.Rule{
			{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, Running: true},
			{Name: "beta", Address: "127.0.0.1:1099", HTTP: true, Running: true},
		},
	}}
	app := ttMenuApp(state)
	// Selected, but not up yet: the rule alone.
	if label := app.view().transparentLabel; label != i18n.TransparentProxy()+" \u00b7 alpha" {
		test.Fatalf("Transparent Proxy entry before it is up = %q", label)
	}
	state.set(func(s *control.Snapshot) { s.Rules[0].Tun = "utun4" })
	view := app.view()
	if want := i18n.TransparentProxy() + " \u00b7 alpha (utun4)"; view.transparentLabel != want {
		test.Fatalf("Transparent Proxy entry once up = %q, want %q", view.transparentLabel, want)
	}
	if !strings.Contains(view.tooltip, i18n.TransparentProxy()+": alpha (utun4)") {
		test.Fatalf("tooltip = %q", view.tooltip)
	}
	// Both entries up: what each runs on.
	state.set(func(s *control.Snapshot) { s.Rules[0].TProxy, s.TPROXYRule = "nftables", "alpha" })
	if want := i18n.TransparentProxy() + " \u00b7 alpha (utun4 + nftables)"; app.view().transparentLabel != want {
		test.Fatalf("Transparent Proxy entry with both up = %q, want %q", app.view().transparentLabel, want)
	}
	state.set(func(s *control.Snapshot) {
		s.Rules[0].Tun, s.Rules[0].TProxy, s.TUNRule, s.TPROXYRule = "", "", "", ""
	})
	if view = app.view(); view.transparentLabel != i18n.TransparentProxy()+" \u00b7 "+i18n.Off() {
		test.Fatalf("Transparent Proxy entry once off = %q", view.transparentLabel)
	}
}
