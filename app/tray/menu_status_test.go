package tray

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/gogpu/systray"
	"github.com/wzshiming/jumpway/engine"
	"github.com/wzshiming/jumpway/i18n"
)

func TestRuleEntries(test *testing.T) {
	rules := []engine.Rule{
		{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, Running: true},
		{Name: "beta", Address: "127.0.0.1:1099", HTTP: true, Attempt: 3},
		{Name: "remote", Address: "0.0.0.0:2097", Remote: true, HTTP: true, Running: true},
		{Name: "database", Address: "127.0.0.1:15432", Target: "10.0.0.5:5432"},
		{Name: "wildcard", ListenAddress: "0.0.0.0:1197", HTTP: true},
		{Name: "socks", Address: "127.0.0.1:1081", Running: true},
	}
	want := []ruleEntry{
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
	if got := ruleEntries(rules); !reflect.DeepEqual(got, want) {
		test.Fatalf("rule entries = %#v, want %#v", got, want)
	}
}

func TestMenuViewStatus(test *testing.T) {
	ttForceCaptureSupported(test)
	state := &ttState{Snapshot: engine.Snapshot{
		WebAddress: "127.0.0.1:1098",
		Rules: []engine.Rule{
			{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, Running: true},
			{Name: "socks", Address: "127.0.0.1:1081"},
		},
	}}
	app := ttMenuApp(state)
	before := app.view()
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
	after := app.view()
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
	if header := app.view().header; header != "\u26a0 config broken\u2026" {
		test.Fatalf("header with a config error = %q", header)
	}
	state.set(func(s *engine.Snapshot) { s.Rules, s.LastErr = nil, nil })
	if header := app.view().header; header != "JumpWay \u00b7 "+i18n.NoRules() {
		test.Fatalf("header without rules = %q", header)
	}
}

func TestUpdateStatusRelabels(test *testing.T) {
	ttForceCaptureSupported(test)
	state := &ttState{Snapshot: engine.Snapshot{Rules: []engine.Rule{
		{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true},
	}}}
	labels := map[*systray.MenuItem]string{}
	swap(test, &setItemLabel, func(item *systray.MenuItem, label string) { labels[item] = label })
	app := ttMenuApp(state)
	app.buildMenu()
	items := app.menuItems
	state.set(func(s *engine.Snapshot) {
		s.WebAddress = "127.0.0.1:1098"
		s.Rules[0].Running = true
		s.SystemProxyRule, s.TPROXYRule = "alpha", "alpha"
	})
	app.updateStatus()
	view := app.view()
	for _, check := range []struct {
		item *systray.MenuItem
		want string
	}{
		{items.header, view.header},
		{items.web, view.web},
		{items.proxy, i18n.SystemProxy() + " \u00b7 alpha"},
		{items.tunMenu, i18n.TUN() + " \u00b7 " + i18n.Off()},
		{items.tproxyMenu, i18n.TPROXY() + " \u00b7 alpha"},
		{items.rules["alpha"], view.rules[0].status},
	} {
		if labels[check.item] != check.want {
			test.Errorf("label = %q, want %q", labels[check.item], check.want)
		}
	}
	if items.web.IsDisabled() {
		test.Fatal("the Web UI entry stayed disabled once the Web UI listened")
	}
	if app.tooltip != view.tooltip {
		test.Fatalf("tooltip = %q, want %q", app.tooltip, view.tooltip)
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
