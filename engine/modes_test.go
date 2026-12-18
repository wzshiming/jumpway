package engine

import (
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/i18n"
)

func TestStatusModes(test *testing.T) {
	ttForceTUNSupported(test)
	previous := tproxySupported
	tproxySupported = false
	test.Cleanup(func() { tproxySupported = previous })
	app := &Engine{
		systemProxyRule: "alpha",
		tunRule:         "socks",
		language:        i18n.Chinese,
		rules: []*Rule{
			{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, Running: true},
			{Name: "remote", Address: "0.0.0.0:2097", Remote: true, HTTP: true},
			{Name: "database", Address: "127.0.0.1:15432", Target: "10.0.0.5:5432"},
			{Name: "peer", Address: "virtual://x", Virtual: true, HTTP: true},
			{Name: "socks", Address: "127.0.0.1:1081", Tun: "jumpway0"},
		},
	}
	status := app.Status()
	want := api.Modes{
		SystemProxy: api.Mode{Supported: true, Rule: "alpha", Rules: []string{"alpha"}},
		// The proxies on this machine: not the remote rule, the virtual one, nor the database's port forward.
		TUN:    api.Mode{Supported: true, Rule: "socks", Rules: []string{"alpha", "socks"}},
		TPROXY: api.Mode{Supported: false, Rules: []string{"alpha", "socks"}},
	}
	if !reflect.DeepEqual(status.Modes, want) {
		test.Fatalf("modes = %+v, want %+v", status.Modes, want)
	}
	if want := (api.Language{Current: i18n.CurrentLanguage(), Setting: i18n.Chinese, System: i18n.SystemLanguage()}); status.Language != want {
		test.Fatalf("language = %+v, want %+v", status.Language, want)
	}
	// The headless service, which leaves the system proxy alone, does not offer it; no rule leaves the lists empty,
	// not null.
	app = &Engine{noSystemProxy: true}
	modes := app.Status().Modes
	if modes.SystemProxy.Supported || modes.SystemProxy.Rules == nil || modes.TUN.Rules == nil || modes.TPROXY.Rules == nil {
		test.Fatalf("modes of a headless engine without rules = %+v", modes)
	}
}

func TestSelectMode(test *testing.T) {
	recorded := ttRecordSystemProxy(test)
	app, _ := ttNewTUNApp(test, &config.Config{
		Rules: []config.Rule{
			ttTUNRule("alpha", 0),
			{Name: "socks", Listen: config.Listen{Host: "127.0.0.1", Protocols: []config.Protocol{{Type: config.ProtocolSOCKS5}}}},
		},
	}, &ttTUNOpener{})
	ttStart(test, app)

	for _, refused := range []struct{ mode, name, want string }{
		{"proxy", "alpha", `mode "proxy" is unknown`},
		{api.ModeSystemProxy, "socks", `mode "system-proxy" cannot run from rule "socks"`},
		{api.ModeTUN, "missing", `mode "tun" cannot run from rule "missing"`},
	} {
		if err := app.SelectMode(refused.mode, refused.name); err == nil || err.Error() != refused.want {
			test.Fatalf("SelectMode(%q, %q) = %v, want %q", refused.mode, refused.name, err, refused.want)
		}
	}
	if calls := recorded(); len(calls) != 0 {
		test.Fatalf("refused selections set the system proxy: %q", calls)
	}

	if err := app.SelectMode(api.ModeSystemProxy, "alpha"); err != nil {
		test.Fatal(err)
	}
	if rule := app.Status().Modes.SystemProxy.Rule; rule != "alpha" {
		test.Fatalf("system proxy rule = %q, want alpha", rule)
	}
	if calls := recorded(); len(calls) != 1 || calls[0] != app.Snapshot().LocalProxyAddress("alpha") {
		test.Fatalf("system proxy calls = %q, want the address of alpha", calls)
	}

	// The TUN entry is saved in the config, as the tray saves it, and comes up.
	if err := app.SelectMode(api.ModeTUN, "alpha"); err != nil {
		test.Fatal(err)
	}
	if rule := app.Status().Modes.TUN.Rule; rule != "alpha" {
		test.Fatalf("TUN rule = %q, want alpha", rule)
	}
	conf, err := app.store.Load()
	if err != nil {
		test.Fatal(err)
	}
	if want := (config.Capture{Mode: config.CaptureTUN, Rule: "alpha"}); conf.Capture != want {
		test.Fatalf("saved capture = %+v, want %+v", conf.Capture, want)
	}
	ttWaitStatus(test, app, func(status api.Status) bool {
		for _, rule := range status.Rules {
			if rule.Name == "alpha" {
				return rule.Tun != ""
			}
		}
		return false
	})

	if err := app.SelectMode(api.ModeTUN, ""); err != nil {
		test.Fatal(err)
	}
	if conf, err = app.store.Load(); err != nil || conf.Capture != (config.Capture{}) || app.Status().Modes.TUN.Rule != "" {
		test.Fatalf("capture after turning the TUN off = %+v, %v", conf.Capture, err)
	}

	// An engine that leaves the system proxy alone refuses to set it.
	app.noSystemProxy = true
	if err := app.SelectMode(api.ModeSystemProxy, ""); err == nil || !strings.Contains(err.Error(), "not offered") {
		test.Fatalf("SelectMode of the system proxy of a headless engine = %v, want it refused", err)
	}
}

func TestSelectLanguage(test *testing.T) {
	test.Cleanup(func() { i18n.SetLanguage("") })
	app := newTestApp(test, &config.Config{})
	observer := &ttObserver{}
	app.SetObserver(observer)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}

	if err := app.SelectLanguage(i18n.Chinese); err != nil {
		test.Fatal(err)
	}
	if got := app.Status().Language; got != (api.Language{Current: i18n.Chinese, Setting: i18n.Chinese, System: i18n.SystemLanguage()}) {
		test.Fatalf("language after choosing Chinese = %+v", got)
	}
	if i18n.Off() != "关闭" {
		test.Fatalf("messages after choosing Chinese read %q", i18n.Off())
	}
	// The tray is rebuilt once the language applies, so that it reads in it.
	if observer.rebuilds.Load() == 0 || observer.language.Load() != i18n.Chinese {
		test.Fatalf("observer rebuilt %d times, last in %q", observer.rebuilds.Load(), observer.language.Load())
	}
	conf, err := app.store.Load()
	if err != nil || conf.Language != i18n.Chinese {
		test.Fatalf("saved language = %q, %v", conf.Language, err)
	}

	if err := app.SelectLanguage("fr"); err == nil || err.Error() != `language "fr" is unknown` {
		test.Fatalf("SelectLanguage(fr) = %v, want it refused", err)
	}
	if status := app.Status(); status.Error != "" || status.Language.Setting != i18n.Chinese {
		test.Fatalf("a refused language changed the status: %+v", status)
	}

	if err := app.SelectLanguage(""); err != nil {
		test.Fatal(err)
	}
	if got := app.Status().Language; got != (api.Language{Current: i18n.SystemLanguage(), System: i18n.SystemLanguage()}) {
		test.Fatalf("language after following the system = %+v", got)
	}
	if conf, err = app.store.Load(); err != nil || conf.Language != "" {
		test.Fatalf("saved language after following the system = %q, %v", conf.Language, err)
	}
}

// ttObserver counts the rebuilds of a tray, and records the language the last one read in.
type ttObserver struct {
	rebuilds atomic.Int32
	language atomic.Value
}

func (observer *ttObserver) Rebuild() error {
	observer.rebuilds.Add(1)
	observer.language.Store(i18n.CurrentLanguage())
	return nil
}

func (*ttObserver) Update() {}
