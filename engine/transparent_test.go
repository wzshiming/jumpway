package engine

import (
	"maps"
	"net/netip"
	"slices"
	"testing"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
)

// ttNewTransparentApp is an app whose TUN opens through opener and whose TPROXY entry runs through fake.
func ttNewTransparentApp(test *testing.T, conf *config.Config, opener *ttTUNOpener, fake *ttTPROXY) *Engine {
	test.Helper()
	previousSupported := tproxySupported
	tproxySupported = true
	test.Cleanup(func() { tproxySupported = previousSupported })
	app, _ := ttNewTUNApp(test, conf, opener)
	app.runTPROXY = fake.run
	return app
}

// TestTransparentProxyAutoRunsBothEntries has one rule carry the TUN and the TPROXY capture side by side, each with
// the default rules of auto, the TPROXY capture told the routes of the TUN; rules of their own, both still running,
// change them in place, and one switch turns both off.
func TestTransparentProxyAutoRunsBothEntries(test *testing.T) {
	conf := &config.Config{
		Rules:   []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)},
		Capture: config.Capture{Mode: config.CaptureAuto, Rule: "alpha"},
	}
	opener, fake := &ttTUNOpener{}, &ttTPROXY{}
	app := ttNewTransparentApp(test, conf, opener, fake)
	reconfigure := &ttReconfigure{}
	app.reconfigureTUN = reconfigure.reconfigure
	ttStart(test, app)
	status := ttWaitStatus(test, app, func(status api.Status) bool {
		return status.Rules[0].Tun == "utun9" && status.Rules[0].TProxy == "tt-pf"
	})
	if status.Modes.TransparentProxy.Rule != "alpha" || status.Rules[1].Tun != "" || status.Rules[1].TProxy != "" {
		test.Fatalf("status = %+v, want alpha alone carrying both entries", status)
	}
	snapshot := app.Snapshot()
	if snapshot.TUNRule != "alpha" || snapshot.TPROXYRule != "alpha" {
		test.Fatalf("entries run from %q and %q, want alpha for both", snapshot.TUNRule, snapshot.TPROXYRule)
	}

	// The TUN routes every destination but the reserved ones; the TPROXY capture leaves to the TUN what comes
	// from the TUN's addresses, and captures the rest, as of a socket bound elsewhere,
	// with the default rules of auto, as they are: no rule is put before them.
	routes := opener.request(0).Routes
	if len(routes) == 0 || !slices.ContainsFunc(routes, func(p netip.Prefix) bool { return p.Addr().Is6() }) {
		test.Fatalf("TUN routes = %v, want both families", routes)
	}
	cfg := fake.request(0)
	var texts []string
	for _, r := range cfg.Rules {
		texts = append(texts, r.String())
	}
	// Fake IP is off: the rule of fake_ip matches nothing and is left out.
	if want := []string{"pass<-@tun_addresses", "udp->53", "tcp->53", "pass->@reserved,@local", "tcp", "udp"}; !slices.Equal(texts, want) {
		test.Fatalf("TPROXY rules = %q, want those of auto %q", texts, want)
	}
	if want := []netip.Prefix{netip.MustParsePrefix("198.18.0.1/32"), netip.MustParsePrefix("fd00:6a77:7761::1/128")}; !slices.Equal(cfg.Sets[config.TUNAddressesSet], want) {
		test.Fatalf("TPROXY set %s = %v, want the TUN's addresses %v", config.TUNAddressesSet, cfg.Sets[config.TUNAddressesSet], want)
	}
	if !slices.Equal(cfg.Sets[config.TUNRoutesSet], routes) {
		test.Fatalf("TPROXY set %s = %v, want the routes of the TUN %v", config.TUNRoutesSet, cfg.Sets[config.TUNRoutesSet], routes)
	}

	// IPv4 to the TUN, IPv6 and the DNS to the TPROXY capture, as rules of their own say: both still run, and take
	// them in place.
	runtimes := ttRuntimes(app)
	conf.TUN.Rules = []string{"pass->::/0", "tcp", "udp"}
	conf.TPROXY.Rules = []string{"udp->53", "tcp->53", "pass->0.0.0.0/0", "pass->@reserved,@local,@no_proxy", "tcp", "udp"}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	updates := fake.updated()
	if len(updates) == 0 || updates[len(updates)-1].Rules[2].String() != "pass->0.0.0.0/0" {
		test.Fatalf("TPROXY updates = %v, want its own rules", updates)
	}
	calls := reconfigure.calls()
	if len(calls) != 1 || slices.ContainsFunc(calls[0].Routes, func(p netip.Prefix) bool { return p.Addr().Is6() }) {
		test.Fatalf("TUN reconfigured with %+v, want the routes of IPv4 alone", calls)
	}
	if after := ttRuntimes(app); !maps.Equal(after, runtimes) || opener.calls.Load() != 1 {
		test.Fatalf("runtimes %v, want %v, and %d TUN opened: the captures of before take the share in place", after, runtimes, opener.calls.Load())
	}
	if runs, _, _ := fake.counts(); runs != 1 {
		test.Fatalf("TPROXY runs = %d, want the capture of before to take the share in place", runs)
	}

	// One switch turns both off, keeping the mode.
	if err := app.selectTransparentProxy(""); err != nil {
		test.Fatal(err)
	}
	ttWaitStatus(test, app, func(status api.Status) bool {
		return status.Rules[0].Running && status.Rules[0].Tun == "" && status.Rules[0].TProxy == ""
	})
	ttWaitUntil(test, "the TUN to close", opener.device(0).isClosed)
	stored, err := app.store.Load()
	if err != nil || stored.Capture != (config.Capture{Mode: config.CaptureAuto}) {
		test.Fatalf("stored capture = %+v, %v; want the mode kept, off", stored.Capture, err)
	}
}

// TestTransparentProxyPresetsRunOneEntry has the presets tun and tproxy run their entry alone, with no guard, as the
// TUN and the TPROXY entries ran before.
func TestTransparentProxyPresetsRunOneEntry(test *testing.T) {
	conf := &config.Config{
		Rules:   []config.Rule{ttTUNRule("alpha", 0)},
		Capture: config.Capture{Mode: config.CaptureTPROXY, Rule: "alpha"},
	}
	opener, fake := &ttTUNOpener{}, &ttTPROXY{}
	app := ttNewTransparentApp(test, conf, opener, fake)
	ttStart(test, app)
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].TProxy == "tt-pf" })
	if calls := opener.calls.Load(); calls != 0 {
		test.Fatalf("TUN open calls = %d under the preset tproxy, want none", calls)
	}
	cfg := fake.request(0)
	if _, ok := cfg.Sets[config.TUNRoutesSet]; ok || cfg.Rules[0].String() != "udp->53" {
		test.Fatalf("TPROXY config = %+v, want the default rules alone", cfg)
	}
	if err := app.selectTUN("alpha"); err != nil {
		test.Fatal(err)
	}
	status := ttWaitStatus(test, app, func(status api.Status) bool {
		return status.Rules[0].Tun == "utun9" && status.Rules[0].TProxy == ""
	})
	if status.Modes.TransparentProxy.Rule != "alpha" {
		test.Fatalf("transparent proxy rule = %q, want alpha", status.Modes.TransparentProxy.Rule)
	}
}
