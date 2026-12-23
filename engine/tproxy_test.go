package engine

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/plugin"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/tproxy"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
)

// ttTPROXY stands in for the packet filter: the App's runTPROXY runs the real capture side in this process, as with administrator privileges, with a capture that opens through open and serves until ctx ends, and bypass sockets it records.
type ttTPROXY struct {
	mu       sync.Mutex
	err      error
	denied   bool
	requests []tproxy.Config
	// updateErr fails every Capture.Update, which updates records otherwise.
	updateErr error
	updates   []tproxy.Config
	runs      int
	dialed    []string
	listens   int
}

func (fake *ttTPROXY) open(ctx context.Context, cfg tproxy.Config) (*tproxy.Capture, error) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	fake.requests = append(fake.requests, cfg)
	if fake.err != nil {
		return nil, fake.err
	}
	return &tproxy.Capture{Backend: "tt-pf"}, nil
}

func (fake *ttTPROXY) run(ctx context.Context, args []string, out io.Writer, _ tproxyelevated.RunFunc) error {
	fake.mu.Lock()
	fake.runs++
	denied := fake.denied
	fake.mu.Unlock()
	if denied {
		return tproxyelevated.ErrDenied
	}
	return fake.relayer().Run(ctx, args, out)
}

func (fake *ttTPROXY) relayer() tproxyelevated.Relayer {
	return tproxyelevated.Relayer{
		Open: fake.open,
		Serve: func(ctx context.Context, _ *tproxy.Capture, _ netflow.Handler, _ tproxy.Options) error {
			<-ctx.Done()
			return ctx.Err()
		},
		Update: fake.update,
		Dialer: &net.Dialer{Control: func(network, address string, _ syscall.RawConn) error {
			fake.mu.Lock()
			fake.dialed = append(fake.dialed, address)
			fake.mu.Unlock()
			return nil
		}},
		PacketListener: netflow.ListenPacketFunc(func(ctx context.Context, network, address string) (net.PacketConn, error) {
			fake.mu.Lock()
			fake.listens++
			fake.mu.Unlock()
			var lc net.ListenConfig
			return lc.ListenPacket(ctx, network, address)
		}),
	}
}

func (fake *ttTPROXY) update(ctx context.Context, _ *tproxy.Capture, cfg tproxy.Config) error {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.updateErr != nil {
		return fake.updateErr
	}
	fake.updates = append(fake.updates, cfg)
	return nil
}

// updated are the configs of the updates the capture took.
func (fake *ttTPROXY) updated() []tproxy.Config {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return slices.Clone(fake.updates)
}

func (fake *ttTPROXY) request(index int) tproxy.Config {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return fake.requests[index]
}

func (fake *ttTPROXY) counts() (runs, dialed, listens int) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return fake.runs, len(fake.dialed), fake.listens
}

// ttNewTPROXYApp is an app whose TPROXY entry runs through fake.
func ttNewTPROXYApp(test *testing.T, conf *config.Config, fake *ttTPROXY) *Engine {
	test.Helper()
	ttForceTUNSupported(test)
	previousSupported := tproxySupported
	tproxySupported = true
	// Registered before newTestApp's cleanup, so it runs once the app has stopped.
	test.Cleanup(func() { tproxySupported = previousSupported })
	// On Windows the app opens its own sockets itself, not through the relayer: fake opens those too.
	previousStart := startTPROXYCapture
	test.Cleanup(func() { startTPROXYCapture = previousStart })
	startTPROXYCapture = func(ctx context.Context, opts tunproxy.TProxyOptions) (*tunproxy.TProxyCapture, error) {
		relayer := fake.relayer()
		opts.Dialer, opts.PacketListener = relayer.Dialer, relayer.PacketListener
		return previousStart(ctx, opts)
	}
	app, _ := ttNewTUNApp(test, conf, &ttTUNOpener{})
	app.runTPROXY = fake.run
	return app
}

func ttSelectedTPROXY(app *Engine) string {
	app.mu.Lock()
	defer app.mu.Unlock()
	return app.tproxyRule
}

// ttAssertTPROXYChoices fails unless exactly the named rules can carry the TPROXY entry, as a tray offers them, with only
// selected selected, or none when selected is empty.
func ttAssertTPROXYChoices(test *testing.T, app *Engine, selected string, names ...string) {
	test.Helper()
	snapshot := app.Snapshot()
	ttAssertCaptureChoices(test, "TPROXY", snapshot, snapshot.TPROXYRule, selected, names)
}

func TestSelectTPROXYServesCaptureThroughTheRule(test *testing.T) {
	fake := &ttTPROXY{}
	app := ttNewTPROXYApp(test, &config.Config{
		NoProxy: config.NoProxy{List: []string{"10.0.0.0/8", "192.0.2.7", "example.invalid"}},
		Rules:   []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)},
	}, fake)
	target := ttHTTPTarget(test)
	ttStart(test, app)
	ttAssertTPROXYChoices(test, app, "", "alpha", "beta")
	if runs, dialed, listens := fake.counts(); runs != 0 || dialed != 0 || listens != 0 {
		test.Fatalf("launch ran %d captures, dialed %d and listened %d bypass sockets, want none", runs, dialed, listens)
	}
	app.selectTPROXY("alpha")
	ttAssertTPROXYChoices(test, app, "alpha", "alpha", "beta")
	ttAssertTUNChoices(test, app, "", "alpha", "beta")
	status := ttWaitStatus(test, app, func(status api.Status) bool {
		return status.Rules[0].Running && status.Rules[0].TProxy == "tt-pf" && status.Rules[1].Running
	})
	if status.Rules[0].Tun != "" || status.Rules[1].TProxy != "" {
		test.Fatalf("status = %+v, want TPROXY tt-pf on alpha only and no TUN", status.Rules)
	}
	want := tproxy.Config{
		Rules: ttTPROXYRules(test, config.DefaultTPROXYRules...),
		Sets:  rule.Sets{config.NoProxySet: {netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.0.2.7/32")}},
	}
	if got := fake.request(0); !reflect.DeepEqual(got, want) {
		test.Fatalf("opened TPROXY with %+v, want %+v", got, want)
	}
	data, err := json.Marshal(status.Rules[0])
	if err != nil {
		test.Fatal(err)
	}
	if !strings.Contains(string(data), `"tproxy":"tt-pf"`) {
		test.Fatalf("alpha JSON = %s, want tproxy tt-pf", data)
	}
	// The rules' own connections leave through the capture side's bypass sockets, which the redirection leaves alone.
	for index := range status.Rules {
		proxy := &url.URL{Scheme: "http", Host: status.Rules[index].Address}
		if code, err := requestThrough(test, proxy, target.URL); err != nil || code != http.StatusOK {
			test.Fatalf("request through rule %d = %d, %v; want 200", index, code, err)
		}
	}
	if _, dialed, _ := fake.counts(); dialed != 2 {
		test.Fatalf("bypass dialed %d, want each rule's dial through it", dialed)
	}
	// The TUN and TPROXY turn each other off.
	app.selectTUN("beta")
	status = ttWaitStatus(test, app, func(status api.Status) bool {
		return status.Rules[0].Running && status.Rules[1].Running && status.Rules[1].Tun == "utun9"
	})
	if status.Rules[0].TProxy != "" || ttSelectedTPROXY(app) != "" {
		test.Fatalf("status = %+v with TPROXY selection %q, want TPROXY off once the TUN is on", status.Rules, ttSelectedTPROXY(app))
	}
	ttAssertTPROXYChoices(test, app, "", "alpha", "beta")
	ttAssertTUNChoices(test, app, "beta", "alpha", "beta")
	app.selectTPROXY("alpha")
	status = ttWaitStatus(test, app, func(status api.Status) bool {
		return status.Rules[0].TProxy == "tt-pf" && status.Rules[1].Running
	})
	if status.Rules[1].Tun != "" || ttSelectedTUN(app) != "" {
		test.Fatalf("status = %+v with TUN selection %q, want the TUN off once TPROXY is on", status.Rules, ttSelectedTUN(app))
	}
	ttAssertTUNChoices(test, app, "", "alpha", "beta")
	if conf, err := app.store.Load(); err != nil || conf.Capture != (config.Capture{Mode: config.CaptureTPROXY, Rule: "alpha"}) {
		test.Fatalf("stored capture = %+v, %v; want the TPROXY entry of alpha in place of the TUN", conf, err)
	}
	app.selectTPROXY("")
	ttAssertTPROXYChoices(test, app, "", "alpha", "beta")
	// Off is the one switch of the transparent proxy: its share of the traffic stays for the next time.
	if conf, err := app.store.Load(); err != nil || conf.Capture != (config.Capture{Mode: config.CaptureTPROXY}) {
		test.Fatalf("stored capture = %+v, %v; want the preset tproxy alone once off", conf.Capture, err)
	}
	status = ttWaitStatus(test, app, func(status api.Status) bool {
		return status.Rules[0].Running && status.Rules[0].TProxy == "" && status.Rules[1].Running
	})
	if app.tproxyEscape.Relayed() {
		test.Fatal("the rules' sockets still go through the capture side once TPROXY is off")
	}
	if code, err := requestThrough(test, &url.URL{Scheme: "http", Host: status.Rules[1].Address}, target.URL); err != nil || code != http.StatusOK {
		test.Fatalf("request through beta once TPROXY is off = %d, %v; want 200", code, err)
	}
	if _, dialed, _ := fake.counts(); dialed != 2 {
		test.Fatalf("bypass dialed %d once TPROXY is off, want the dial direct", dialed)
	}
}

func TestSelectTPROXYOpenFailureStopsTheRule(test *testing.T) {
	for _, scenario := range []struct {
		name string
		fake *ttTPROXY
		want string
		err  string
	}{
		{name: "denied", fake: &ttTPROXY{denied: true}, want: i18n.TPROXYDenied(), err: tproxyelevated.ErrDenied.Error()},
		{name: "open failed", fake: &ttTPROXY{err: errors.New("tt: no packet filter")}, want: i18n.TPROXYFailed(), err: "tt: no packet filter"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			app := ttNewTPROXYApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}}, scenario.fake)
			ttStart(test, app)
			app.selectTPROXY("alpha")
			status := ttWaitStatus(test, app, func(status api.Status) bool {
				return !status.Rules[0].Running && status.Rules[0].Error != ""
			})
			if got := status.Rules[0].Error; !strings.HasPrefix(got, scenario.want) || !strings.Contains(got, scenario.err) {
				test.Fatalf("alpha error = %q, want %q with %q", got, scenario.want, scenario.err)
			}
			if status.Rules[0].TProxy != "" || app.tproxyEscape.Relayed() {
				test.Fatalf("alpha TPROXY = %q and sockets relayed %v after a failed open, want neither", status.Rules[0].TProxy, app.tproxyEscape.Relayed())
			}
		})
	}
}

func TestSelectTPROXYOpensTheConfiguredCapture(test *testing.T) {
	fake := &ttTPROXY{}
	conf := &config.Config{
		NoProxy:       config.NoProxy{List: []string{"10.0.0.0/8"}},
		Rules:         []config.Rule{ttTUNRule("alpha", 0)},
		UDP:           config.UDP{Mode: config.UDPModeBlock},
		Compatibility: ttTailscaleOn,
		TPROXY: config.TPROXY{
			Backend: config.TPROXYBackendNFTables,
			Rules:   []string{"tcp->192.168.1.1,@office", "pass->@reserved,@local,@no_proxy", "pass:udp->3478", "tcp", "udp"},
			Sets:    map[string][]string{"office": {"172.16.0.1", "fd00::/8"}},
		},
	}
	served := make(chan tunproxy.TProxyOptions, 2)
	previous := startTPROXYCapture
	test.Cleanup(func() { startTPROXYCapture = previous })
	startTPROXYCapture = func(ctx context.Context, opts tunproxy.TProxyOptions) (*tunproxy.TProxyCapture, error) {
		served <- opts
		return previous(ctx, opts)
	}
	app := ttNewTPROXYApp(test, conf, fake)
	ttStart(test, app)
	app.selectTPROXY("alpha")
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Running && status.Rules[0].TProxy == "tt-pf" })
	// With the plugin tailscale, whatever the rule's UDP mode, the UDP of VPN tunnels leaves through the sockets the capture leaves alone.
	select {
	case opts := <-served:
		if opts.Flows.TunnelUDP != netflow.PacketListener(&app.tproxyEscape) || opts.Flows.Tunnel == nil {
			test.Fatalf("TPROXY served with TunnelUDP %#v, want the sockets the capture leaves alone", opts.Flows.TunnelUDP)
		}
	case <-time.After(ttWait):
		test.Fatal("no TPROXY served")
	}
	want := tproxy.Config{
		Backend: config.TPROXYBackendNFTables,
		Rules:   ttTPROXYRules(test, conf.TPROXY.Rules...),
		Sets: rule.Sets{
			"office":          {netip.MustParsePrefix("172.16.0.1/32"), netip.MustParsePrefix("fd00::/8")},
			config.NoProxySet: {netip.MustParsePrefix("10.0.0.0/8")},
			"tailscale":       ttTailscale,
		},
	}
	if got := fake.request(0); !reflect.DeepEqual(got, want) {
		test.Fatalf("opened TPROXY with %+v, want %+v", got, want)
	}

	// A change of the settings reopens the capture with them; without no_proxy networks, rules leave the set out.
	// The config holds the selection, so a config saved whole keeps it.
	conf.Capture = config.Capture{Mode: config.CaptureTPROXY, Rule: "alpha"}
	conf.TPROXY.Rules = nil
	conf.NoProxy.List = []string{"example.invalid"}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	ttWaitUntil(test, "the capture to reopen", func() bool {
		runs, _, _ := fake.counts()
		return runs >= 2
	})
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Running && status.Rules[0].TProxy == "tt-pf" })
	want = tproxy.Config{
		Backend: config.TPROXYBackendNFTables,
		Rules:   ttTPROXYRules(test, "udp->53", "tcp->53", "pass->@reserved,@local", "tcp", "udp"),
		Sets:    rule.Sets{"office": want.Sets["office"], "tailscale": ttTailscale},
	}
	if got := fake.request(1); !reflect.DeepEqual(got, want) {
		test.Fatalf("reopened TPROXY with %+v, want %+v", got, want)
	}
}

func TestTPROXYConfigDropsARuleOfNoProxyAloneWithoutNoProxyNetworks(test *testing.T) {
	got := tproxyConfig(nil, config.TPROXY{Rules: []string{"pass->@no_proxy", "pass->@no_proxy,@local", "pass->@no_proxy:443", "pass:tls->@no_proxy,example.com", "pass<-@no_proxy", "tcp->443<-@no_proxy,10.0.0.0/8", "tcp"}})
	if want := ttTPROXYRules(test, "pass->@local", "pass:tls->example.com", "tcp->443<-10.0.0.0/8", "tcp"); !reflect.DeepEqual(got.Rules, want) || got.Sets != nil {
		test.Fatalf("rules %v sets %v, want %v and no sets", got.Rules, got.Sets, want)
	}
}

func TestCaptureRulesLeaveOutTheRulesThePluginsLeaveUnreached(test *testing.T) {
	// A rule of the overlay networks of its own is never reached after the rule of the plugin tailscale once no_proxy
	// holds no networks.
	settings := config.TUN{Rules: []string{"pass->@tailscale", "pass->100.64.0.0/10,fd7a:115c:a1e0::/48,@no_proxy", "tcp", "udp"}}.WithDefaults("", plugin.Enabled(ttTailscaleOn))
	rules, _ := tunRules(nil, settings)
	if want := ttTPROXYRules(test, "pass->@tailscale", "tcp", "udp"); !reflect.DeepEqual(rules, want) {
		test.Fatalf("rules %v, want %v", rules, want)
	}
	rules, _ = tunRules([]string{"192.0.2.0/24"}, settings)
	if want := ttTPROXYRules(test, settings.Rules...); !reflect.DeepEqual(rules, want) {
		test.Fatalf("rules with no_proxy %v, want %v", rules, want)
	}
}

func TestDNSDirectFollowsTheTCPRules(test *testing.T) {
	cfg := tproxyConfig([]string{"203.0.113.0/24"}, config.TPROXY{})
	// With rules of their own, the DNS servers they let through are asked directly.
	tunRules, tunSets := tunRules(nil, config.TUN{Rules: []string{"udp->53", "tcp->53", "pass->@reserved", "tcp", "udp"}})
	for _, scenario := range []struct {
		name   string
		rules  []rule.Rule
		sets   rule.Sets
		direct map[string]bool
	}{
		{name: "tproxy defaults", rules: cfg.Rules, sets: cfg.Sets, direct: map[string]bool{
			"192.168.1.1:53": true, "127.0.0.53:53": true, "100.100.100.100:53": true, "203.0.113.9:53": true, "[fd00::1]:53": true,
			"8.8.8.8:53": false, "[2001:4860::8]:53": false,
		}},
		{name: "tun rules", rules: tunRules, sets: tunSets, direct: map[string]bool{"192.168.1.1:53": true, "8.8.8.8:53": false}},
	} {
		direct := dnsDirect(scenario.rules, scenario.sets)
		for server, want := range scenario.direct {
			if got := direct(netip.MustParseAddrPort(server)); got != want {
				test.Errorf("%s: direct(%s) = %v, want %v", scenario.name, server, got, want)
			}
		}
	}
}

// ttTailscale is the set the plugin tailscale adds to the captures, and ttTailscaleOn the plugins of a config that turns it on.
var ttTailscale = []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("fd7a:115c:a1e0::/48")}

var ttTailscaleOn = map[string]bool{"tailscale": true}

func ttTPROXYRules(test *testing.T, texts ...string) []rule.Rule {
	test.Helper()
	rules := make([]rule.Rule, len(texts))
	for i, text := range texts {
		rule, err := rule.Parse(text)
		if err != nil {
			test.Fatal(err)
		}
		rules[i] = rule
	}
	return rules
}
