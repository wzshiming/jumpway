package engine

import (
	"bufio"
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
	"os"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/wzshiming/bridge"
	bridgeconfig "github.com/wzshiming/bridge/config"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/permuteproxy"
	"github.com/wzshiming/socks5"
	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tun"
	tunelevated "github.com/wzshiming/tun/elevated"
	"golang.org/x/net/dns/dnsmessage"
	wgtun "golang.zx2c4.com/wireguard/tun"
)

// ttTUNAddresses and ttTUNMTU are what every TUN entry is opened with.
var ttTUNAddresses = []netip.Prefix{netip.MustParsePrefix("198.18.0.1/30"), netip.MustParsePrefix("fd00:6a77:7761::1/64")}

const ttTUNMTU = 1500

// ttTUNName is the interface name every TUN entry is opened with.
func ttTUNName() string {
	if runtime.GOOS == "windows" {
		return "JumpWay"
	}
	return "jumpway"
}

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
	dns := func(a *args) { a.dns = config.DNS{Server: "192.0.2.53:53"} }
	ip := func(a *args) { a.ip = config.IP{DisableIPv6: true} }
	udp := func(a *args) { a.udp = config.UDP{Mode: config.UDPModeDirect} }
	onDatabase := func(a *args) { a.selected = "database" }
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
		// The empty stack is gVisor's: naming it changes nothing.
		{name: "tun: default stack named", before: tunAlpha, after: with(tunAlpha, func(a *args) {
			a.settings = captureSettings(config.CaptureTUN, &config.Config{TUN: config.TUN{Stack: config.TUNStackGVisor}})
		})},
		{name: "tun: move", before: tunAlpha, after: with(tunAlpha, toBeta), restarted: []string{"alpha", "beta"}},
		{name: "tun: dns", before: tunAlpha, after: with(tunAlpha, dns), restarted: []string{"alpha"}},
		{name: "tun: ip", before: tunAlpha, after: with(tunAlpha, ip), restarted: []string{"alpha"}},
		{name: "tun on a forward rule: udp", before: with(tunAlpha, onDatabase), after: with(with(tunAlpha, onDatabase), udp), restarted: all},
		// The TPROXY entry swaps every rule's base as the TUN does, so moving between them restarts every rule.
		{name: "select TPROXY", before: off, after: tproxyAlpha, restarted: all},
		{name: "tun to tproxy", before: tunAlpha, after: tproxyAlpha, restarted: all},
		{name: "tproxy: move", before: tproxyAlpha, after: with(tproxyAlpha, toBeta), restarted: []string{"alpha", "beta"}},
		{name: "tproxy: dns", before: tproxyAlpha, after: with(tproxyAlpha, dns), restarted: []string{"alpha"}},
		{name: "tproxy: ip", before: tproxyAlpha, after: with(tproxyAlpha, ip), restarted: []string{"alpha"}},
		{name: "tproxy on a forward rule: udp", before: with(tproxyAlpha, onDatabase), after: with(with(tproxyAlpha, onDatabase), udp), restarted: all},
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
		// The configured rules replace the defaults: the TUN routes the IPv4 of its address but the networks the first rule lets
		// through, office's and no_proxy's, and the overlay networks, which the rules no longer leave out, are routed.
		{
			name:    "configured",
			noProxy: []string{"10.0.0.0/8"},
			tun: config.TUN{
				Name:         "tt-tun",
				Addresses:    []string{"100.64.9.1/30"},
				MTU:          1400,
				Rules:        []string{"pass->@office,@no_proxy", "reject:quic", "tcp", "udp"},
				Sets:         map[string][]string{"office": {"203.0.113.0/24", "192.0.2.9"}},
				StrictRoutes: true,
			},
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
				NoProxy: config.NoProxy{List: scenario.noProxy},
				Rules:   []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)},
				TUN:     scenario.tun,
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
		name           string
		globalUDP      config.UDP
		globalDNS      config.DNS
		globalIP       config.IP
		udpIdle        time.Duration
		dns            tunproxy.DNS
		noIPv4, noIPv6 bool
	}{
		{name: "absent"},
		{name: "tcp", globalUDP: config.UDP{Idle: 120}, globalDNS: config.DNS{Server: "1.1.1.1:53", Idle: 30}, udpIdle: 120 * time.Second, dns: tunproxy.DNS{Servers: []tunproxy.DNSServer{{Address: "1.1.1.1:53", Protocol: "tcp"}}, Idle: 30 * time.Second}},
		{
			name:      "servers",
			globalDNS: config.DNS{Servers: []string{"1.1.1.1:53", "tcp://[2606:4700::1111]", "tls://dns.google", "tls://1.1.1.1:8853?sni=cloudflare-dns.com"}},
			dns: tunproxy.DNS{Servers: []tunproxy.DNSServer{
				{Address: "1.1.1.1:53", Protocol: "udp"},
				{Address: "[2606:4700::1111]:53", Protocol: "tcp"},
				{Address: "dns.google:853", Protocol: "tls"},
				{Address: "1.1.1.1:8853", Protocol: "tls", ServerName: "cloudflare-dns.com"},
			}},
		},
		{name: "explicit tcp", globalDNS: config.DNS{Mode: config.DNSModeTCP}},
		{name: "udp", globalDNS: config.DNS{Mode: config.DNSModeUDP}, dns: tunproxy.DNS{AsUDP: true}},
		{name: "no IPv6", globalIP: config.IP{DisableIPv6: true}, noIPv6: true},
		{name: "no IPv4", globalDNS: config.DNS{Server: "[2606:4700::1111]:53"}, globalIP: config.IP{DisableIPv4: true}, dns: tunproxy.DNS{Servers: []tunproxy.DNSServer{{Address: "[2606:4700::1111]:53", Protocol: "tcp"}}}, noIPv4: true},
		{name: "no IPv6 with DNS as UDP", globalDNS: config.DNS{Mode: config.DNSModeUDP}, globalIP: config.IP{DisableIPv6: true}, dns: tunproxy.DNS{AsUDP: true}, noIPv6: true},
		{name: "udp direct", globalUDP: config.UDP{Mode: config.UDPModeDirect}},
		{name: "udp block", globalUDP: config.UDP{Mode: config.UDPModeBlock}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			direct := ttCountDirectUDP(test)
			_, opts := ttSelectTUNOptions(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}, UDP: scenario.globalUDP, DNS: scenario.globalDNS, IP: scenario.globalIP})
			// The servers the rules let through are asked directly, off the TUN.
			if opts.DNS.Direct == nil || opts.DNS.DirectDialer == nil || opts.DNS.DirectListenConfig == nil || opts.Direct == nil {
				test.Fatalf("TUN served with DNS %+v and Direct %v, want the servers and the flows the rules let through relayed directly", opts.DNS, opts.Direct)
			}
			opts.DNS.Direct, opts.DNS.DirectDialer, opts.DNS.DirectListenConfig = nil, nil, nil
			if rules, sets := tunRules(nil, config.TUN{}); !reflect.DeepEqual(opts.Rules, rules) || !reflect.DeepEqual(opts.Sets, sets) {
				test.Fatalf("TUN served with rules %v and sets %v, want the default rules %v", opts.Rules, opts.Sets, rules)
			}
			if opts.UDPIdle != scenario.udpIdle || !reflect.DeepEqual(opts.DNS, scenario.dns) || opts.NoIPv4 != scenario.noIPv4 || opts.NoIPv6 != scenario.noIPv6 {
				test.Fatalf("TUN served with UDP idle %v, DNS %+v and no IPv4 %v, IPv6 %v, want %v, %+v, %v and %v", opts.UDPIdle, opts.DNS, opts.NoIPv4, opts.NoIPv6, scenario.udpIdle, scenario.dns, scenario.noIPv4, scenario.noIPv6)
			}
			// Whatever the rule's UDP mode, the TUN's own UDP leaves out of the TUN.
			if opts.TunnelUDP == nil {
				test.Fatal("the TUN served without TunnelUDP")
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

// ttCountDirectUDP counts the sockets newDirectUDP's listen configs open for the rest of test.
func ttCountDirectUDP(test *testing.T) func() int {
	var count atomic.Int32
	previous := newDirectUDP
	test.Cleanup(func() { newDirectUDP = previous })
	newDirectUDP = func(routes func() netset.Prefixes) netflow.PacketListener {
		inner := previous(routes)
		return ttListenPacket(func(ctx context.Context, network, address string) (net.PacketConn, error) {
			count.Add(1)
			return inner.ListenPacket(ctx, network, address)
		})
	}
	return func() int { return int(count.Load()) }
}

func TestSelectTUNRelaysDNSOverTCPThroughTheRuleWhateverItsUDPMode(test *testing.T) {
	for _, udpMode := range []string{config.UDPModeDirect, config.UDPModeBlock} {
		for _, dnsMode := range []string{"", config.DNSModeTCP} {
			test.Run(udpMode+" udp, dns "+cmp.Or(dnsMode, "absent"), func(test *testing.T) {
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
				_, opts := ttSelectTUNOptions(test, &config.Config{Rules: []config.Rule{rule}, UDP: config.UDP{Mode: udpMode}, DNS: config.DNS{Mode: dnsMode}})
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
}

// ttDNSFlow is a TUN's UDP flow to a DNS server whose session sends one query, then waits until closed.
type ttDNSFlow struct {
	target netip.AddrPort
	sent   atomic.Bool
	closed chan struct{}
	once   sync.Once
	net.Conn
}

func ttNewDNSFlow(target string) *ttDNSFlow {
	return &ttDNSFlow{target: netip.MustParseAddrPort(target), closed: make(chan struct{})}
}

func (flow *ttDNSFlow) Network() string           { return "udp" }
func (flow *ttDNSFlow) Target() netip.AddrPort    { return flow.target }
func (flow *ttDNSFlow) Client() netip.AddrPort    { return netip.MustParseAddrPort("198.18.0.2:50000") }
func (flow *ttDNSFlow) Reject()                   {}
func (flow *ttDNSFlow) Accept() (net.Conn, error) { return flow, nil }

func (flow *ttDNSFlow) ReadFrom(p []byte) (int, net.Addr, error) {
	if !flow.sent.Swap(true) {
		return copy(p, ttDNSQuery()), net.UDPAddrFromAddrPort(flow.target), nil
	}
	<-flow.closed
	return 0, nil, net.ErrClosed
}

func (flow *ttDNSFlow) WriteTo(p []byte, _ net.Addr) (int, error) { return len(p), nil }

func (flow *ttDNSFlow) Close() error {
	flow.once.Do(func() { close(flow.closed) })
	return nil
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

// ttSelectTUNOptions starts an app of conf, selects alpha's TUN and returns the options serveTUN served it with.
func ttSelectTUNOptions(test *testing.T, conf *config.Config) (*Engine, tunproxy.Options) {
	test.Helper()
	served := make(chan tunproxy.Options, 1)
	previous := serveTUNDevice
	test.Cleanup(func() { serveTUNDevice = previous })
	serveTUNDevice = func(ctx context.Context, opts tunproxy.Options) error {
		select {
		case served <- opts:
		default:
		}
		return previous(ctx, opts)
	}
	app, _ := ttNewTUNApp(test, conf, &ttTUNOpener{})
	ttStart(test, app)
	app.selectTUN("alpha")
	var opts tunproxy.Options
	select {
	case opts = <-served:
	case <-time.After(ttWait):
		test.Fatal("no TUN served")
	}
	return app, opts
}

// ttTCPFlow is a TUN's TCP flow from 198.18.0.2:50000 to target, which Accept answers with conn.
type ttTCPFlow struct {
	target netip.AddrPort
	conn   net.Conn
}

func (flow *ttTCPFlow) Network() string           { return "tcp" }
func (flow *ttTCPFlow) Target() netip.AddrPort    { return flow.target }
func (flow *ttTCPFlow) Client() netip.AddrPort    { return netip.MustParseAddrPort("198.18.0.2:50000") }
func (flow *ttTCPFlow) Reject()                   {}
func (flow *ttTCPFlow) Accept() (net.Conn, error) { return flow.conn, nil }

// ttUDPFlow is a TUN's UDP session from 198.18.0.2:50000 sending a datagram to each target, then waiting until closed; replies gets each reply's source.
type ttUDPFlow struct {
	net.Conn
	targets []netip.AddrPort
	sent    atomic.Int32
	replies chan net.Addr
	closed  chan struct{}
	once    sync.Once
}

func ttNewUDPFlow(targets ...string) *ttUDPFlow {
	flow := &ttUDPFlow{replies: make(chan net.Addr, len(targets)), closed: make(chan struct{})}
	for _, target := range targets {
		flow.targets = append(flow.targets, netip.MustParseAddrPort(target))
	}
	return flow
}

func (flow *ttUDPFlow) Network() string           { return "udp" }
func (flow *ttUDPFlow) Target() netip.AddrPort    { return flow.targets[0] }
func (flow *ttUDPFlow) Client() netip.AddrPort    { return netip.MustParseAddrPort("198.18.0.2:50000") }
func (flow *ttUDPFlow) Reject()                   {}
func (flow *ttUDPFlow) Accept() (net.Conn, error) { return flow, nil }

func (flow *ttUDPFlow) ReadFrom(p []byte) (int, net.Addr, error) {
	if index := int(flow.sent.Add(1)) - 1; index < len(flow.targets) {
		return copy(p, "datagram"), net.UDPAddrFromAddrPort(flow.targets[index]), nil
	}
	<-flow.closed
	return 0, nil, net.ErrClosed
}

func (flow *ttUDPFlow) WriteTo(p []byte, addr net.Addr) (int, error) {
	select {
	case flow.replies <- addr:
		return len(p), nil
	case <-flow.closed:
		return 0, net.ErrClosed
	}
}

func (flow *ttUDPFlow) Close() error {
	flow.once.Do(func() { close(flow.closed) })
	return nil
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
		{name: "dns.server", apply: func() { conf.DNS.Server = "192.0.2.53:53" }},
		{name: "dns.servers", apply: func() { conf.DNS.Server, conf.DNS.Servers = "", []string{"192.0.2.53:53", "tls://192.0.2.54"} }},
		{name: "dns.direct", apply: func() { conf.DNS.Direct = true }},
		{name: "dns.idle", apply: func() { conf.DNS.Idle = 5 }},
		{name: "dns.mode", apply: func() { conf.DNS = config.DNS{Mode: config.DNSModeUDP} }},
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
	// Turning the TPROXY entry off leaves the TUN's selection alone.
	app.selectTPROXY("")
	if capture, selected := stored(), ttSelectedTUN(app); capture.Rule != "alpha" || selected != "alpha" {
		test.Fatalf("after turning TPROXY off: stored capture = %+v, selection = %q; want alpha kept", capture, selected)
	}
	app.selectTUN("")
	if capture, selected := stored(), ttSelectedTUN(app); capture != (config.Capture{}) || selected != "" {
		test.Fatalf("after turning the TUN off: stored capture = %+v, selection = %q; want none", capture, selected)
	}
	ttWaitUntil(test, "alpha's device to close", opener.device(0).isClosed)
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

// ttLocalRecorder records the network of each listen and dial before passing it to Network.
type ttLocalRecorder struct {
	permuteproxy.Network
	calls []string
}

func (recorder *ttLocalRecorder) Listen(ctx context.Context, network, address string) (net.Listener, error) {
	recorder.calls = append(recorder.calls, "listen "+network)
	return recorder.Network.Listen(ctx, network, address)
}

func (recorder *ttLocalRecorder) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	recorder.calls = append(recorder.calls, "dial "+network)
	return recorder.Network.DialContext(ctx, network, address)
}

// ttTUNDevice is a TUN without traffic: Read blocks until Close, Write drops every packet.
type ttTUNDevice struct {
	name   string
	events chan wgtun.Event
	done   chan struct{}
	once   sync.Once
}

func (device *ttTUNDevice) File() *os.File                               { return nil }
func (device *ttTUNDevice) Write(bufs [][]byte, offset int) (int, error) { return len(bufs), nil }
func (device *ttTUNDevice) MTU() (int, error)                            { return 1500, nil }
func (device *ttTUNDevice) Name() (string, error)                        { return device.name, nil }
func (device *ttTUNDevice) Events() <-chan wgtun.Event                   { return device.events }
func (device *ttTUNDevice) BatchSize() int                               { return 1 }

func (device *ttTUNDevice) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	<-device.done
	return 0, os.ErrClosed
}

func (device *ttTUNDevice) Close() error {
	device.once.Do(func() {
		close(device.done)
		close(device.events)
	})
	return nil
}

func (device *ttTUNDevice) isClosed() bool {
	select {
	case <-device.done:
		return true
	default:
		return false
	}
}

// ttTUNOpener is a fake App.openTUN recording its calls: it fails with err, or opens a ttTUNDevice named utun9.
type ttTUNOpener struct {
	err error
	// failures, unless 0, is how many opens fail with err before they succeed.
	failures int32
	calls    atomic.Int32
	mu       sync.Mutex
	requests []tun.Config
	devices  []*ttTUNDevice
}

func (opener *ttTUNOpener) open(ctx context.Context, cfg tun.Config) (*tun.Device, error) {
	opener.mu.Lock()
	opener.requests = append(opener.requests, cfg)
	opener.mu.Unlock()
	calls := opener.calls.Add(1)
	if opener.err != nil && (opener.failures == 0 || calls <= opener.failures) {
		return nil, opener.err
	}
	device := &ttTUNDevice{name: "utun9", events: make(chan wgtun.Event), done: make(chan struct{})}
	opener.mu.Lock()
	opener.devices = append(opener.devices, device)
	opener.mu.Unlock()
	return &tun.Device{Device: device, Interface: "utun9"}, nil
}

func (opener *ttTUNOpener) device(index int) *ttTUNDevice {
	opener.mu.Lock()
	defer opener.mu.Unlock()
	return opener.devices[index]
}

// request is the Config of the open call at index.
func (opener *ttTUNOpener) request(index int) tun.Config {
	opener.mu.Lock()
	defer opener.mu.Unlock()
	return opener.requests[index]
}

// ttBypassRecorder stands in for bypass.NewDialer, recording each capture set and every address its dialers connect to.
type ttBypassRecorder struct {
	mu       sync.Mutex
	captures [][]netip.Prefix
	dialed   []string
}

// newDialer records the routes as they are when the dialer is made.
func (recorder *ttBypassRecorder) newDialer(routes func() netset.Prefixes) bridge.Dialer {
	recorder.mu.Lock()
	recorder.captures = append(recorder.captures, routes().Prefixes())
	recorder.mu.Unlock()
	return &net.Dialer{Control: func(network, address string, _ syscall.RawConn) error {
		recorder.mu.Lock()
		recorder.dialed = append(recorder.dialed, address)
		recorder.mu.Unlock()
		return nil
	}}
}

func (recorder *ttBypassRecorder) recorded() ([][]netip.Prefix, []string) {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	return slices.Clone(recorder.captures), slices.Clone(recorder.dialed)
}

// ttNewTUNApp is newTestApp with opener as its TUN and a ttBypassRecorder as newBypassDialer,
// so no test opens a real TUN or binds to an interface.
func ttNewTUNApp(test *testing.T, conf *config.Config, opener *ttTUNOpener) (*Engine, *ttBypassRecorder) {
	test.Helper()
	ttForceTUNSupported(test)
	recorder := &ttBypassRecorder{}
	previousDialer := newBypassDialer
	newBypassDialer = recorder.newDialer
	// Registered before newTestApp's cleanup, so it runs once the app has stopped.
	test.Cleanup(func() { newBypassDialer = previousDialer })
	app := newTestApp(test, conf)
	app.openTUN = opener.open
	return app, recorder
}

// ttRoutes returns the fixed routes prefixes, as the routes of a TUN.
func ttRoutes(prefixes []netip.Prefix) func() netset.Prefixes {
	routes := netset.PrefixesOf(prefixes...)
	return func() netset.Prefixes { return routes }
}

// ttForceTUNSupported makes the TUN entry supported for the rest of test, even where this platform cannot open a TUN.
func ttForceTUNSupported(test *testing.T) {
	previous := tunSupported
	tunSupported = true
	test.Cleanup(func() { tunSupported = previous })
}

// ttTUNRule is the http proxy rule name on 127.0.0.1:port.
func ttTUNRule(name string, port uint32) config.Rule {
	return config.Rule{Name: name, Listen: config.Listen{Host: "127.0.0.1", Port: port, Protocols: []config.Protocol{{Type: config.ProtocolHTTP}}}}
}

// ttStart reloads app and waits for every rule to run.
func ttStart(test *testing.T, app *Engine) api.Status {
	test.Helper()
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	status := ttWaitStatus(test, app, func(status api.Status) bool {
		for _, rule := range status.Rules {
			if !rule.Running {
				return false
			}
		}
		return len(status.Rules) != 0
	})
	return status
}

func ttSelectedTUN(app *Engine) string {
	app.mu.Lock()
	defer app.mu.Unlock()
	return app.tunRule
}

// ttAssertTUNChoices fails unless exactly the named rules can carry the TUN entry, as a tray offers them, with only selected
// selected, or none when selected is empty.
func ttAssertTUNChoices(test *testing.T, app *Engine, selected string, names ...string) {
	test.Helper()
	snapshot := app.Snapshot()
	ttAssertCaptureChoices(test, "TUN", snapshot, snapshot.TUNRule, selected, names)
}

// ttAssertCaptureChoices fails unless the rules of snapshot that can carry a capture entry are names, and the entry's
// rule among them, current, is selected.
func ttAssertCaptureChoices(test *testing.T, label string, snapshot Snapshot, current, selected string, names []string) {
	test.Helper()
	var capable []string
	for _, rule := range snapshot.Rules {
		if rule.TUNCapable() {
			capable = append(capable, rule.Name)
		}
	}
	if got := slices.Sorted(slices.Values(capable)); !slices.Equal(got, slices.Sorted(slices.Values(names))) {
		test.Fatalf("%s rules = %v, want %v", label, got, names)
	}
	if !slices.Contains(capable, current) {
		current = ""
	}
	if current != selected {
		test.Fatalf("%s selection = %q, want %q", label, current, selected)
	}
}

// ttRefused reports whether nothing accepts TCP connections at address.
func ttRefused(address string) bool {
	connection, err := net.DialTimeout("tcp", address, 100*time.Millisecond)
	if err == nil {
		connection.Close()
	}
	return err != nil
}

// ttFreePort returns a loopback port nothing listens on, and its address.
func ttFreePort(test *testing.T) (uint32, string) {
	test.Helper()
	listener := occupyPort(test)
	if err := listener.Close(); err != nil {
		test.Fatal(err)
	}
	return uint32(listener.Addr().(*net.TCPAddr).Port), listener.Addr().String()
}

// ttAssertRefused fails when something accepts TCP connections at address.
func ttAssertRefused(test *testing.T, address string) {
	test.Helper()
	connection, err := net.DialTimeout("tcp", address, ttWait)
	if err == nil {
		connection.Close()
		test.Fatalf("%s accepted a connection, want it refused", address)
	}
}

func ttWaitStatus(test *testing.T, app *Engine, ready func(api.Status) bool) api.Status {
	test.Helper()
	deadline := time.Now().Add(ttWait)
	for {
		status := app.Status()
		if ready(status) {
			return status
		}
		if time.Now().After(deadline) {
			test.Fatalf("status did not converge: %+v", status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func ttWaitUntil(test *testing.T, what string, ready func() bool) {
	test.Helper()
	deadline := time.Now().Add(ttWait)
	for !ready() {
		if time.Now().After(deadline) {
			test.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// ttDNSQuery is a well-formed DNS query for example.com A, which the DNS handler asks upstream; one that does not parse it answers itself.
func ttDNSQuery() []byte {
	question := dnsmessage.Question{Name: dnsmessage.MustNewName("example.com."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}
	query, err := (&dnsmessage.Message{Header: dnsmessage.Header{ID: 0x4242, RecursionDesired: true}, Questions: []dnsmessage.Question{question}}).Pack()
	if err != nil {
		panic(err)
	}
	return query
}

func TestDefaultsAreWhatTheEntriesApply(test *testing.T) {
	device := tun.DefaultConfig()
	for _, goos := range []string{"linux", "windows", "darwin"} {
		got := defaults(goos)
		if got.UDP != (config.UDP{Idle: 60}) {
			test.Errorf("%s: udp defaults = %+v, want only the idle", goos, got.UDP)
		}
		if !reflect.DeepEqual(got.DNS, config.DNS{Idle: 10}) {
			test.Errorf("%s: dns defaults = %+v", goos, got.DNS)
		}
		if got.IP != (config.IP{}) {
			test.Errorf("%s: ip defaults = %+v, want both families", goos, got.IP)
		}
		if got.TPROXY.Backend != tproxy.DefaultBackend || !slices.Equal(got.TPROXY.Rules, config.DefaultTPROXYRules) || got.TPROXY.Sets != nil {
			test.Errorf("%s: tproxy defaults = %+v, want the platform's backend and the default rules", goos, got.TPROXY)
		}
		wantName := tunName()
		if goos == "darwin" {
			wantName = ""
		}
		var addresses []string
		for _, address := range device.Addresses {
			addresses = append(addresses, address.String())
		}
		want := config.TUN{Name: wantName, Addresses: addresses, MTU: uint32(device.MTU), Rules: config.DefaultTUNRules, Stack: config.TUNStackGVisor}
		if !reflect.DeepEqual(got.TUN, want) {
			test.Errorf("%s: tun defaults = %+v, want %+v", goos, got.TUN, want)
		}
		// The defaults, stored, open the same device as none.
		stored := got.TUN
		stored.Name = cmp.Or(stored.Name, tunName())
		if !reflect.DeepEqual(tunConfig(nil, stored), tunConfig(nil, config.TUN{})) {
			test.Errorf("%s: the stored defaults open %+v, want the default device", goos, tunConfig(nil, stored))
		}
	}
}

// ttTUNRoutes is what JumpWay routes by default for addresses, tun's default routes less the wide reserved blocks and the wide networks of bypass, see ttWide.
func ttTUNRoutes(addresses []netip.Prefix, bypass ...string) []netip.Prefix {
	prefixes := rule.ReservedPrefixes()
	for _, network := range bypass {
		prefixes = append(prefixes, netip.MustParsePrefix(network))
	}
	return tun.DefaultRoutes(addresses).Difference(ttWide(prefixes...)).Prefixes()
}

// ttWide are the prefixes a rule that lets all their traffic through keeps from the routes of the TUN, those of at most
// 16 bits of IPv4 and 48 of IPv6: a narrower one stays routed, and the rules let its flows through off the TUN.
func ttWide(prefixes ...netip.Prefix) netset.Prefixes {
	return netset.PrefixesOf(slices.DeleteFunc(slices.Clone(prefixes), func(prefix netip.Prefix) bool {
		return prefix.Addr().Is4() && prefix.Bits() > 16 || prefix.Addr().Is6() && prefix.Bits() > 48
	})...)
}

func TestTUNConfigRoutesWhatTheRulesCapture(test *testing.T) {
	defaults := tun.DefaultConfig()
	if got := tunConfig(nil, config.TUN{}); got.Name != tunName() || !reflect.DeepEqual(got.Addresses, defaults.Addresses) || got.MTU != defaults.MTU || got.Linux.StrictRoutes {
		test.Fatalf("tunConfig without settings = %+v, want tun's defaults named %q", got, tunName())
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

func TestExplainTUNShowsTheRoutesOfTheRulesAndWhatJumpWayDecides(test *testing.T) {
	got, err := explainTUN([]string{"11.0.0.0/8"}, config.TUN{Addresses: []string{"198.18.0.1/30"}, Rules: []string{"pass->@no_proxy", "reject:quic", "tcp", "udp"}})
	if err != nil {
		test.Fatal(err)
	}
	routes := tun.DefaultRoutes([]netip.Prefix{netip.MustParsePrefix("198.18.0.1/30")}).Difference(netset.PrefixesOf(netip.MustParsePrefix("11.0.0.0/8")))
	var want []string
	for _, route := range routes.Prefixes() {
		want = append(want, route.String())
	}
	// The pass rule before the first capture is the routes' to decide; JumpWay decides the rest.
	if !slices.Equal(got.Routes, want) {
		test.Fatalf("explainTUN routes %v, want %v", got.Routes, want)
	}
	// The pass rule before the first capture is the routes' to decide; JumpWay decides the rest, sniffing for QUIC.
	wantProcess := api.ProcessRules{Rules: []api.ProcessRule{
		{Rule: "reject:quic", Action: "reject", Network: "udp", Protocol: "quic", Destinations: []string{}, Sources: []string{}, Sniffs: true},
		{Rule: "tcp", Action: "capture", Network: "tcp", Destinations: []string{}, Sources: []string{}},
		{Rule: "udp", Action: "capture", Network: "udp", Destinations: []string{}, Sources: []string{}},
	}, Sets: []api.ProcessSet{}}
	if !reflect.DeepEqual(got.Process, wantProcess) {
		test.Fatalf("explainTUN process %+v, want %+v", got.Process, wantProcess)
	}
	// Each rule tells what it matches, and the sets it names are listed with their networks, @reserved's included.
	got, err = explainTUN([]string{"203.0.113.0/24"}, config.TUN{Rules: []string{"udp->53", "office=tcp->@office,*.example.com<-10.1.0.0/16", "pass->@reserved,@no_proxy,@local", "reject:tls->ads.example", "tcp"}, Sets: map[string][]string{"office": {"10.8.0.0/16", "192.0.2.10"}}})
	if err != nil {
		test.Fatal(err)
	}
	office := got.Process.Rules[1]
	if office.Action != "capture" || office.Name != "office" || office.Network != "tcp" || !office.Sniffs ||
		!slices.Equal(office.Destinations, []string{"example.com", "@office"}) && !slices.Equal(office.Destinations, []string{"*.example.com", "@office"}) ||
		!slices.Equal(office.Sources, []string{"10.1.0.0/16"}) {
		test.Errorf("office rule = %+v", office)
	}
	if pass := got.Process.Rules[2]; pass.Action != "pass" || !slices.Equal(pass.Destinations, []string{"@reserved", "@no_proxy", "@local"}) {
		test.Errorf("pass rule = %+v", pass)
	}
	var names []string
	for _, set := range got.Process.Sets {
		names = append(names, set.Name)
	}
	if !slices.Equal(names, []string{"office", "reserved", "no_proxy"}) || !slices.Equal(got.Process.Sets[0].Networks, []string{"10.8.0.0/16", "192.0.2.10/32"}) ||
		len(got.Process.Sets[1].Networks) != len(rule.ReservedPrefixes()) || !slices.Equal(got.Process.Sets[2].Networks, []string{"203.0.113.0/24"}) {
		test.Errorf("sets = %+v", got.Process.Sets)
	}
	if _, err := explainTUN(nil, config.TUN{Rules: []string{"pass->10.0.0.0/8"}}); err == nil {
		test.Fatal("explainTUN of rules that capture nothing succeeded, want the error Serve would give")
	}
}

func TestExplainTPROXYShowsWhatEveryBackendInstalls(test *testing.T) {
	for _, backend := range tproxy.AllBackends() {
		got, err := explainTPROXY([]string{"203.0.113.0/24"}, config.TPROXY{Backend: backend})
		if err != nil {
			test.Fatalf("%s: %v", backend, err)
		}
		if got.Backend != backend || len(got.Families) != 2 || got.Families[0].Family != "IPv4" || len(got.Families[0].System) == 0 || len(got.Sockets) == 0 {
			test.Fatalf("%s: explainTPROXY = %+v, want both families with what the backend installs", backend, got)
		}
		text := ""
		for _, part := range got.Families[0].System {
			text += part.Text
		}
		// The wide reserved blocks are the packet filter's; no_proxy's /24 is too narrow for it, JumpWay lets it through.
		// WinDivert writes a network as the range of its addresses.
		if !strings.Contains(text, "10.0.0.0") || strings.Contains(text, "203.0.113.0") {
			test.Errorf("%s: the IPv4 system rules want 10.0.0.0/8 and not no_proxy:\n%s", backend, text)
		}
		if pass := got.Rules[2]; pass.Action != "pass" || !slices.Contains(pass.Narrow, "203.0.113.0/24") {
			test.Errorf("%s: the pass rule %+v, want no_proxy among its narrow destinations", backend, pass)
		}
	}
}

// TestExplainTPROXYTellsBothFamiliesOnce checks that the explanation tells what the two families share once: the sockets, the
// rules the packet filter installs, those a rule does alike for TCP and UDP in one row, the sets with their networks split by
// family, the narrow destinations JumpWay lets through, the process rules once when they are the same, and the parts of the commands every family runs alike.
func TestExplainTPROXYTellsBothFamiliesOnce(test *testing.T) {
	got, err := explainTPROXY([]string{"203.0.113.0/24"}, config.TPROXY{Backend: config.TPROXYBackendPF, Rules: []string{"udp->53", "pass->@reserved,@no_proxy,@local", "tcp->@office", "tcp", "udp"}, Sets: map[string][]string{"office": {"93.184.216.34"}}})
	if err != nil {
		test.Fatal(err)
	}
	both := []string{"IPv4", "IPv6"}
	if want := []api.TPROXYSocket{{Network: "tcp", Port: 65001, Families: both}, {Network: "udp", Port: 65002, Families: both}, {Network: "udp", Target: 53, Port: 65003, Families: both}}; !reflect.DeepEqual(got.Sockets, want) {
		test.Errorf("sockets = %+v, want %+v", got.Sockets, want)
	}
	type row struct {
		rule, networks, action string
		port                   int
		families               string
	}
	var rows []row
	for _, r := range got.Rules {
		rows = append(rows, row{r.Rule.Rule, strings.Join(r.Networks, ","), r.Action, r.Port, strings.Join(r.Families, ",")})
	}
	want := []row{
		{"udp->53", "udp", "capture", 65003, "IPv4,IPv6"},
		{"pass->@reserved,@no_proxy,@local", "tcp,udp", "pass", 0, "IPv4,IPv6"},
		{"tcp->@office", "tcp", "capture", 65001, "IPv4"},
		{"tcp", "tcp", "capture", 65001, "IPv4,IPv6"},
		{"udp", "udp", "capture", 65002, "IPv4,IPv6"},
	}
	if !reflect.DeepEqual(rows, want) {
		test.Errorf("rules =\n%v\nwant\n%v", rows, want)
	}
	if len(got.Sets) != 3 || got.Sets[0].Name != "reserved" || len(got.Sets[0].IPv4) == 0 || len(got.Sets[0].IPv6) == 0 ||
		!reflect.DeepEqual(got.Sets[1], api.TPROXYSet{Name: "no_proxy", IPv4: []string{"203.0.113.0/24"}, IPv6: []string{}}) ||
		!reflect.DeepEqual(got.Sets[2], api.TPROXYSet{Name: "office", IPv4: []string{"93.184.216.34/32"}, IPv6: []string{}}) {
		test.Errorf("sets = %+v, want reserved, no_proxy and office split by family", got.Sets)
	}
	// JumpWay lets the narrow destinations of the pass rule through, so it decides from that rule on; the rule of the
	// office is IPv4's alone, so each family has rules of its own.
	if len(got.Process) != 2 || !reflect.DeepEqual(got.Process[0].Families, []string{"IPv4"}) || len(got.Process[0].Rules.Rules) != 5 || len(got.Process[1].Rules.Rules) != 4 {
		test.Errorf("process = %+v, want one entry for each family", got.Process)
	}
	if narrow := got.Rules[1].Narrow; !slices.Contains(narrow, "203.0.113.0/24") || !slices.Contains(narrow, "192.0.2.0/24") || slices.Contains(narrow, "10.0.0.0/8") {
		test.Errorf("the narrow destinations of the pass rule are %v, want no_proxy and the narrow reserved blocks", narrow)
	}
	same, err := explainTPROXY(nil, config.TPROXY{Backend: config.TPROXYBackendPF, Rules: []string{"pass->10.0.0.0/8", "tcp"}})
	if err != nil {
		test.Fatal(err)
	}
	if len(same.Process) != 1 || !reflect.DeepEqual(same.Process[0].Families, both) {
		test.Errorf("process = %+v, want one entry for both families", same.Process)
	}
	if len(got.Families) != 2 || !got.Families[0].System[0].Shared || !got.Families[1].System[0].Shared || got.Families[0].System[1].Shared {
		test.Errorf("families = %+v, want the pf anchors shared and the rest of each family its own", got.Families)
	}
}

func TestSelectTUNSendsDNSThroughDNSRuleOrDirectly(test *testing.T) {
	proxy := ttConnectRecorder(test)
	beta := ttTUNRule("beta", 0)
	beta.Forward.Way = []bridgeconfig.Node{{LB: []string{"http://" + proxy.addr}}}
	for _, scenario := range []struct {
		name string
		dns  config.DNS
		// via is "rule" for the way of dns.rule, "direct" for this machine and "" for the rule carrying the TUN.
		via string
	}{
		{name: "the rule carrying the TUN", dns: config.DNS{Servers: []string{"tcp://192.0.2.53"}}},
		{name: "dns.rule naming the rule carrying the TUN", dns: config.DNS{Servers: []string{"tcp://192.0.2.53"}, Rule: "alpha"}},
		{name: "dns.rule", dns: config.DNS{Servers: []string{"tcp://192.0.2.53"}, Rule: "beta"}, via: "rule"},
		{name: "dns.direct", dns: config.DNS{Servers: []string{"tcp://192.0.2.53"}, Direct: true}, via: "direct"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			conf := &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0), beta}, DNS: scenario.dns}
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

// ttConnectRecorder is a loopback HTTP proxy that records the target of each CONNECT and answers it with an empty tunnel.
type ttConnectProxy struct {
	addr string
	mu   sync.Mutex
	seen []string
}

func ttConnectRecorder(test *testing.T) *ttConnectProxy {
	test.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { listener.Close() })
	proxy := &ttConnectProxy{addr: listener.Addr().String()}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				request, err := http.ReadRequest(bufio.NewReader(conn))
				if err != nil {
					return
				}
				proxy.mu.Lock()
				proxy.seen = append(proxy.seen, request.Host)
				proxy.mu.Unlock()
				io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
			}()
		}
	}()
	return proxy
}

func (proxy *ttConnectProxy) targets() []string {
	proxy.mu.Lock()
	defer proxy.mu.Unlock()
	return slices.Clone(proxy.seen)
}
