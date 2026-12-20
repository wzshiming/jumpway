package engine

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/tun"
)

// ttReconfigure stands in for tun.Device.Reconfigure, recording the configs it is given and failing with err.
type ttReconfigure struct {
	mu      sync.Mutex
	err     error
	configs []tun.Config
}

func (fake *ttReconfigure) reconfigure(ctx context.Context, dev *tun.Device, cfg tun.Config) ([]string, error) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	fake.configs = append(fake.configs, cfg)
	return nil, fake.err
}

func (fake *ttReconfigure) calls() []tun.Config {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return slices.Clone(fake.configs)
}

// ttRuntimes are the runtimes of app's rules by name, read on the actions worker.
func ttRuntimes(app *Engine) map[string]*ruleRuntime {
	var runtimes map[string]*ruleRuntime
	_ = app.doSync(func() error {
		runtimes = maps.Clone(app.runtimes)
		return nil
	})
	return runtimes
}

// ttSaveAndReload saves conf and reloads app with it.
func ttSaveAndReload(test *testing.T, app *Engine, conf *config.Config) {
	test.Helper()
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
}

// ttStartTUN starts app on conf with the TUN of its first rule selected, and returns the opener and the fake Reconfigure of its TUN.
func ttStartTUN(test *testing.T, conf *config.Config, err error) (*Engine, *ttTUNOpener, *ttReconfigure, *ttBypassRecorder) {
	test.Helper()
	opener := &ttTUNOpener{}
	app, recorder := ttNewTUNApp(test, conf, opener)
	reconfigure := &ttReconfigure{err: err}
	app.reconfigureTUN = reconfigure.reconfigure
	ttStart(test, app)
	app.selectTUN(conf.Rules[0].Name)
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Running && status.Rules[0].Tun == "utun9" })
	conf.Capture = config.Capture{Mode: config.CaptureTUN, Rule: conf.Rules[0].Name}
	return app, opener, reconfigure, recorder
}

func TestReloadUpdatesTheTUNInPlace(test *testing.T) {
	conf := &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)}}
	app, opener, reconfigure, _ := ttStartTUN(test, conf, nil)
	runtimes := ttRuntimes(app)
	changes := []struct {
		name  string
		apply func()
	}{
		{name: "tun.rules", apply: func() { conf.TUN.Rules = []string{"pass->11.0.0.0/8", "tcp", "udp"} }},
		{name: "tun.sets", apply: func() {
			conf.TUN.Rules = []string{"pass->@office", "tcp", "udp"}
			conf.TUN.Sets = map[string][]string{"office": {"12.0.0.0/8"}}
		}},
	}
	for index, change := range changes {
		change.apply()
		ttSaveAndReload(test, app, conf)
		want := tunConfig(nil, conf.TUN)
		calls := reconfigure.calls()
		if len(calls) != index+1 || !reflect.DeepEqual(calls[index], want) {
			test.Fatalf("after changing %s Reconfigure got %+v, want %d calls, the last with %+v", change.name, calls, index+1, want)
		}
		if opened, closed := opener.calls.Load(), opener.device(0).isClosed(); opened != 1 || closed {
			test.Fatalf("after changing %s: open calls = %d, device closed = %v; want the device kept", change.name, opened, closed)
		}
		// The rules keep running, their bypass on the routes the TUN holds now.
		if got, want := app.tunRoutes.load(), netset.PrefixesOf(want.Routes...); !got.Equal(want) {
			test.Fatalf("after changing %s the bypass keeps %v out of the TUN, want %v", change.name, got, want)
		}
		if after := ttRuntimes(app); !maps.Equal(after, runtimes) {
			test.Fatalf("after changing %s the runtimes are %v, want %v: no rule restarts", change.name, after, runtimes)
		}
		ttWaitStatus(test, app, func(status api.Status) bool {
			return status.Rules[0].Running && status.Rules[0].Tun == "utun9" && status.Rules[1].Running
		})
	}
	// The same settings again change nothing.
	ttSaveAndReload(test, app, conf)
	if calls := reconfigure.calls(); len(calls) != len(changes) {
		test.Fatalf("an unchanged reload reconfigured the TUN: %d calls, want %d", len(calls), len(changes))
	}

	// What the TUN cannot change in place opens it again, as before.
	conf.TUN.MTU = 1400
	ttSaveAndReload(test, app, conf)
	ttWaitUntil(test, "the TUN to reopen after changing tun.mtu", func() bool { return opener.calls.Load() == 2 })
	ttWaitUntil(test, "the previous device to close", opener.device(0).isClosed)
	if calls := reconfigure.calls(); len(calls) != len(changes) {
		test.Fatalf("changing tun.mtu reconfigured the TUN: %d calls, want %d", len(calls), len(changes))
	}
	if got := opener.request(1); got.MTU != 1400 {
		test.Fatalf("reopened the TUN with MTU %d, want 1400", got.MTU)
	}
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Running && status.Rules[0].Tun == "utun9" })
}

func TestAPortForwardCarriesNoCapture(test *testing.T) {
	forward := config.Rule{Name: "database", Listen: config.Listen{Host: "127.0.0.1"}, Forward: config.Forward{Host: "127.0.0.1", Port: 9}}
	conf := &config.Config{Rules: []config.Rule{forward, ttTUNRule("alpha", 0)}}
	opener := &ttTUNOpener{}
	app, _ := ttNewTUNApp(test, conf, opener)
	ttStart(test, app)
	// A port forward is no proxy: it is not offered, and a selection of it is refused.
	if rules := app.Status().Modes.TransparentProxy.Rules; !slices.Equal(rules, []string{"alpha"}) {
		test.Fatalf("TUN rules = %q, want only alpha", rules)
	}
	if err := app.SelectMode(api.ModeTUN, "database"); err == nil || err.Error() != fmt.Sprintf("mode %q cannot run from rule %q", api.ModeTUN, "database") {
		test.Fatalf("SelectMode(tun, database) = %v, want it refused", err)
	}
	// A config that still names it, as an older one may, starts no capture and fails nothing.
	app.selectTUN("database")
	status := app.Status()
	if status.Modes.TransparentProxy.Rule != "" || status.Error != "" || !status.Rules[0].Running || status.Rules[0].Tun != "" {
		test.Fatalf("status after selecting the TUN of a port forward = %+v", status)
	}
	if opened := opener.calls.Load(); opened != 0 {
		test.Fatalf("open calls = %d, want no TUN", opened)
	}
}

func TestReloadReopensTheTUNWhenItsUpdateFails(test *testing.T) {
	conf := &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}}
	app, opener, reconfigure, _ := ttStartTUN(test, conf, errors.New("tt: the helper refused"))
	conf.TUN.Rules = []string{"pass->11.0.0.0/8", "tcp", "udp"}
	ttSaveAndReload(test, app, conf)
	// The update failed: the TUN opens again with the new settings, as any change of them did before.
	if calls := reconfigure.calls(); len(calls) != 1 {
		test.Fatalf("Reconfigure calls = %d, want 1", len(calls))
	}
	ttWaitUntil(test, "the TUN to reopen", func() bool { return opener.calls.Load() == 2 })
	ttWaitUntil(test, "the previous device to close", opener.device(0).isClosed)
	if got, want := opener.request(1), tunConfig(nil, conf.TUN); !reflect.DeepEqual(got, want) {
		test.Fatalf("reopened the TUN with %+v, want %+v", got, want)
	}
	ttWaitStatus(test, app, func(status api.Status) bool {
		return status.Rules[0].Running && status.Rules[0].Tun == "utun9" && status.Rules[0].Error == ""
	})
}

func TestReloadUpdatesTheTPROXYCaptureInPlace(test *testing.T) {
	for _, scenario := range []struct {
		name string
		err  error
	}{
		{name: "updated"},
		{name: "update failed", err: errors.New("tt: nft refused the rules")},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			fake := &ttTPROXY{updateErr: scenario.err}
			conf := &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}}
			app := ttNewTPROXYApp(test, conf, fake)
			ttStart(test, app)
			app.selectTPROXY("alpha")
			running := func(status api.Status) bool { return status.Rules[0].Running && status.Rules[0].TProxy == "tt-pf" }
			ttWaitStatus(test, app, running)
			conf.Capture = config.Capture{Mode: config.CaptureTPROXY, Rule: "alpha"}
			conf.TPROXY.Rules = []string{"udp->53", "tcp->53", "pass->@reserved,@local,@office", "tcp", "udp"}
			conf.TPROXY.Sets = map[string][]string{"office": {"172.16.0.0/12"}}
			ttSaveAndReload(test, app, conf)
			want := tproxyConfig(nil, conf.TPROXY)
			if scenario.err == nil {
				if updates := fake.updated(); len(updates) != 1 || !reflect.DeepEqual(updates[0].Rules, want.Rules) || !reflect.DeepEqual(updates[0].Sets, want.Sets) {
					test.Fatalf("updates %+v, want one with %+v", updates, want)
				}
				if runs, _, _ := fake.counts(); runs != 1 {
					test.Fatalf("capture runs = %d, want the capture kept", runs)
				}
				ttWaitStatus(test, app, running)
				// A change of the backend opens the capture again.
				conf.TPROXY.Backend = config.TPROXYBackendNFTables
				ttSaveAndReload(test, app, conf)
				ttWaitUntil(test, "the capture to reopen", func() bool { runs, _, _ := fake.counts(); return runs == 2 })
				ttWaitStatus(test, app, running)
				if updates := fake.updated(); len(updates) != 1 {
					test.Fatalf("a change of the backend updated the capture: %+v", updates)
				}
				if got := fake.request(1); got.Backend != config.TPROXYBackendNFTables {
					test.Fatalf("reopened the capture with backend %q", got.Backend)
				}
				return
			}
			// The helper kept the rules of before; the capture opens again with the new ones.
			ttWaitUntil(test, "the capture to reopen", func() bool { runs, _, _ := fake.counts(); return runs == 2 })
			ttWaitStatus(test, app, running)
			if got := fake.request(1); !reflect.DeepEqual(got, want) {
				test.Fatalf("reopened the capture with %+v, want %+v", got, want)
			}
		})
	}
}
