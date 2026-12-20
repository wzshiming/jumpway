package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/plugin"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/socks5"
	"github.com/wzshiming/tun"
	tunelevated "github.com/wzshiming/tun/elevated"
)

func TestEnabledRulesFingerprints(test *testing.T) {
	rules := []config.Rule{
		ttTUNRule("alpha", 1080),
		{Name: "database", Listen: config.Listen{Port: 15432}, Forward: config.Forward{Host: "10.0.0.5", Port: 5432}},
		{Name: "beta", Listen: config.Listen{Port: 1081}},
		{Name: "off", Disabled: true, Listen: config.Listen{Port: 1082}},
	}
	type args struct {
		noProxy        []string
		udp            config.UDP
		dns            config.DNS
		ip             config.IP
		selected, mode string
		// settings are those of the capture that it cannot change while it runs.
		settings string
	}
	with := func(base args, change func(*args)) args {
		change(&base)
		return base
	}
	settings := captureSettings(config.CaptureTUN, &config.Config{})
	off := args{noProxy: []string{"10.0.0.0/8"}}
	tunAlpha := with(off, func(a *args) { a.selected, a.mode, a.settings = "alpha", "tun", settings })
	tproxyAlpha := with(off, func(a *args) { a.selected, a.mode = "alpha", "tproxy" })
	otherNoProxy := func(a *args) { a.noProxy = []string{"192.0.2.0/24"} }
	dns := func(a *args) {
		a.dns = config.DNS{Groups: []config.DNSGroup{{Name: "d", Default: true, Servers: []string{"tcp://192.0.2.53:53"}}}}
	}
	// The default DNS, without hosts and with them.
	named := func(a *args) { a.dns = config.DNS{Groups: []config.DNSGroup{{Name: "d", Default: true}}} }
	hosts := func(a *args) {
		a.dns = config.DNS{Groups: []config.DNSGroup{{
			Name: "d", Default: true, Hosts: map[string]config.HostAddresses{"nas.lan": {"10.0.0.2"}}, SystemHosts: true,
		}}}
	}
	ip := func(a *args) { a.ip = config.IP{DisableIPv6: true} }
	udp := func(a *args) { a.udp = config.UDP{Mode: config.UDPModeDirect} }
	toBeta := func(a *args) { a.selected = "beta" }
	all := []string{"alpha", "database", "beta"}
	for _, scenario := range []struct {
		name          string
		before, after args
		// restarted are the rules whose fingerprints change.
		restarted []string
	}{
		{name: "off: no_proxy", before: off, after: with(off, otherNoProxy), restarted: []string{"alpha", "beta"}},
		{name: "off: capture settings", before: off, after: with(off, func(a *args) { a.settings = settings })},
		{name: "off: dns", before: off, after: with(off, dns)},
		{name: "off: ip", before: off, after: with(off, ip)},
		{name: "off: udp", before: off, after: with(off, udp), restarted: []string{"alpha", "beta"}},
		{name: "select the TUN", before: off, after: tunAlpha, restarted: all},
		// The bypass of every rule follows the routes of the TUN, which take no_proxy in place: only the proxy rules,
		// which shunt by it, restart.
		{name: "tun: no_proxy", before: tunAlpha, after: with(tunAlpha, otherNoProxy), restarted: []string{"alpha", "beta"}},
		{name: "tun: settings", before: tunAlpha, after: with(tunAlpha, func(a *args) {
			a.settings = captureSettings(config.CaptureTUN, &config.Config{TUN: config.TUN{MTU: 1400}})
		}), restarted: []string{"alpha"}},
		{name: "tun: stack", before: tunAlpha, after: with(tunAlpha, func(a *args) {
			a.settings = captureSettings(config.CaptureTUN, &config.Config{TUN: config.TUN{Stack: config.TUNStackMixed}})
		}), restarted: []string{"alpha"}},
		// The empty stack is gvisor: naming it changes nothing.
		{name: "tun: default stack named", before: tunAlpha, after: with(tunAlpha, func(a *args) {
			a.settings = captureSettings(config.CaptureTUN, &config.Config{TUN: config.TUN{Stack: config.TUNStackGVisor}})
		})},
		{name: "tun: move", before: tunAlpha, after: with(tunAlpha, toBeta), restarted: []string{"alpha", "beta"}},
		{name: "tun: dns", before: tunAlpha, after: with(tunAlpha, dns), restarted: []string{"alpha"}},
		// The hosts change in the capture that runs.
		{name: "tun: hosts", before: with(tunAlpha, named), after: with(tunAlpha, hosts)},
		{name: "tun: ip", before: tunAlpha, after: with(tunAlpha, ip), restarted: []string{"alpha"}},
		// The TPROXY entry swaps every rule's base as the TUN does, so moving between them restarts every rule.
		{name: "select TPROXY", before: off, after: tproxyAlpha, restarted: all},
		{name: "tun to tproxy", before: tunAlpha, after: tproxyAlpha, restarted: all},
		{name: "tproxy: move", before: tproxyAlpha, after: with(tproxyAlpha, toBeta), restarted: []string{"alpha", "beta"}},
		{name: "tproxy: dns", before: tproxyAlpha, after: with(tproxyAlpha, dns), restarted: []string{"alpha"}},
		{name: "tproxy: hosts", before: with(tproxyAlpha, named), after: with(tproxyAlpha, hosts)},
		{name: "tproxy: ip", before: tproxyAlpha, after: with(tproxyAlpha, ip), restarted: []string{"alpha"}},
	} {
		prints := func(a args) map[string]string {
			enabled, fingerprints := enabledRules(rules, a.noProxy, a.udp, a.dns, a.ip, a.selected, a.mode, a.settings)
			var names []string
			for _, rule := range enabled {
				names = append(names, rule.Name)
			}
			if !slices.Equal(names, all) || len(fingerprints) != len(all) {
				test.Fatalf("%s: enabledRules kept %v with %d fingerprints, want %v", scenario.name, names, len(fingerprints), all)
			}
			return fingerprints
		}
		before, after := prints(scenario.before), prints(scenario.after)
		for _, name := range all {
			if restarted := before[name] != after[name]; restarted != slices.Contains(scenario.restarted, name) {
				test.Errorf("%s: %q's fingerprint changed = %v, want the rules %v changed", scenario.name, name, restarted, scenario.restarted)
			}
		}
	}
}

func TestSelectTUNOpensDevice(test *testing.T) {
	bypassed := runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows"
	target := ttHTTPTarget(test)
	configured := []netip.Prefix{netip.MustParsePrefix("100.64.9.1/30")}
	for _, scenario := range []struct {
		name    string
		noProxy []string
		tun     config.TUN
		plugins map[string]bool
		want    tun.Config
	}{
		// tun's unroutable blocks stay off the TUN beside the no_proxy IPs without its hostname and its malformed CIDR, and NAT64 on it.
		{
			name:    "defaults",
			noProxy: []string{"10.0.0.0/8", "192.0.2.7", "2001:db8::/32", "3fff::9", "example.invalid", "10.1.2.3/33"},
			want: tun.Config{
				Name: ttTUNName(), Addresses: ttTUNAddresses, MTU: ttTUNMTU,
				Routes: ttTUNRoutes(ttTUNAddresses, "10.0.0.0/8", "192.0.2.7/32", "2001:db8::/32", "3fff::9/128"),
			},
		},
		// The configured rules replace the defaults, the rule of the plugin tailscale among them as they name its set:
		// the TUN routes the IPv4 of its address but the overlay networks and the networks the next rule lets through,
		// office's and no_proxy's.
		{
			name:    "configured with tailscale",
			noProxy: []string{"10.0.0.0/8"},
			tun:     ttConfiguredTUNWithTailscale,
			plugins: ttTailscaleOn,
			want: tun.Config{
				Name: "tt-tun", Addresses: configured, MTU: 1400,
				Routes: tun.DefaultRoutes(configured).Difference(ttWide(
					netip.MustParsePrefix("100.64.0.0/10"),
					netip.MustParsePrefix("203.0.113.0/24"),
					netip.MustParsePrefix("192.0.2.9/32"),
					netip.MustParsePrefix("10.0.0.0/8"),
				)).Prefixes(),
				Linux: tun.LinuxConfig{StrictRoutes: true},
			},
		},
		// Without plugins, as by default, the overlay networks, which the rules no longer leave out, are routed.
		{
			name:    "configured",
			noProxy: []string{"10.0.0.0/8"},
			tun:     ttConfiguredTUN,
			want: tun.Config{
				Name: "tt-tun", Addresses: configured, MTU: 1400,
				Routes: tun.DefaultRoutes(configured).Difference(ttWide(
					netip.MustParsePrefix("203.0.113.0/24"),
					netip.MustParsePrefix("192.0.2.9/32"),
					netip.MustParsePrefix("10.0.0.0/8"),
				)).Prefixes(),
				Linux: tun.LinuxConfig{StrictRoutes: true},
			},
		},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			opener := &ttTUNOpener{}
			app, recorder := ttNewTUNApp(test, &config.Config{
				NoProxy:       config.NoProxy{List: scenario.noProxy},
				Rules:         []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)},
				TUN:           scenario.tun,
				Compatibility: scenario.plugins,
			}, opener)
			for _, rule := range ttStart(test, app).Rules {
				if rule.Tun != "" {
					test.Fatalf("rule %q runs on TUN %q at launch, want none", rule.Name, rule.Tun)
				}
			}
			ttAssertTUNChoices(test, app, "", "alpha", "beta")
			if captures, _ := recorder.recorded(); ttSelectedTUN(app) != "" || opener.calls.Load() != 0 || len(captures) != 0 {
				test.Fatalf("launch selected TUN %q, opened %d TUNs and built %d bypass dialers, want none", ttSelectedTUN(app), opener.calls.Load(), len(captures))
			}
			app.selectTUN("alpha")
			ttAssertTUNChoices(test, app, "alpha", "alpha", "beta")
			if selected := ttSelectedTUN(app); selected != "alpha" {
				test.Fatalf("TUN selection = %q, want alpha", selected)
			}
			status := ttWaitStatus(test, app, func(status api.Status) bool {
				return status.Rules[0].Running && status.Rules[0].Tun == "utun9" && status.Rules[1].Running
			})
			if _, _, err := net.SplitHostPort(status.Rules[0].Address); err != nil || status.Rules[0].Error != "" || status.Rules[1].Tun != "" {
				test.Fatalf("status = %+v, want alpha's http listener beside TUN utun9, and no TUN on beta", status.Rules)
			}
			if calls := opener.calls.Load(); calls != 1 {
				test.Fatalf("open calls = %d, want 1", calls)
			}
			if got := opener.request(0); !reflect.DeepEqual(got, scenario.want) {
				test.Fatalf("opened TUN with %+v, want %+v", got, scenario.want)
			}
			for index, want := range []string{"utun9", ""} {
				data, err := json.Marshal(status.Rules[index])
				if err != nil {
					test.Fatal(err)
				}
				var object map[string]any
				if err := json.Unmarshal(data, &object); err != nil {
					test.Fatal(err)
				}
				if value, ok := object["tun"]; ok != (want != "") || ok && value != want {
					test.Fatalf("rule %q JSON = %s, want tun %q", status.Rules[index].Name, data, want)
				}
			}
			// The rules' own connections leave outside the TUN's routes.
			if code, err := requestThrough(test, &url.URL{Scheme: "http", Host: status.Rules[0].Address}, target.URL); err != nil || code != http.StatusOK {
				test.Fatalf("request through the rule = %d, %v; want 200", code, err)
			}
			captures, dialed := recorder.recorded()
			if !bypassed {
				if len(captures) != 0 {
					test.Fatalf("newBypassDialer captures = %v, want no call on %s", captures, runtime.GOOS)
				}
				return
			}
			if len(captures) == 0 || slices.ContainsFunc(captures, func(capture []netip.Prefix) bool { return !slices.Equal(capture, scenario.want.Routes) }) {
				test.Fatalf("newBypassDialer captures = %v, want calls with %v only", captures, scenario.want.Routes)
			}
			if !slices.Contains(dialed, target.Listener.Addr().String()) {
				test.Fatalf("bypass dialer connected to %q, want the proxied target %s", dialed, target.Listener.Addr())
			}
		})
	}
}

func TestSelectTUNMovesOrTurnsOff(test *testing.T) {
	for _, next := range []string{"", "beta"} {
		test.Run(cmp.Or(next, "off"), func(test *testing.T) {
			opener := &ttTUNOpener{}
			app, _ := ttNewTUNApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)}}, opener)
			ttStart(test, app)
			app.selectTUN("alpha")
			ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Running && status.Rules[0].Tun == "utun9" })
			app.selectTUN(next)
			ttAssertTUNChoices(test, app, next, "alpha", "beta")
			if selected := ttSelectedTUN(app); selected != next {
				test.Fatalf("TUN selection = %q, want %q", selected, next)
			}
			ttWaitUntil(test, "alpha's device to close", opener.device(0).isClosed)
			ttWaitStatus(test, app, func(status api.Status) bool {
				return status.Rules[0].Running && status.Rules[0].Tun == "" && status.Rules[0].Error == "" &&
					status.Rules[1].Running && (status.Rules[1].Tun == "utun9") == (next != "")
			})
			if calls := opener.calls.Load(); next == "" && calls != 1 || next != "" && (calls != 2 || opener.device(1).isClosed()) {
				test.Fatalf("open calls = %d, want one per selection with the last device open", calls)
			}
		})
	}
}

func TestSelectTUNOpenFailureStopsRule(test *testing.T) {
	for _, scenario := range []struct {
		name           string
		err            error
		want, unwanted string
		// recover selects Off, alpha again or reloads; selected is then the selection and calls the opens.
		recover  func(*Engine)
		selected string
		calls    int32
	}{
		{name: "denied, then off", err: fmt.Errorf("tt helper: %w", tunelevated.ErrDenied), want: i18n.TUNDenied(), unwanted: i18n.TUNUnavailable(), recover: func(app *Engine) { app.selectTUN("") }, calls: 1},
		{name: "unsupported, then reselected", err: errors.ErrUnsupported, want: i18n.TUNUnavailable(), unwanted: i18n.TUNDenied(), recover: func(app *Engine) { app.selectTUN("alpha") }, selected: "alpha", calls: 2},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			port, address := ttFreePort(test)
			opener := &ttTUNOpener{err: scenario.err}
			app, _ := ttNewTUNApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", port)}}, opener)
			ttStart(test, app)
			app.selectTUN("alpha")
			rule := ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Error != "" }).Rules[0]
			if rule.Running || rule.Attempt != 0 || rule.Tun != "" || !strings.HasPrefix(rule.Error, scenario.want+": ") ||
				strings.Contains(rule.Error, scenario.unwanted) || !strings.Contains(rule.Error, scenario.err.Error()) {
				test.Fatalf("status = %+v, want stopped at attempt 0 with %q and the cause %q", rule, scenario.want+": ", scenario.err)
			}
			ttWaitUntil(test, "alpha's listener to close", func() bool { return ttRefused(address) })
			// A retry on the 100 ms listen backoff would land inside this window.
			time.Sleep(300 * time.Millisecond)
			if calls := opener.calls.Load(); calls != 1 {
				test.Fatalf("open calls = %d, want 1 with no retry", calls)
			}
			ttAssertRefused(test, address)
			if rule := app.Status().Rules[0]; rule.Running || rule.Attempt != 0 {
				test.Fatalf("status after the retry window = %+v, want still stopped at attempt 0", rule)
			}
			if rule := app.Snapshot().Rules[0]; rule.Running || rule.Attempt != 0 {
				test.Fatalf("snapshot = %+v, want the rule shown stopped", rule)
			}
			if selected := ttSelectedTUN(app); selected != "alpha" {
				test.Fatalf("TUN selection after the failure = %q, want alpha kept", selected)
			}
			ttAssertTUNChoices(test, app, "alpha", "alpha")

			scenario.recover(app)
			if scenario.selected == "" {
				ttWaitStatus(test, app, func(status api.Status) bool {
					return status.Rules[0].Running && status.Rules[0].Tun == "" && status.Rules[0].Error == ""
				})
			} else {
				ttWaitUntil(test, "the TUN to be opened again", func() bool { return opener.calls.Load() >= scenario.calls })
				rule := ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Error != "" }).Rules[0]
				if rule.Running || rule.Attempt != 0 || !strings.HasPrefix(rule.Error, scenario.want+": ") {
					test.Fatalf("status after the retry = %+v, want stopped at attempt 0 with the TUN error", rule)
				}
			}
			time.Sleep(300 * time.Millisecond)
			if calls := opener.calls.Load(); calls != scenario.calls {
				test.Fatalf("open calls = %d, want %d", calls, scenario.calls)
			}
			if selected := ttSelectedTUN(app); selected != scenario.selected {
				test.Fatalf("TUN selection = %q, want %q", selected, scenario.selected)
			}
			ttAssertTUNChoices(test, app, scenario.selected, "alpha")
		})
	}
}

func TestSelectTUNWithInvalidConfigKeepsTheSelection(test *testing.T) {
	for _, scenario := range []struct{ name, selected, next string }{
		{name: "off", next: "alpha"},
		{name: "previous", selected: "alpha", next: "beta"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			conf := &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)}}
			opener := &ttTUNOpener{}
			app, _ := ttNewTUNApp(test, conf, opener)
			ttStart(test, app)
			var calls int32
			tun := ""
			if scenario.selected != "" {
				app.selectTUN(scenario.selected)
				ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Tun == "utun9" })
				calls, tun = 1, "utun9"
				// The config holds the selection, so the config saved whole after the fix keeps it.
				conf.Capture = config.Capture{Mode: config.CaptureTUN, Rule: scenario.selected}
			}
			kept := func(when string) {
				test.Helper()
				if selected, opened := ttSelectedTUN(app), opener.calls.Load(); selected != scenario.selected || opened != calls || calls == 1 && opener.device(0).isClosed() {
					test.Fatalf("%s: selection = %q, open calls = %d; want %q kept with %d opened", when, selected, opened, scenario.selected, calls)
				}
			}
			if err := app.store.SaveRaw([]byte("rules: [")); err != nil {
				test.Fatal(err)
			}
			app.selectTUN(scenario.next)
			kept("selecting with an invalid config")
			app.updateStatus()
			ttAssertTUNChoices(test, app, scenario.selected, "alpha", "beta")

			if err := app.store.Save(conf); err != nil {
				test.Fatal(err)
			}
			if err := app.Reload(); err != nil {
				test.Fatal(err)
			}
			time.Sleep(300 * time.Millisecond)
			kept("reload after the fix")
			if got := app.Status().Rules[0].Tun; got != tun {
				test.Fatalf("alpha's TUN after the fix = %q, want %q", got, tun)
			}
		})
	}
}

func TestSelectTUNHandsRuleUDPListenConfig(test *testing.T) {
	for _, scenario := range []struct {
		name    string
		way     bool
		udp     config.UDP
		noProxy []string
		// associations are the destinations each way association carried, sorted.
		associations []int
		// direct counts the sockets opened on the physical interface: sessions sent directly and way relay sockets.
		direct  int
		blocked bool
	}{
		{name: "direct rule", direct: 1},
		{name: "socks5 way", way: true, associations: []int{2}, direct: 1},
		{name: "socks5 way, symmetric", way: true, udp: config.UDP{NAT: config.NATSymmetric}, associations: []int{1, 1}, direct: 2},
		{name: "socks5 way, no_proxy IP:port", way: true, noProxy: []string{"192.0.2.1:53"}, associations: []int{1, 1}, direct: 2},
		{name: "socks5 way, no_proxy IP:port, full cone", way: true, udp: config.UDP{NAT: config.NATFullCone}, noProxy: []string{"192.0.2.1:53"}, associations: []int{2}, direct: 1},
		{name: "socks5 way, no_proxy wildcard", way: true, noProxy: []string{"*"}},
		{name: "socks5 way, direct", way: true, udp: config.UDP{Mode: config.UDPModeDirect}, direct: 1},
		{name: "socks5 way, block", way: true, udp: config.UDP{Mode: config.UDPModeBlock}, blocked: true},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			envShuntSetenv(test, "", "")
			direct := ttCountDirectUDP(test)
			way := ttStartWaySOCKS5(test, "", "")
			rule := ttTUNRule("alpha", 0)
			if scenario.way {
				rule.Forward.Way = []bridgeconfig.Node{{LB: []string{"socks5://" + way.address}}}
			}
			_, opts := ttSelectTUNOptions(test, &config.Config{NoProxy: config.NoProxy{List: scenario.noProxy}, Rules: []config.Rule{rule}, UDP: scenario.udp})
			client := &net.UDPAddr{IP: net.IPv4(198, 18, 0, 2), Port: 50000}
			conn, err := opts.ListenConfig.ListenPacket(netflow.WithClientAddr(context.Background(), client), "udp4", ":0")
			if scenario.blocked {
				if err == nil {
					conn.Close()
					test.Fatal("the TUN's UDP session opened, want the rule's block")
				}
				return
			}
			if err != nil {
				test.Fatal(err)
			}
			test.Cleanup(func() { conn.Close() })
			ttAssertFullCone(test, conn)
			var carried []int
			for _, association := range way.recorded() {
				carried = append(carried, len(association.sent()))
			}
			slices.Sort(carried)
			if !slices.Equal(carried, scenario.associations) || direct() != scenario.direct {
				test.Fatalf("way associations carried %v destinations and %d sockets opened directly, want %v and %d", carried, direct(), scenario.associations, scenario.direct)
			}
		})
	}
}

func TestSelectTUNHandsGlobalUDPDNSAndIPOptions(test *testing.T) {
	for _, scenario := range []struct {
		name      string
		globalUDP config.UDP
		globalDNS config.DNS
		globalIP  config.IP
		// tunDNS names the DNS the TUN answers by.
		tunDNS         string
		udpIdle        time.Duration
		dns            tunproxy.DNS
		noIPv4, noIPv6 bool
		// hosts are the addresses the hosts the TUN answers by give nas.lan, none when they map it not.
		hosts []string
	}{
		{name: "absent"},
		{name: "hosts", globalDNS: defaultOf(config.DNSGroup{Hosts: map[string]config.HostAddresses{"nas.lan": {"10.0.0.2"}}}), hosts: []string{"10.0.0.2"}},
		{name: "tcp", globalUDP: config.UDP{Idle: 120}, globalDNS: defaultOf(config.DNSGroup{Servers: []string{"tcp://1.1.1.1:53"}, Idle: 30}), udpIdle: 120 * time.Second, dns: tunproxy.DNS{Servers: []dns.Upstream{{Network: "tcp", Address: "1.1.1.1:53"}}, Idle: 30 * time.Second}},
		{
			name:      "servers",
			globalDNS: defaultOf(config.DNSGroup{Servers: []string{"1.1.1.1:53", "tcp://[2606:4700::1111]", "tls://dns.google", "tls://1.1.1.1:8853?sni=cloudflare-dns.com"}}),
			dns: tunproxy.DNS{Servers: []dns.Upstream{
				{Network: "udp", Address: "1.1.1.1:53"},
				{Network: "tcp", Address: "[2606:4700::1111]:53"},
				{Network: "tcp", Address: "dns.google:853", TLS: true, ServerName: "dns.google"},
				{Network: "tcp", Address: "1.1.1.1:8853", TLS: true, ServerName: "cloudflare-dns.com"},
			}},
		},
		{
			// The captured queries are answered by the DNS tun.dns names, its servers and idle in place of the default's.
			name: "capture",
			globalDNS: config.DNS{Groups: []config.DNSGroup{
				{Name: "d", Default: true, Servers: []string{"1.1.1.1:53"}, Idle: 30},
				{Name: "lan", Servers: []string{"tcp://192.0.2.53"}, Idle: 7},
			}},
			tunDNS: "lan",
			dns:    tunproxy.DNS{Servers: []dns.Upstream{{Network: "tcp", Address: "192.0.2.53:53"}}, Idle: 7 * time.Second},
		},
		{
			// The TUN answers by the hosts of its DNS, not those of the default one.
			name: "hosts of the DNS of the TUN",
			globalDNS: config.DNS{Groups: []config.DNSGroup{
				{Name: "d", Default: true, Hosts: map[string]config.HostAddresses{"nas.lan": {"10.0.0.2"}}},
				{Name: "lan", Servers: []string{"tcp://192.0.2.53"}, Hosts: map[string]config.HostAddresses{"nas.lan": {"10.0.0.9"}}},
			}},
			tunDNS: "lan",
			dns:    tunproxy.DNS{Servers: []dns.Upstream{{Network: "tcp", Address: "192.0.2.53:53"}}},
			hosts:  []string{"10.0.0.9"},
		},
		{
			// The TUN that names no DNS answers by the default one.
			name: "capture default",
			globalDNS: config.DNS{Groups: []config.DNSGroup{
				{Name: "lan", Servers: []string{"tcp://192.0.2.53"}},
				{Name: "d", Default: true, Servers: []string{"1.1.1.1:53"}},
			}},
			dns: tunproxy.DNS{Servers: []dns.Upstream{{Network: "udp", Address: "1.1.1.1:53"}}},
		},
		{name: "no IPv6", globalIP: config.IP{DisableIPv6: true}, noIPv6: true},
		{name: "no IPv4", globalDNS: defaultOf(config.DNSGroup{Servers: []string{"tcp://[2606:4700::1111]:53"}}), globalIP: config.IP{DisableIPv4: true}, dns: tunproxy.DNS{Servers: []dns.Upstream{{Network: "tcp", Address: "[2606:4700::1111]:53"}}}, noIPv4: true},
		{name: "udp direct", globalUDP: config.UDP{Mode: config.UDPModeDirect}},
		{name: "udp block", globalUDP: config.UDP{Mode: config.UDPModeBlock}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			direct := ttCountDirectUDP(test)
			// The plugin tailscale has the UDP of VPN tunnels leave out of the TUN.
			_, opts := ttSelectTUNOptions(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}, UDP: scenario.globalUDP, DNS: scenario.globalDNS, TUN: config.TUN{DNS: scenario.tunDNS}, IP: scenario.globalIP, Compatibility: ttTailscaleOn})
			// The servers the rules let through are asked directly, off the TUN.
			if opts.DNS.Direct == nil || opts.DNS.DirectDialer == nil || opts.DNS.DirectListenConfig == nil || opts.Direct == nil {
				test.Fatalf("TUN served with DNS %+v and Direct %v, want the servers and the flows the rules let through relayed directly", opts.DNS, opts.Direct)
			}
			opts.DNS.Direct, opts.DNS.DirectDialer, opts.DNS.DirectListenConfig = nil, nil, nil
			// The hosts are those of the moment, which the reloads change in place.
			if opts.DNS.Hosts == nil {
				test.Fatal("TUN served without the hosts")
			}
			var hosts []string
			if source := opts.DNS.Hosts(); source != nil {
				addrs, _ := source.Lookup("nas.lan")
				for _, addr := range addrs {
					hosts = append(hosts, addr.String())
				}
			}
			if !slices.Equal(hosts, scenario.hosts) {
				test.Fatalf("the hosts of the TUN map nas.lan to %v, want %v", hosts, scenario.hosts)
			}
			opts.DNS.Hosts = nil
			if rules, sets := tunRules(nil, config.TUN{}.WithDefaults("", plugin.Enabled(ttTailscaleOn))); !reflect.DeepEqual(opts.Rules, rules) || !reflect.DeepEqual(opts.Sets, sets) {
				test.Fatalf("TUN served with rules %v and sets %v, want the default rules %v", opts.Rules, opts.Sets, rules)
			}
			if opts.UDPIdle != scenario.udpIdle || !reflect.DeepEqual(opts.DNS, scenario.dns) || opts.NoIPv4 != scenario.noIPv4 || opts.NoIPv6 != scenario.noIPv6 {
				test.Fatalf("TUN served with UDP idle %v, DNS %+v and no IPv4 %v, IPv6 %v, want %v, %+v, %v and %v", opts.UDPIdle, opts.DNS, opts.NoIPv4, opts.NoIPv6, scenario.udpIdle, scenario.dns, scenario.noIPv4, scenario.noIPv6)
			}
			// Whatever the rule's UDP mode, the UDP of VPN tunnels leaves out of the TUN.
			if opts.TunnelUDP == nil || opts.Tunnel == nil || !opts.Tunnel(append([]byte("TS\xf0\x9f\x92\xac"), make([]byte, 40)...), nil) {
				test.Fatal("the TUN served without TunnelUDP, or without the Tunnel of the plugin tailscale")
			}
			conn, err := opts.TunnelUDP.ListenPacket(context.Background(), "udp4", ":0")
			if err != nil {
				test.Fatal(err)
			}
			conn.Close()
			if got := direct(); got != 1 {
				test.Fatalf("TunnelUDP opened %d sockets out of the TUN, want 1", got)
			}
		})
	}
}

func TestSelectTUNWithoutPluginsByDefault(test *testing.T) {
	// Rules of its own that do not pass the reserved blocks, which hold the overlay networks.
	own := config.TUN{Rules: []string{"tcp", "udp"}}
	conf := &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}, TUN: own}
	app, opts := ttSelectTUNOptions(test, conf)
	// Neither the rule nor the set of the plugin, and the UDP of VPN tunnels stays in the capture.
	if rules, sets := tunRules(nil, own); !reflect.DeepEqual(opts.Rules, rules) || !reflect.DeepEqual(opts.Sets, sets) || len(rules) != 2 {
		test.Fatalf("TUN served with rules %v and sets %v, want its own rules %v alone", opts.Rules, opts.Sets, rules)
	}
	if opts.TunnelUDP != nil || opts.Tunnel != nil {
		test.Fatal("the TUN served with TunnelUDP or Tunnel, which no plugin asks for")
	}
	if routes := netset.PrefixesOf(opts.Config.Routes...); !routes.Contains(netip.MustParseAddr("100.100.100.100")) {
		test.Fatalf("the TUN leaves the overlay networks out of its routes %v", opts.Config.Routes)
	}
	explained, err := app.ExplainTUN(own)
	if err != nil {
		test.Fatal(err)
	}
	if routes := ttParsePrefixes(test, explained.Routes...); !routes.Contains(netip.MustParseAddr("100.100.100.100")) {
		test.Fatalf("ExplainTUN routes %v leave the overlay networks out without the plugin", explained.Routes)
	}
	// Turning the plugin on changes whether the UDP of VPN tunnels leaves the capture, which the TUN sets when it opens.
	on := &config.Config{Compatibility: ttTailscaleOn}
	if captureSettings(config.CaptureTUN, conf) == captureSettings(config.CaptureTUN, on) {
		test.Fatal("the settings the TUN restarts for do not change with the plugin tailscale")
	}
	if captureSettings(config.CaptureTPROXY, conf) == captureSettings(config.CaptureTPROXY, on) {
		test.Fatal("the settings the TPROXY capture restarts for do not change with the plugin tailscale")
	}
}

// TestExplainTUNTakesThePluginsOfTheLastReload explains a draft without rules of its own with the defaults of the
// plugins of the last reload, and one with rules of its own as they are written, the sets of the plugins named.
func TestExplainTUNTakesThePluginsOfTheLastReload(test *testing.T) {
	app, _ := ttSelectTUNOptions(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}, Compatibility: ttTailscaleOn})
	own, err := app.ExplainTUN(config.TUN{Rules: []string{"tcp", "udp"}})
	if err != nil {
		test.Fatal(err)
	}
	if routes := ttParsePrefixes(test, own.Routes...); !routes.Contains(netip.MustParseAddr("100.100.100.100")) {
		test.Fatalf("ExplainTUN routes of rules of its own %v leave the overlay networks out, as no rule of them does", own.Routes)
	}
	explained, err := app.ExplainTUN(config.TUN{})
	if err != nil {
		test.Fatal(err)
	}
	routes := ttParsePrefixes(test, explained.Routes...)
	if routes.Contains(netip.MustParseAddr("100.100.100.100")) || routes.Contains(netip.MustParseAddr("fd7a:115c:a1e0::53")) || !routes.Contains(netip.MustParseAddr("8.8.8.8")) {
		test.Fatalf("ExplainTUN routes %v, want all but the overlay networks the plugin tailscale lets through", explained.Routes)
	}
}

// ttParsePrefixes parses the prefixes of list.
func ttParsePrefixes(test *testing.T, list ...string) netset.Prefixes {
	test.Helper()
	var prefixes []netip.Prefix
	for _, entry := range list {
		prefix, err := netip.ParsePrefix(entry)
		if err != nil {
			test.Fatal(err)
		}
		prefixes = append(prefixes, prefix)
	}
	return netset.PrefixesOf(prefixes...)
}

// ttConfiguredTUN is a TUN of settings and rules of its own, whose IPv4 address lies in the overlay networks.
var ttConfiguredTUN = config.TUN{
	Name:         "tt-tun",
	Addresses:    []string{"100.64.9.1/30"},
	MTU:          1400,
	Rules:        []string{"pass->@office,@no_proxy", "reject:quic", "tcp", "udp"},
	Sets:         map[string][]string{"office": {"203.0.113.0/24", "192.0.2.9"}},
	StrictRoutes: true,
}

// ttConfiguredTUNWithTailscale is ttConfiguredTUN whose rules let the overlay networks of the plugin tailscale through
// first, as its defaults do.
var ttConfiguredTUNWithTailscale = func() config.TUN {
	t := ttConfiguredTUN
	t.Rules = append([]string{"pass->@tailscale"}, t.Rules...)
	return t
}()

func TestSelectTUNRelaysDNSOverTCPThroughTheRuleWhateverItsUDPMode(test *testing.T) {
	for _, udpMode := range []string{config.UDPModeDirect, config.UDPModeBlock} {
		test.Run(udpMode+" udp", func(test *testing.T) {
			envShuntSetenv(test, "", "")
			dials := make(chan ttDial, 1)
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				test.Fatal(err)
			}
			test.Cleanup(func() { listener.Close() })
			way := socks5.NewServer()
			way.ProxyDial = func(ctx context.Context, network, address string) (net.Conn, error) {
				select {
				case dials <- ttDial{network: network, address: address}:
				default:
				}
				return nil, errors.New("tt refused")
			}
			go way.Serve(listener)
			rule := ttTUNRule("alpha", 0)
			rule.Forward = config.Forward{
				Way: []bridgeconfig.Node{{LB: []string{"socks5://" + listener.Addr().String()}}},
			}
			_, opts := ttSelectTUNOptions(test, &config.Config{Rules: []config.Rule{rule}, UDP: config.UDP{Mode: udpMode}})
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				defer close(done)
				tunproxy.Handler(opts).ServeFlow(ctx, ttTyped(ttNewDNSFlow("8.8.8.8:53")))
			}()
			defer func() {
				cancel()
				<-done
			}()
			select {
			case got := <-dials:
				if want := (ttDial{network: "tcp", address: "8.8.8.8:53"}); got != want {
					test.Fatalf("the rule's way dialed %+v, want %+v", got, want)
				}
			case <-time.After(ttWait):
				test.Fatalf("the TUN's DNS query never reached the rule's way within %v, want it over TCP", ttWait)
			}
		})
	}
}

func TestSelectTUNServesTheConfiguredStack(test *testing.T) {
	for _, scenario := range []struct {
		stack string
		want  tun.Stack
	}{
		{stack: "", want: tun.StackGVisor},
		{stack: config.TUNStackGVisor, want: tun.StackGVisor},
		{stack: config.TUNStackMixed, want: tun.StackMixed},
	} {
		test.Run(cmp.Or(scenario.stack, "default"), func(test *testing.T) {
			_, opts := ttSelectTUNOptions(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}, TUN: config.TUN{Stack: scenario.stack}})
			if opts.Stack != scenario.want {
				test.Fatalf("served the TUN with stack %q, want %q", opts.Stack, scenario.want)
			}
		})
	}
}

func TestSelectTUNCountsATCPFlowOnTheRule(test *testing.T) {
	target := startEchoServer(test)
	app, opts := ttSelectTUNOptions(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}})
	client, accepted := net.Pipe()
	defer client.Close()
	if err := client.SetDeadline(time.Now().Add(ttWait)); err != nil {
		test.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		tunproxy.Handler(opts).ServeFlow(ctx, ttTyped(&ttTCPFlow{target: netip.MustParseAddrPort(target.Addr().String()), conn: accepted}))
	}()
	if _, err := io.WriteString(client, "ping"); err != nil {
		test.Fatalf("write to the TUN's TCP flow: %v", err)
	}
	if _, err := io.ReadFull(client, make([]byte, len("ping"))); err != nil {
		test.Fatalf("read the echo of the TUN's TCP flow: %v", err)
	}
	if stats := app.metrics.Snapshot().Rules[0].Stats; stats.Total != 1 || stats.Active != 1 {
		test.Fatalf("alpha's own stats with the TUN's TCP flow open = %+v, want total 1 and active 1", stats)
	}
	client.Close()
	select {
	case <-done:
	case <-time.After(ttWait):
		test.Fatalf("the TUN's TCP flow still served %v after its client closed", ttWait)
	}
	if stats := app.metrics.Snapshot().Rules[0].Stats; stats.Total != 1 || stats.Active != 0 || stats.Up == 0 || stats.Down == 0 {
		test.Fatalf("alpha's own stats after the TUN's TCP flow closed = %+v, want total 1, active 0 and bytes both ways", stats)
	}
}

func TestSelectTUNCountsAUDPSessionOnceOnTheRule(test *testing.T) {
	ttSeamTUNUDP(test, ttListenPacket(func(context.Context, string, string) (net.PacketConn, error) { return ttNewEchoConn(), nil }))
	app, opts := ttSelectTUNOptions(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}})
	flow := ttNewUDPFlow("192.0.2.1:443", "192.0.2.2:443")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		tunproxy.Handler(opts).ServeFlow(ctx, ttTyped(flow))
	}()
	for range len(flow.targets) {
		select {
		case <-flow.replies:
		case <-time.After(ttWait):
			test.Fatalf("the TUN's UDP session got no reply from one of its targets %v within %v", flow.targets, ttWait)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(ttWait):
		test.Fatalf("the TUN's UDP session still served %v after ctx ended", ttWait)
	}
	if stats := app.metrics.Snapshot().Rules[0].Stats; stats.Total != 1 || stats.Active != 0 {
		test.Fatalf("alpha's own stats after a UDP session to %v = %+v, want it counted once: total 1, active 0", flow.targets, stats)
	}
}

func TestReloadRestartsTheSelectedTUNOnlyOnAChange(test *testing.T) {
	conf := &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}}
	opener := &ttTUNOpener{}
	app, _ := ttNewTUNApp(test, conf, opener)
	running := func(status api.Status) bool { return status.Rules[0].Running && status.Rules[0].Tun == "utun9" }
	ttStart(test, app)
	app.selectTUN("alpha")
	ttWaitStatus(test, app, running)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if calls, closed := opener.calls.Load(), opener.device(0).isClosed(); calls != 1 || closed {
		test.Fatalf("unchanged reload: open calls = %d, first device closed = %v; want the device kept", calls, closed)
	}
	ttAssertTUNChoices(test, app, "alpha", "alpha")
	// The config holds the selection, so each config saved whole keeps it.
	conf.Capture = config.Capture{Mode: config.CaptureTUN, Rule: "alpha"}
	// The fake device is none of tun.Open, so its Reconfigure fails: the changes of the rules and the sets, which a TUN
	// takes in place, reopen it as well, see TestReloadUpdatesTheTUNInPlace.
	changes := []struct {
		name  string
		apply func()
	}{
		{name: "no_proxy", apply: func() { conf.NoProxy.List = []string{"10.0.0.0/8"} }},
		{name: "udp.mode", apply: func() { conf.UDP.Mode = config.UDPModeDirect }},
		{name: "udp.nat", apply: func() { conf.UDP.NAT = config.NATSymmetric }},
		{name: "udp.idle", apply: func() { conf.UDP.Idle = 5 }},
		{name: "dns default", apply: func() { conf.DNS = defaultOf(config.DNSGroup{Servers: []string{"tcp://192.0.2.53:53"}}) }},
		{name: "dns servers", apply: func() { conf.DNS.Groups[0].Servers = []string{"192.0.2.53:53", "tls://192.0.2.54"} }},
		{name: "dns direct", apply: func() { conf.DNS.Groups[0].Direct = true }},
		{name: "dns idle", apply: func() { conf.DNS.Groups[0].Idle = 5 }},
		{name: "tun.mtu", apply: func() { conf.TUN.MTU = 1400 }},
		{name: "tun.name", apply: func() { conf.TUN.Name = "tt-tun" }},
		{name: "tun.rules", apply: func() { conf.TUN.Rules = []string{"pass->203.0.113.0/24", "tcp", "udp"} }},
		{name: "tun.sets", apply: func() {
			conf.TUN.Rules = []string{"pass->@office", "tcp", "udp"}
			conf.TUN.Sets = map[string][]string{"office": {"203.0.113.0/24"}}
		}},
		{name: "tun.strict_routes", apply: func() { conf.TUN.StrictRoutes = true }},
	}
	for index, change := range changes {
		change.apply()
		if err := app.store.Save(conf); err != nil {
			test.Fatal(err)
		}
		if err := app.Reload(); err != nil {
			test.Fatalf("reload after changing %s: %v", change.name, err)
		}
		ttWaitUntil(test, "the TUN to reopen after changing "+change.name, func() bool { return opener.calls.Load() >= int32(index+2) })
		ttWaitUntil(test, "the previous device to close after changing "+change.name, opener.device(index).isClosed)
		ttWaitStatus(test, app, running)
		if selected := ttSelectedTUN(app); selected != "alpha" {
			test.Fatalf("TUN selection after changing %s = %q, want alpha", change.name, selected)
		}
	}
	if calls := opener.calls.Load(); calls != int32(len(changes)+1) {
		test.Fatalf("open calls = %d, want one per change after the first", calls)
	}
}

func TestReloadClearsIneligibleTUNRule(test *testing.T) {
	for _, scenario := range []struct {
		name   string
		change func(*config.Rule)
	}{
		{name: "deleted"},
		{name: "disabled", change: func(rule *config.Rule) { rule.Disabled = true }},
		{name: "remote", change: func(rule *config.Rule) {
			rule.Listen.Way = []bridgeconfig.Node{{LB: []string{"socks5://127.0.0.1:1"}}}
		}},
		{name: "virtual", change: func(rule *config.Rule) { rule.Listen = config.Listen{Virtual: "tt-alpha"} }},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			original := &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)}}
			opener := &ttTUNOpener{}
			app, _ := ttNewTUNApp(test, original, opener)
			ttStart(test, app)
			app.selectTUN("alpha")
			ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Tun == "utun9" })
			changed := &config.Config{Rules: []config.Rule{ttTUNRule("beta", 0)}}
			if scenario.change != nil {
				changed.Rules = []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)}
				scenario.change(&changed.Rules[0])
			}
			if err := app.store.Save(changed); err != nil {
				test.Fatal(err)
			}
			// The remote listener's first bind may fail; only the TUN selection matters here.
			_ = app.Reload()
			if selected := ttSelectedTUN(app); selected != "" {
				test.Fatalf("TUN selection after alpha became ineligible = %q, want none", selected)
			}
			ttAssertTUNChoices(test, app, "", "beta")
			ttWaitUntil(test, "alpha's device to close", opener.device(0).isClosed)

			if err := app.store.Save(original); err != nil {
				test.Fatal(err)
			}
			if err := app.Reload(); err != nil {
				test.Fatal(err)
			}
			status := ttWaitStatus(test, app, func(status api.Status) bool {
				return len(status.Rules) == 2 && status.Rules[0].Running && status.Rules[1].Running
			})
			time.Sleep(300 * time.Millisecond)
			if selected, calls := ttSelectedTUN(app), opener.calls.Load(); selected != "" || calls != 1 || status.Rules[0].Tun != "" {
				test.Fatalf("re-adding alpha: selection = %q, open calls = %d, status = %+v; want TUN still off", selected, calls, status.Rules)
			}
		})
	}
}

func TestStopClearsTUNSelection(test *testing.T) {
	opener := &ttTUNOpener{}
	app, _ := ttNewTUNApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}}, opener)
	ttStart(test, app)
	app.selectTUN("alpha")
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Tun == "utun9" })
	app.stop()
	if selected := ttSelectedTUN(app); selected != "" {
		test.Fatalf("TUN selection after stop = %q, want none", selected)
	}
	ttWaitUntil(test, "the device to close on stop", opener.device(0).isClosed)
	app.selectTUN("alpha")
	time.Sleep(300 * time.Millisecond)
	if selected, calls := ttSelectedTUN(app), opener.calls.Load(); selected != "" || calls != 1 {
		test.Fatalf("selecting after stop: selection = %q, open calls = %d; want none and 1", selected, calls)
	}
}

func TestSelectTUNSavesTheSelection(test *testing.T) {
	opener := &ttTUNOpener{}
	app, _ := ttNewTUNApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)}}, opener)
	ttStart(test, app)
	stored := func() config.Capture {
		test.Helper()
		conf, err := app.store.Load()
		if err != nil {
			test.Fatal(err)
		}
		return conf.Capture
	}
	app.selectTUN("alpha")
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Tun == "utun9" })
	if capture := stored(); capture != (config.Capture{Mode: config.CaptureTUN, Rule: "alpha"}) {
		test.Fatalf("stored capture = %+v, want the TUN of alpha", capture)
	}
	// Selecting another rule with the share of the config keeps the preset.
	app.selectTransparentProxy("beta")
	if capture, selected := stored(), ttSelectedTUN(app); capture != (config.Capture{Mode: config.CaptureTUN, Rule: "beta"}) || selected != "beta" {
		test.Fatalf("after selecting beta: stored capture = %+v, selection = %q; want the TUN of beta", capture, selected)
	}
	app.selectTransparentProxy("")
	if capture, selected := stored(), ttSelectedTUN(app); capture != (config.Capture{}) || selected != "" {
		test.Fatalf("after turning the TUN off: stored capture = %+v, selection = %q; want none", capture, selected)
	}
	ttWaitUntil(test, "alpha's device to close", opener.device(0).isClosed)
	ttWaitUntil(test, "beta's device to close", opener.device(1).isClosed)
}

func TestConfigCaptureOpensTheTUN(test *testing.T) {
	conf := &config.Config{
		Rules:   []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)},
		Capture: config.Capture{Mode: config.CaptureTUN, Rule: "beta"},
	}
	opener := &ttTUNOpener{}
	app, _ := ttNewTUNApp(test, conf, opener)
	// No selection is made: the config alone carries it, as a headless run takes it.
	ttStart(test, app)
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[1].Tun == "utun9" })
	if selected := ttSelectedTUN(app); selected != "beta" {
		test.Fatalf("TUN selection = %q, want beta from the config", selected)
	}
	ttAssertTUNChoices(test, app, "beta", "alpha", "beta")

	// A config whose capture names a rule that cannot carry it yet opens nothing, and opens the TUN once it can.
	conf.Capture.Rule = "gamma"
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	ttWaitUntil(test, "beta's device to close", opener.device(0).isClosed)
	if selected := ttSelectedTUN(app); selected != "" {
		test.Fatalf("TUN selection of a missing rule = %q, want none", selected)
	}
	conf.Rules = append(conf.Rules, ttTUNRule("gamma", 0))
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	ttWaitStatus(test, app, func(status api.Status) bool { return len(status.Rules) == 3 && status.Rules[2].Tun == "utun9" })
}

func TestReloadKeepsARemovedTUNRuleOff(test *testing.T) {
	conf := &config.Config{
		Rules:   []config.Rule{ttTUNRule("alpha", 0)},
		Capture: config.Capture{Mode: config.CaptureTUN, Rule: "alpha"},
	}
	opener := &ttTUNOpener{}
	app, _ := ttNewTUNApp(test, conf, opener)
	ttStart(test, app)
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Tun == "utun9" })
	conf.Rules[0].Disabled = true
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	_ = app.Reload()
	ttWaitUntil(test, "alpha's device to close", opener.device(0).isClosed)
	// Enabling the rule again leaves the TUN off while the config's capture is unchanged, as a cleared selection would.
	conf.Rules[0].Disabled = false
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	ttWaitStatus(test, app, func(status api.Status) bool { return len(status.Rules) == 1 && status.Rules[0].Running })
	time.Sleep(300 * time.Millisecond)
	if selected, calls := ttSelectedTUN(app), opener.calls.Load(); selected != "" || calls != 1 {
		test.Fatalf("re-enabling alpha: selection = %q, open calls = %d; want the TUN still off", selected, calls)
	}
	// Selecting it again opens the TUN.
	app.selectTUN("alpha")
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Tun == "utun9" })
	if calls := opener.calls.Load(); calls != 2 {
		test.Fatalf("open calls after reselecting = %d, want 2", calls)
	}
}

func TestBypassBaseFollowsTUNSupported(test *testing.T) {
	previous := tunSupported
	test.Cleanup(func() { tunSupported = previous })
	for _, supported := range []bool{false, true} {
		tunSupported = supported
		if got := bypassBase(nil) != directBase; got != supported {
			test.Errorf("tunSupported = %v: bypassBase applies the bypass dialer = %v, want %v", supported, got, supported)
		}
	}
}

func TestBypassBaseLeavesStreamListensAndOtherNetworksToLocalNetwork(test *testing.T) {
	ttForceTUNSupported(test)
	recorder := &ttLocalRecorder{Network: localNetwork}
	previous := localNetwork
	localNetwork = recorder
	test.Cleanup(func() { localNetwork = previous })
	base := bypassBase(ttRoutes([]netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}))
	listener, err := base.Listen(context.Background(), "tcp4", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	listener.Close()
	// A cmd: hop runs its command by dialing cmd.
	if conn, err := base.DialContext(context.Background(), "cmd", "true"); err == nil {
		conn.Close()
	}
	if want := []string{"listen tcp4", "dial cmd"}; !slices.Equal(recorder.calls, want) {
		test.Fatalf("localNetwork calls %v, want %v", recorder.calls, want)
	}
}

func TestTUNConfigRoutesWhatTheRulesCapture(test *testing.T) {
	defaults := tun.DefaultConfig()
	if got := tunConfig(nil, config.TUN{}); got.Name != tunName() || !reflect.DeepEqual(got.Addresses, defaults.Addresses) || got.MTU != config.DefaultTUNMTU || got.Linux.StrictRoutes {
		test.Fatalf("tunConfig without settings = %+v, want tun's defaults named %q with MTU %d", got, tunName(), config.DefaultTUNMTU)
	}
	addresses := []string{"198.18.0.1/30", "fd00::1/64"}
	parse := func(list ...string) netset.Prefixes {
		var prefixes []netip.Prefix
		for _, entry := range list {
			prefixes = append(prefixes, netip.MustParsePrefix(entry))
		}
		return netset.PrefixesOf(prefixes...)
	}
	defaultRoutes := func(addresses []netip.Prefix, bypass ...string) netset.Prefixes {
		return netset.PrefixesOf(ttTUNRoutes(addresses, bypass...)...)
	}
	all := tun.DefaultRoutes(networks(addresses, netip.ParsePrefix))
	for _, scenario := range []struct {
		name    string
		noProxy []string
		tun     config.TUN
		want    netset.Prefixes
		// routed and unrouted are addresses the routes hold and leave out.
		routed, unrouted []string
	}{
		// The reserved blocks stay with the system's routes, Tailscale's hosts and MagicDNS among them; the NAT64 prefixes are routed, the rest of ::/8 is not.
		{
			name: "defaults", want: defaultRoutes(defaults.Addresses),
			routed:   []string{"100.63.255.255", "100.128.0.0", "11.0.0.1", "2001:4860::8888", "64:ff9b::808:808"},
			unrouted: []string{"100.100.100.100", "100.101.102.103", "fd7a:115c:a1e0::53", "fd7a:115c:a1e1::1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "::1"},
		},
		{name: "IPv4 address", tun: config.TUN{Addresses: []string{"198.18.0.1/30"}}, want: defaultRoutes([]netip.Prefix{netip.MustParsePrefix("198.18.0.1/30")})},
		{name: "IPv6 address", tun: config.TUN{Addresses: []string{"fd00::1/64"}}, want: defaultRoutes([]netip.Prefix{netip.MustParsePrefix("fd00::1/64")})},
		// The wide no_proxy CIDRs stay off the TUN; the narrow ones stay routed, and the rules let their flows through.
		{
			name: "no_proxy", noProxy: []string{"13.0.0.0/24", "2400:cb00::1", "11.0.0.0/8", "2a00::/16"}, want: defaultRoutes(defaults.Addresses, "13.0.0.0/24", "2400:cb00::1/128", "11.0.0.0/8", "2a00::/16"),
			routed: []string{"2400:cb00::2", "13.0.0.9", "2400:cb00::1"}, unrouted: []string{"11.2.3.4", "2a00::1"},
		},
		{name: "every flow", tun: config.TUN{Rules: []string{"tcp", "udp"}}, want: all},
		// A rule of ports, protocols or domains may match any destination: the TUN routes them all and JumpWay decides.
		{name: "DNS first", tun: config.TUN{Rules: []string{"udp->53", "pass->@reserved", "tcp"}}, want: all},
		{name: "reserved passed first", tun: config.TUN{Rules: []string{"pass->@reserved", "tcp"}}, want: all.Difference(ttWide(rule.ReservedPrefixes()...))},
		// The machine's addresses take no route: passing @local, as the defaults do like TPROXY's, keeps nothing more.
		{name: "local passed", tun: config.TUN{Rules: []string{"pass->@reserved,@local", "tcp"}}, want: all.Difference(ttWide(rule.ReservedPrefixes()...))},
		// The narrow networks a rule passes stay routed: the rules let their flows through.
		{name: "a set and no_proxy passed", noProxy: []string{"192.0.2.7", "12.0.0.0/16"}, tun: config.TUN{Rules: []string{"pass->@office,@no_proxy", "tcp"}, Sets: map[string][]string{"office": {"203.0.113.0/24", "11.0.0.0/8"}}}, want: all.Difference(parse("11.0.0.0/8", "12.0.0.0/16"))},
		// Without no_proxy networks, the rule passes only the destinations it names besides.
		{name: "no no_proxy networks", tun: config.TUN{Rules: []string{"pass->@no_proxy,11.0.0.0/8", "tcp"}}, want: all.Difference(parse("11.0.0.0/8"))},
		{name: "part of the traffic passed", tun: config.TUN{Rules: []string{"pass:udp->203.0.113.0/24", "tcp"}}, want: all},
		{name: "some destinations captured", tun: config.TUN{Rules: []string{"office=tcp->10.0.0.0/8,2001:db8::/32", "reject:udp->192.0.2.0/24:443"}}, want: parse("10.0.0.0/8", "2001:db8::/32", "192.0.2.0/24")},
	} {
		settings := scenario.tun
		if settings.Rules != nil {
			settings.Addresses = addresses
		}
		got := netset.PrefixesOf(tunConfig(scenario.noProxy, settings).Routes...)
		if !reflect.DeepEqual(got.Prefixes(), scenario.want.Prefixes()) {
			test.Errorf("%s: tunConfig routes %v, want %v", scenario.name, got.Prefixes(), scenario.want.Prefixes())
		}
		for _, addr := range scenario.routed {
			if !got.Contains(netip.MustParseAddr(addr)) {
				test.Errorf("%s: the TUN leaves %s out", scenario.name, addr)
			}
		}
		for _, addr := range scenario.unrouted {
			if got.Contains(netip.MustParseAddr(addr)) {
				test.Errorf("%s: the TUN routes %s", scenario.name, addr)
			}
		}
	}
}

func TestTUNRulesDecideTheFlowsOfTheRoutes(test *testing.T) {
	rules, sets := tunRules([]string{"203.0.113.0/24"}, config.TUN{})
	for target, want := range map[string]rule.Action{
		"100.100.100.100:53":       rule.Pass,
		"[fd7a:115c:a1e0::1]:443":  rule.Pass,
		"203.0.113.9:443":          rule.Pass,
		"192.168.1.1:443":          rule.Pass,
		"[fd7a:115c:a1e1::1]:8080": rule.Pass,
		"8.8.8.8:53":               rule.Capture,
		"[2001:4860::8888]:443":    rule.Capture,
		"[64:ff9b::808:808]:443":   rule.Capture,
	} {
		traffic := rule.Traffic{Network: rule.TCP, Dst: netip.MustParseAddrPort(target)}
		if got := rule.Decide(rules, sets, traffic); got != want {
			test.Errorf("the default TUN rules decide %s for %s, want %s", got, target, want)
		}
	}
}

func TestSelectTUNSendsDNSThroughDNSRuleOrDirectly(test *testing.T) {
	for _, scenario := range []struct {
		name string
		dns  config.DNS
		// via is "rule" for the way of dns.rule, "direct" for this machine and "" for the rule carrying the TUN.
		via string
		// tunDNS names the DNS the TUN answers by.
		tunDNS string
	}{
		{name: "the rule carrying the TUN", dns: defaultOf(config.DNSGroup{Servers: []string{"tcp://192.0.2.53"}})},
		{name: "a rule naming the rule carrying the TUN", dns: defaultOf(config.DNSGroup{Servers: []string{"tcp://192.0.2.53"}, Rule: "alpha"})},
		{name: "a rule", dns: defaultOf(config.DNSGroup{Servers: []string{"tcp://192.0.2.53"}, Rule: "beta"}), via: "rule"},
		{name: "direct", dns: defaultOf(config.DNSGroup{Servers: []string{"tcp://192.0.2.53"}, Direct: true}), via: "direct"},
		// The way is that of the DNS tun.dns names, not that of the default DNS.
		{
			name: "tun.dns naming a DNS through a rule", tunDNS: "g",
			dns: config.DNS{Groups: []config.DNSGroup{
				{Name: "d", Default: true, Servers: []string{"tcp://192.0.2.54"}, Direct: true},
				{Name: "g", Servers: []string{"tcp://192.0.2.53"}, Rule: "beta"},
			}},
			via: "rule",
		},
		{
			name: "tun.dns naming a direct DNS", tunDNS: "g",
			dns: config.DNS{Groups: []config.DNSGroup{
				{Name: "d", Default: true, Servers: []string{"tcp://192.0.2.54"}, Rule: "beta"},
				{Name: "g", Servers: []string{"tcp://192.0.2.53"}, Direct: true},
			}},
			via: "direct",
		},
		{
			name: "tun.dns naming a DNS of no way", tunDNS: "g",
			dns: config.DNS{Groups: []config.DNSGroup{
				{Name: "d", Default: true, Servers: []string{"tcp://192.0.2.54"}, Rule: "beta"},
				{Name: "g", Servers: []string{"tcp://192.0.2.53"}},
			}},
		},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			// A proxy of its own, which the way of rule beta asks to CONNECT, for each scenario.
			proxy := ttConnectRecorder(test)
			beta := ttTUNRule("beta", 0)
			beta.Forward.Way = []bridgeconfig.Node{{LB: []string{"http://" + proxy.addr}}}
			conf := &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0), beta}, DNS: scenario.dns, TUN: config.TUN{DNS: scenario.tunDNS}}
			_, opts := ttSelectTUNOptions(test, conf)
			switch scenario.via {
			case "":
				if opts.DNS.Dialer != nil || opts.DNS.ListenConfig != nil {
					test.Fatalf("DNS dialer %v and listen config %v, want the rule's own", opts.DNS.Dialer, opts.DNS.ListenConfig)
				}
			case "direct":
				if opts.DNS.Dialer != opts.DNS.DirectDialer || opts.DNS.ListenConfig == nil {
					test.Fatalf("DNS dialer %v and listen config %v, want those of the direct servers", opts.DNS.Dialer, opts.DNS.ListenConfig)
				}
			case "rule":
				if opts.DNS.Dialer == nil || opts.DNS.ListenConfig == nil {
					test.Fatalf("DNS dialer %v and listen config %v, want those of rule beta", opts.DNS.Dialer, opts.DNS.ListenConfig)
				}
				ctx, cancel := context.WithTimeout(context.Background(), ttWait)
				defer cancel()
				if conn, err := opts.DNS.Dialer.DialContext(ctx, "tcp", "192.0.2.53:53"); err == nil {
					conn.Close()
				}
				if got := proxy.targets(); !slices.Equal(got, []string{"192.0.2.53:53"}) {
					test.Fatalf("the way of rule beta was asked to CONNECT %q, want the DNS server", got)
				}
			}
		})
	}
}

// defaultOf is the DNS of group alone, named d, the default.
func defaultOf(group config.DNSGroup) config.DNS {
	group.Name, group.Default = "d", true
	return config.DNS{Groups: []config.DNSGroup{group}}
}
