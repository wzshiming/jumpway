package control

import (
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/settings"
)

func TestStatusModes(test *testing.T) {
	app, runtime := ttFakeApp(
		api.Rule{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true, Running: true},
		api.Rule{Name: "remote", Address: "0.0.0.0:2097", Remote: true, HTTP: true},
		api.Rule{Name: "database", Address: "127.0.0.1:15432", Target: "10.0.0.5:5432"},
		api.Rule{Name: "peer", Address: "virtual://x", Virtual: true, HTTP: true},
		api.Rule{Name: "socks", Address: "127.0.0.1:1081", Tun: "jumpway0"},
	)
	runtime.tunRule, app.systemProxyRule, app.language = "socks", "alpha", i18n.Chinese
	status := app.Status()
	want := appapi.Modes{
		SystemProxy: api.Mode{Supported: true, Rule: "alpha", Rules: []string{"alpha"}},
		// The proxies on this machine: not the remote rule, the virtual one, nor the database's port forward.
		TransparentProxy: api.Mode{Supported: api.TUNSupported || api.TPROXYSupported, Rule: "socks", Rules: []string{"alpha", "socks"}},
	}
	if !reflect.DeepEqual(status.Modes, want) {
		test.Fatalf("modes = %+v, want %+v", status.Modes, want)
	}
	if want := (appapi.Language{Current: i18n.CurrentLanguage(), Setting: i18n.Chinese, System: i18n.SystemLanguage()}); status.Language != want {
		test.Fatalf("language = %+v, want %+v", status.Language, want)
	}
	// The headless service, which leaves the system proxy alone, does not offer it; no rule leaves the lists empty,
	// not null.
	app, _ = ttFakeApp()
	app.noSystemProxy = true
	modes := app.Status().Modes
	if modes.SystemProxy.Supported || modes.SystemProxy.Rules == nil || modes.TransparentProxy.Rules == nil {
		test.Fatalf("modes of a headless controller without rules = %+v", modes)
	}
}

func TestSelectLanguage(test *testing.T) {
	test.Cleanup(func() { i18n.SetLanguage("") })
	app := newTestApp(test, &settings.Settings{})
	observer := &ttObserver{}
	app.SetObserver(observer)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}

	if err := app.SelectLanguage(i18n.Chinese); err != nil {
		test.Fatal(err)
	}
	if got := app.Status().Language; got != (appapi.Language{Current: i18n.Chinese, Setting: i18n.Chinese, System: i18n.SystemLanguage()}) {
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
	if got := app.Status().Language; got != (appapi.Language{Current: i18n.SystemLanguage(), System: i18n.SystemLanguage()}) {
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
