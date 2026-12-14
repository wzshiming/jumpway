package tray

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/app/web/services/configs"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/tproxy"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
)

// ttTPROXY stands in for the packet filter: the App's runTPROXY runs the real capture side in this process, as with administrator privileges, with a capture that opens through open and serves until ctx ends, and bypass sockets it records.
type ttTPROXY struct {
	mu       sync.Mutex
	err      error
	denied   bool
	requests []tproxy.Config
	runs     int
	dialed   []string
	listens  int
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
	return tunproxy.TProxyCapturer{
		Open: fake.open,
		Serve: func(ctx context.Context, _ *tproxy.Capture, _ netflow.Handler) error {
			<-ctx.Done()
			return ctx.Err()
		},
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
	}.Run(ctx, args, out)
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
func ttNewTPROXYApp(test *testing.T, conf *config.Config, fake *ttTPROXY) *App {
	test.Helper()
	ttForceTUNSupported(test)
	previousSupported := tproxySupported
	tproxySupported = true
	// Registered before newTestApp's cleanup, so it runs once the app has stopped.
	test.Cleanup(func() { tproxySupported = previousSupported })
	app, _ := ttNewTUNApp(test, conf, &ttTUNOpener{})
	app.runTPROXY = fake.run
	return app
}

func ttSelectedTPROXY(app *App) string {
	app.mu.Lock()
	defer app.mu.Unlock()
	return app.tproxyRule
}

// ttAssertTPROXYMenu fails unless the TPROXY submenu holds exactly an item per name, with only selected checked, or Off when selected is empty.
func ttAssertTPROXYMenu(test *testing.T, app *App, selected string, names ...string) {
	test.Helper()
	app.mu.Lock()
	items := app.menuItems
	app.mu.Unlock()
	if items == nil || items.tproxyOff == nil {
		test.Fatalf("menu has no TPROXY Off item: %+v", items)
	}
	if checked := items.tproxyOff.IsChecked(); checked != (selected == "") {
		test.Fatalf("TPROXY Off checked = %v with %q selected", checked, selected)
	}
	if got := slices.Sorted(maps.Keys(items.tproxy)); !slices.Equal(got, slices.Sorted(slices.Values(names))) {
		test.Fatalf("TPROXY items = %v, want %v", got, names)
	}
	for _, name := range names {
		if checked := items.tproxy[name].IsChecked(); checked != (name == selected) {
			test.Fatalf("TPROXY item %q checked = %v with %q selected", name, checked, selected)
		}
	}
}

func TestReloadLeavesTPROXYOff(test *testing.T) {
	fake := &ttTPROXY{}
	app := ttNewTPROXYApp(test, &config.Config{Rules: []config.Rule{
		ttTUNRule("alpha", 0),
		{Name: "virtual", Listen: config.Listen{Virtual: "tt-entry"}},
	}}, fake)
	status := ttStart(test, app)
	for _, rule := range status.Rules {
		if rule.TProxy != "" {
			test.Fatalf("rule %q runs TPROXY %q at launch, want none", rule.Name, rule.TProxy)
		}
	}
	ttAssertTPROXYMenu(test, app, "", "alpha")
	if runs, dialed, listens := fake.counts(); runs != 0 || dialed != 0 || listens != 0 {
		test.Fatalf("launch ran %d captures, dialed %d and listened %d bypass sockets, want none", runs, dialed, listens)
	}
}

func TestSelectTPROXYServesCaptureThroughTheRule(test *testing.T) {
	fake := &ttTPROXY{}
	app := ttNewTPROXYApp(test, &config.Config{
		NoProxy: config.NoProxy{List: []string{"10.0.0.0/8", "192.0.2.7", "example.invalid"}},
		Rules:   []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)},
	}, fake)
	target := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		io.WriteString(writer, "target")
	}))
	test.Cleanup(target.Close)
	ttStart(test, app)
	app.selectTPROXY("alpha")
	ttAssertTPROXYMenu(test, app, "alpha", "alpha", "beta")
	ttAssertTUNMenu(test, app, "", "alpha", "beta")
	status := ttWaitStatus(test, app, func(status configs.Status) bool {
		return status.Rules[0].Running && status.Rules[0].TProxy == "tt-pf" && status.Rules[1].Running
	})
	if status.Rules[0].Tun != "" || status.Rules[1].TProxy != "" {
		test.Fatalf("status = %+v, want TPROXY tt-pf on alpha only and no TUN", status.Rules)
	}
	want := tproxy.Config{
		Rules: ttTPROXYRules(test, config.DefaultTPROXYRules...),
		Sets:  tproxy.Sets{config.NoProxySet: {netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.0.2.7/32")}},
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
	app.selectTPROXY("")
	status = ttWaitStatus(test, app, func(status configs.Status) bool {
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

func TestTUNAndTPROXYTurnEachOtherOff(test *testing.T) {
	fake := &ttTPROXY{}
	app := ttNewTPROXYApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)}}, fake)
	ttStart(test, app)
	app.selectTPROXY("alpha")
	ttWaitStatus(test, app, func(status configs.Status) bool { return status.Rules[0].TProxy == "tt-pf" })

	app.selectTUN("beta")
	status := ttWaitStatus(test, app, func(status configs.Status) bool {
		return status.Rules[0].Running && status.Rules[1].Running && status.Rules[1].Tun == "utun9"
	})
	if status.Rules[0].TProxy != "" || ttSelectedTPROXY(app) != "" {
		test.Fatalf("status = %+v with TPROXY selection %q, want TPROXY off once the TUN is on", status.Rules, ttSelectedTPROXY(app))
	}
	ttAssertTPROXYMenu(test, app, "", "alpha", "beta")
	ttAssertTUNMenu(test, app, "beta", "alpha", "beta")

	app.selectTPROXY("alpha")
	status = ttWaitStatus(test, app, func(status configs.Status) bool {
		return status.Rules[0].TProxy == "tt-pf" && status.Rules[1].Running
	})
	if status.Rules[1].Tun != "" || ttSelectedTUN(app) != "" {
		test.Fatalf("status = %+v with TUN selection %q, want the TUN off once TPROXY is on", status.Rules, ttSelectedTUN(app))
	}
	ttAssertTUNMenu(test, app, "", "alpha", "beta")

	app.selectTPROXY("")
	status = ttWaitStatus(test, app, func(status configs.Status) bool { return status.Rules[0].Running && status.Rules[0].TProxy == "" })
	ttAssertTPROXYMenu(test, app, "", "alpha", "beta")
}

func TestSelectTPROXYOpenFailureStopsTheRule(test *testing.T) {
	for _, scenario := range []struct {
		name string
		fake *ttTPROXY
		want string
		err  string
	}{
		{name: "denied", fake: &ttTPROXY{denied: true}, want: i18n.TPROXYDenied(), err: tproxyelevated.ErrDenied.Error()},
		{name: "open failed", fake: &ttTPROXY{err: errors.New("tt: no packet filter")}, want: i18n.TPROXYUnavailable(), err: "tt: no packet filter"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			app := ttNewTPROXYApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}}, scenario.fake)
			ttStart(test, app)
			app.selectTPROXY("alpha")
			status := ttWaitStatus(test, app, func(status configs.Status) bool {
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

func TestDirectUDPUsesTheTPROXYListenConfig(test *testing.T) {
	packet := &net.ListenConfig{}
	listen := newUDPListenConfig(config.Rule{Name: "direct"}, exit{base: directBase, packet: packet}, nil, nil)
	got, ok := listen.(udpListenConfig)
	if !ok || got.PacketListener != netflow.PacketListener(packet) {
		test.Fatalf("direct UDP listen config = %#v, want the TPROXY bypass listen config", listen)
	}
}

func TestSelectTPROXYSendsTunnelUDPThroughItsOwnSockets(test *testing.T) {
	served := make(chan tunproxy.TProxyOptions, 1)
	previous := serveTPROXYCapture
	test.Cleanup(func() { serveTPROXYCapture = previous })
	serveTPROXYCapture = func(ctx context.Context, opts tunproxy.TProxyOptions) error {
		served <- opts
		return previous(ctx, opts)
	}
	app := ttNewTPROXYApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}, UDP: config.UDP{Mode: config.UDPModeBlock}}, &ttTPROXY{})
	ttStart(test, app)
	app.selectTPROXY("alpha")
	select {
	case opts := <-served:
		if opts.Flows.TunnelUDP != netflow.PacketListener(&app.tproxyEscape) {
			test.Fatalf("TPROXY served with TunnelUDP %#v, want the sockets the capture leaves alone", opts.Flows.TunnelUDP)
		}
	case <-time.After(ttWait):
		test.Fatal("no TPROXY served")
	}
}

func TestSelectTPROXYOpensTheConfiguredCapture(test *testing.T) {
	fake := &ttTPROXY{}
	conf := &config.Config{
		NoProxy: config.NoProxy{List: []string{"10.0.0.0/8"}},
		Rules:   []config.Rule{ttTUNRule("alpha", 0)},
		TPROXY: config.TPROXY{
			Backend: config.TPROXYBackendNFTables,
			Rules:   []string{"tcp->192.168.1.1,@office", "pass->@reserved,@local,@no_proxy", "pass:udp->3478", "tcp", "udp"},
			Sets:    map[string][]string{"office": {"172.16.0.1", "fd00::/8"}},
		},
	}
	app := ttNewTPROXYApp(test, conf, fake)
	ttStart(test, app)
	app.selectTPROXY("alpha")
	ttWaitStatus(test, app, func(status configs.Status) bool { return status.Rules[0].Running && status.Rules[0].TProxy == "tt-pf" })
	want := tproxy.Config{
		Backend: config.TPROXYBackendNFTables,
		Rules:   ttTPROXYRules(test, conf.TPROXY.Rules...),
		Sets: tproxy.Sets{
			"office":          {netip.MustParsePrefix("172.16.0.1/32"), netip.MustParsePrefix("fd00::/8")},
			config.NoProxySet: {netip.MustParsePrefix("10.0.0.0/8")},
		},
	}
	if got := fake.request(0); !reflect.DeepEqual(got, want) {
		test.Fatalf("opened TPROXY with %+v, want %+v", got, want)
	}

	// A change of the settings reopens the capture with them; without no_proxy networks, rules leave the set out.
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
	ttWaitStatus(test, app, func(status configs.Status) bool { return status.Rules[0].Running && status.Rules[0].TProxy == "tt-pf" })
	want = tproxy.Config{
		Backend: config.TPROXYBackendNFTables,
		Rules:   ttTPROXYRules(test, "udp->53", "tcp->53", "pass->@reserved,@local", "pass:udp->67..68,137..138,1900,5353,41641", "tcp", "udp"),
		Sets:    tproxy.Sets{"office": want.Sets["office"]},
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

func TestDNSDirectFollowsTheTCPRules(test *testing.T) {
	direct := dnsDirect(tproxyConfig([]string{"203.0.113.0/24"}, config.TPROXY{}))
	for server, want := range map[string]bool{
		"192.168.1.1:53":     true,
		"127.0.0.53:53":      true,
		"100.100.100.100:53": true,
		"203.0.113.9:53":     true,
		"[fd00::1]:53":       true,
		"8.8.8.8:53":         false,
		"[2001:4860::8]:53":  false,
	} {
		if got := direct(netip.MustParseAddrPort(server)); got != want {
			test.Errorf("direct(%s) = %v, want %v", server, got, want)
		}
	}
}

func ttTPROXYRules(test *testing.T, texts ...string) []tproxy.Rule {
	test.Helper()
	rules := make([]tproxy.Rule, len(texts))
	for i, text := range texts {
		rule, err := tproxy.ParseRule(text)
		if err != nil {
			test.Fatal(err)
		}
		rules[i] = rule
	}
	return rules
}
