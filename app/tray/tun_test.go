package tray

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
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
	"github.com/wzshiming/jumpway"

	"github.com/wzshiming/jumpway/app/web/services/configs"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/permuteproxy"
	"github.com/wzshiming/socks5"
	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tun"
	tunelevated "github.com/wzshiming/tun/elevated"
	"golang.org/x/net/dns/dnsmessage"
	wgtun "golang.zx2c4.com/wireguard/tun"
)

// ttWait bounds every wait for something that must happen.
const ttWait = 5 * time.Second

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

func TestTUNDialerPassesClientAddr(test *testing.T) {
	client := &net.TCPAddr{IP: net.IPv4(198, 18, 0, 1), Port: 50000}
	for _, scenario := range []struct {
		name   string
		client net.Addr
		want   string
	}{
		{name: "captured flow", client: client, want: client.String()},
		{name: "no client", want: ""},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			inner := &ttClientAddrDialer{}
			ctx := netflow.WithClientAddr(context.Background(), scenario.client)
			if _, err := (tunDialer{inner: inner}).DialContext(ctx, "tcp", "192.0.2.1:443"); err != nil {
				test.Fatal(err)
			}
			if inner.client != scenario.want || inner.address != "192.0.2.1:443" {
				test.Fatalf("rule dialer saw client %q dialing %q, want client %q dialing 192.0.2.1:443", inner.client, inner.address, scenario.want)
			}
		})
	}
}

// ttClientAddrDialer records the jumpway client address and the address of its last dial.
type ttClientAddrDialer struct {
	client, address string
}

func (dialer *ttClientAddrDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	dialer.client = jumpway.ClientAddr(ctx)
	dialer.address = address
	conn, peer := net.Pipe()
	peer.Close()
	return conn, nil
}

func TestRuleStateTUNCapable(test *testing.T) {
	for _, scenario := range []struct {
		name  string
		state ruleState
		want  bool
	}{
		{name: "http proxy", state: ruleState{http: true}, want: true},
		{name: "socks proxy", state: ruleState{}, want: true},
		{name: "forward", state: ruleState{target: "10.0.0.5:5432"}, want: true},
		{name: "remote", state: ruleState{remote: true, http: true}},
		{name: "virtual", state: ruleState{virtual: true, http: true}},
	} {
		if got := scenario.state.tunCapable(); got != scenario.want {
			test.Errorf("%s: tunCapable() = %v, want %v", scenario.name, got, scenario.want)
		}
	}
}

func TestBuildMenuTUNItems(test *testing.T) {
	ttForceTUNSupported(test)
	app := &App{rules: []*ruleState{
		{name: "alpha", address: "127.0.0.1:1097", http: true, running: true},
		{name: "database", address: "127.0.0.1:15432", target: "10.0.0.5:5432"},
		{name: "socks", address: "127.0.0.1:1081", running: true},
		{name: "remote", address: "0.0.0.0:2097", remote: true, http: true},
		{name: "virtual", address: "virtual://x", virtual: true, http: true, running: true},
	}}
	app.buildMenu()
	ttAssertTUNMenu(test, app, "", "alpha", "database", "socks")
	app.tunRule = "database"
	app.buildMenu()
	ttAssertTUNMenu(test, app, "database", "alpha", "database", "socks")
}

func TestBuildMenuWithoutTUNCapableRule(test *testing.T) {
	ttForceTUNSupported(test)
	app := &App{rules: []*ruleState{
		{name: "remote", address: "0.0.0.0:2097", remote: true, http: true},
		{name: "virtual", address: "virtual://x", virtual: true, http: true},
	}}
	app.buildMenu()
	ttAssertTUNMenu(test, app, "")
}

func TestBuildMenuOmitsTUNWhenUnsupported(test *testing.T) {
	previous := tunSupported
	tunSupported = false
	test.Cleanup(func() { tunSupported = previous })
	app := &App{rules: []*ruleState{
		{name: "alpha", address: "127.0.0.1:1097", http: true, running: true},
		{name: "database", address: "127.0.0.1:15432", target: "10.0.0.5:5432"},
	}, systemProxyRule: "alpha", tunRule: "alpha"}
	app.buildMenu()
	items := app.menuItems
	if items.tunOff != nil || len(items.tun) != 0 {
		test.Fatalf("unsupported platform: TUN Off = %v, TUN items = %v; want none", items.tunOff, items.tun)
	}
	if items.web == nil || items.manual == nil || items.manual.IsChecked() || items.noLocalRule != nil {
		test.Fatalf("unsupported platform changed the other items: %+v", items)
	}
	if proxy := items.proxies["alpha"]; len(items.proxies) != 1 || proxy == nil || !proxy.IsChecked() {
		test.Fatalf("System Proxy items = %v, want alpha checked", items.proxies)
	}
	if got := slices.Sorted(maps.Keys(items.rules)); !slices.Equal(got, []string{"alpha", "database"}) {
		test.Fatalf("rule status items = %v, want alpha and database", got)
	}
	if got := slices.Sorted(maps.Keys(items.exports)); !slices.Equal(got, []string{"alpha"}) {
		test.Fatalf("export items = %v, want alpha", got)
	}

	tunSupported = true
	app.buildMenu()
	ttAssertTUNMenu(test, app, "alpha", "alpha", "database")
}

func TestUpdateStatusSyncsTUNChecks(test *testing.T) {
	ttForceTUNSupported(test)
	app := &App{rules: []*ruleState{
		{name: "alpha", address: "127.0.0.1:1097", http: true},
		{name: "beta", address: "127.0.0.1:1099", http: true},
	}}
	app.buildMenu()
	app.tunRule = "beta"
	app.updateStatus()
	ttAssertTUNMenu(test, app, "beta", "alpha", "beta")
	app.tunRule = ""
	app.updateStatus()
	ttAssertTUNMenu(test, app, "", "alpha", "beta")
}

func TestEnabledRulesTUNFingerprints(test *testing.T) {
	rules := []config.Rule{
		ttTUNRule("alpha", 1080),
		{Name: "database", Listen: config.Listen{Port: 15432}, Forward: config.Forward{Host: "10.0.0.5", Port: 5432}},
		{Name: "beta", Listen: config.Listen{Port: 1081}},
		{Name: "off", Disabled: true, Listen: config.Listen{Port: 1082}},
	}
	names := []string{"alpha", "database", "beta"}
	noProxy, otherNoProxy := []string{"10.0.0.0/8"}, []string{"192.0.2.0/24"}
	capture := []netip.Prefix{netip.MustParsePrefix("0.0.0.0/1"), netip.MustParsePrefix("128.0.0.0/1")}
	otherCapture := []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}
	prints := func(noProxy []string, selected string, capture []netip.Prefix) map[string]string {
		test.Helper()
		return ttEnabledFingerprints(test, rules, names, noProxy, selected, "tun", capture)
	}
	off := prints(noProxy, "", nil)
	if prints(otherNoProxy, "", nil)["alpha"] == off["alpha"] {
		test.Fatal("TUN off: a proxy rule's fingerprint ignores no_proxy")
	}
	if prints(otherNoProxy, "", nil)["database"] != off["database"] {
		test.Fatal("TUN off: a forward rule's fingerprint folds in no_proxy")
	}
	if !maps.Equal(prints(noProxy, "", capture), off) {
		test.Fatal("TUN off: fingerprints fold in a capture")
	}
	onAlpha := prints(noProxy, "alpha", capture)
	for _, name := range names {
		if onAlpha[name] == off[name] {
			test.Fatalf("selecting alpha left %q's fingerprint unchanged", name)
		}
	}
	if prints(otherNoProxy, "alpha", capture)["database"] == onAlpha["database"] {
		test.Fatal("TUN on: a forward rule's fingerprint ignores no_proxy")
	}
	for name, fingerprint := range prints(noProxy, "alpha", otherCapture) {
		if fingerprint == onAlpha[name] {
			test.Fatalf("TUN on: %q's fingerprint ignores the capture", name)
		}
	}
	onBeta := prints(noProxy, "beta", capture)
	if onBeta["alpha"] == onAlpha["alpha"] || onBeta["beta"] == onAlpha["beta"] {
		test.Fatal("moving the TUN from alpha to beta left either rule's fingerprint unchanged")
	}
	if onBeta["database"] != onAlpha["database"] {
		test.Fatal("moving the TUN between other rules changed the database rule's fingerprint")
	}
	// The TPROXY entry swaps every rule's base as the TUN does, so moving between them restarts every rule.
	tproxyOnAlpha := ttEnabledFingerprints(test, rules, names, noProxy, "alpha", "tproxy", nil)
	for _, name := range names {
		if tproxyOnAlpha[name] == onAlpha[name] || tproxyOnAlpha[name] == off[name] {
			test.Fatalf("TPROXY on alpha left %q's fingerprint as with the TUN on it or with both off", name)
		}
	}
	if tproxyOnBeta := ttEnabledFingerprints(test, rules, names, noProxy, "beta", "tproxy", nil); tproxyOnBeta["alpha"] == tproxyOnAlpha["alpha"] || tproxyOnBeta["database"] != tproxyOnAlpha["database"] {
		test.Fatal("moving TPROXY from alpha to beta left alpha's fingerprint unchanged or changed the database rule's")
	}
}

func TestEnabledRulesRestartOnlyTheCaptureRuleOnADNSChange(test *testing.T) {
	rules := []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)}
	changed := config.DNS{Server: "192.0.2.53:53"}
	for _, mode := range []string{"tun", "tproxy"} {
		_, before := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "alpha", mode, "", nil)
		_, after := enabledRules(rules, nil, config.UDP{}, changed, config.IP{}, "alpha", mode, "", nil)
		if before["alpha"] == after["alpha"] || before["beta"] != after["beta"] {
			test.Fatalf("%s: a dns change left alpha's fingerprint unchanged or changed beta's", mode)
		}
	}
	_, before := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "", "", "", nil)
	_, after := enabledRules(rules, nil, config.UDP{}, changed, config.IP{}, "", "", "", nil)
	if before["alpha"] != after["alpha"] || before["beta"] != after["beta"] {
		test.Fatal("a dns change restarted rules while neither TUN nor TPROXY runs")
	}
}

func TestEnabledRulesRestartOnlyTheCaptureRuleOnAnIPChange(test *testing.T) {
	rules := []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)}
	changed := config.IP{DisableIPv6: true}
	for _, mode := range []string{"tun", "tproxy"} {
		_, before := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "alpha", mode, "", nil)
		_, after := enabledRules(rules, nil, config.UDP{}, config.DNS{}, changed, "alpha", mode, "", nil)
		if before["alpha"] == after["alpha"] || before["beta"] != after["beta"] {
			test.Fatalf("%s: an ip change left alpha's fingerprint unchanged or changed beta's", mode)
		}
	}
	_, before := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "", "", "", nil)
	_, after := enabledRules(rules, nil, config.UDP{}, config.DNS{}, changed, "", "", "", nil)
	if before["alpha"] != after["alpha"] || before["beta"] != after["beta"] {
		test.Fatal("an ip change restarted rules while neither TUN nor TPROXY runs")
	}
}

func TestEnabledRulesRestartProxyRulesAndTheCaptureRuleOnAUDPChange(test *testing.T) {
	target := ttTUNRule("database", 0)
	target.Forward = config.Forward{Port: 5432}
	rules := []config.Rule{ttTUNRule("alpha", 0), target}
	changed := config.UDP{Mode: config.UDPModeDirect}
	_, before := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "", "", "", nil)
	_, after := enabledRules(rules, nil, changed, config.DNS{}, config.IP{}, "", "", "", nil)
	if before["alpha"] == after["alpha"] || before["database"] != after["database"] {
		test.Fatal("a udp change left the proxy rule's fingerprint unchanged or changed the forward rule's")
	}
	for _, mode := range []string{"tun", "tproxy"} {
		_, before := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "database", mode, "", nil)
		_, after := enabledRules(rules, nil, changed, config.DNS{}, config.IP{}, "database", mode, "", nil)
		if before["database"] == after["database"] || before["alpha"] == after["alpha"] {
			test.Fatalf("%s: a udp change left the forward rule carrying the capture or the proxy rule unchanged", mode)
		}
	}
}

// ttEnabledFingerprints fingerprints rules with selected capturing in mode ("tun" or "tproxy", unused when selected is empty), wanting exactly names enabled.
func ttEnabledFingerprints(test *testing.T, rules []config.Rule, names, noProxy []string, selected, mode string, capture []netip.Prefix) map[string]string {
	test.Helper()
	if selected == "" {
		mode = ""
	}
	enabled, fingerprints := enabledRules(rules, noProxy, config.UDP{}, config.DNS{}, config.IP{}, selected, mode, "", capture)
	got := make([]string, 0, len(enabled))
	for _, rule := range enabled {
		got = append(got, rule.Name)
	}
	if !slices.Equal(got, names) || len(fingerprints) != len(names) {
		test.Fatalf("enabledRules kept %v with %d fingerprints, want %v", got, len(fingerprints), names)
	}
	return fingerprints
}

func TestReloadLeavesTUNOff(test *testing.T) {
	opener := &ttTUNOpener{}
	app, recorder := ttNewTUNApp(test, &config.Config{Rules: []config.Rule{
		ttTUNRule("alpha", 0),
		{Name: "database", Listen: config.Listen{Host: "127.0.0.1"}, Forward: config.Forward{Host: "127.0.0.1", Port: 9}},
		{Name: "virtual", Listen: config.Listen{Virtual: "tt-entry"}},
		{Name: "disabled", Disabled: true, Listen: config.Listen{Host: "127.0.0.1"}},
	}}, opener)
	status := ttStart(test, app)
	for _, rule := range status.Rules {
		if rule.Tun != "" {
			test.Fatalf("rule %q runs on TUN %q at launch, want none", rule.Name, rule.Tun)
		}
	}
	ttAssertTUNMenu(test, app, "", "alpha", "database")
	if selected := ttSelectedTUN(app); selected != "" {
		test.Fatalf("TUN selection at launch = %q, want off", selected)
	}
	if captures, _ := recorder.recorded(); opener.calls.Load() != 0 || len(captures) != 0 {
		test.Fatalf("launch opened %d TUNs and built %d bypass dialers, want none", opener.calls.Load(), len(captures))
	}
}

func TestSelectTUNOpensDevice(test *testing.T) {
	opener := &ttTUNOpener{}
	app, _ := ttNewTUNApp(test, &config.Config{
		NoProxy: config.NoProxy{List: []string{"10.0.0.0/8", "192.0.2.7", "example.invalid"}},
		Rules:   []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)},
	}, opener)
	ttStart(test, app)
	app.selectTUN("alpha")
	ttAssertTUNMenu(test, app, "alpha", "alpha", "beta")
	if selected := ttSelectedTUN(app); selected != "alpha" {
		test.Fatalf("TUN selection = %q, want alpha", selected)
	}
	status := ttWaitStatus(test, app, func(status configs.Status) bool {
		return status.Rules[0].Running && status.Rules[0].Tun == "utun9" && status.Rules[1].Running
	})
	if _, _, err := net.SplitHostPort(status.Rules[0].Address); err != nil || status.Rules[0].Error != "" || status.Rules[1].Tun != "" {
		test.Fatalf("status = %+v, want alpha's http listener beside TUN utun9, and no TUN on beta", status.Rules)
	}
	// tun's unroutable blocks stay off the TUN beside the no_proxy IPs, and NAT64 on it.
	want := tun.Config{
		Name:      ttTUNName(),
		Addresses: ttTUNAddresses,
		MTU:       ttTUNMTU,
		Routes:    ttTUNRoutes(ttTUNAddresses, "10.0.0.0/8", "192.0.2.7/32"),
	}
	if calls := opener.calls.Load(); calls != 1 {
		test.Fatalf("open calls = %d, want 1", calls)
	}
	if got := opener.request(0); !reflect.DeepEqual(got, want) {
		test.Fatalf("opened TUN with %+v, want %+v", got, want)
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
}

func TestSelectTUNOffRestartsWithoutDevice(test *testing.T) {
	opener := &ttTUNOpener{}
	app, _ := ttNewTUNApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}}, opener)
	ttStart(test, app)
	app.selectTUN("alpha")
	ttWaitStatus(test, app, func(status configs.Status) bool { return status.Rules[0].Running && status.Rules[0].Tun == "utun9" })
	app.selectTUN("")
	ttAssertTUNMenu(test, app, "", "alpha")
	if selected := ttSelectedTUN(app); selected != "" {
		test.Fatalf("TUN selection after Off = %q, want none", selected)
	}
	ttWaitUntil(test, "the device to close", opener.device(0).isClosed)
	ttWaitStatus(test, app, func(status configs.Status) bool {
		return status.Rules[0].Running && status.Rules[0].Tun == "" && status.Rules[0].Error == ""
	})
	if calls := opener.calls.Load(); calls != 1 {
		test.Fatalf("open calls after Off = %d, want 1", calls)
	}
}

func TestSelectTUNMovesToAnotherRule(test *testing.T) {
	opener := &ttTUNOpener{}
	app, _ := ttNewTUNApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)}}, opener)
	ttStart(test, app)
	app.selectTUN("alpha")
	ttWaitStatus(test, app, func(status configs.Status) bool { return status.Rules[0].Running && status.Rules[0].Tun == "utun9" })
	app.selectTUN("beta")
	ttAssertTUNMenu(test, app, "beta", "alpha", "beta")
	if selected := ttSelectedTUN(app); selected != "beta" {
		test.Fatalf("TUN selection = %q, want beta", selected)
	}
	ttWaitUntil(test, "alpha's device to close", opener.device(0).isClosed)
	ttWaitStatus(test, app, func(status configs.Status) bool {
		return status.Rules[0].Running && status.Rules[0].Tun == "" && status.Rules[1].Running && status.Rules[1].Tun == "utun9"
	})
	if calls, closed := opener.calls.Load(), opener.device(1).isClosed(); calls != 2 || closed {
		test.Fatalf("open calls = %d, beta's device closed = %v; want 2 and open", calls, closed)
	}
}

func TestSelectTUNOpenFailureStopsRule(test *testing.T) {
	for _, scenario := range []struct {
		name           string
		err            error
		want, unwanted string
	}{
		{name: "denied", err: fmt.Errorf("tt helper: %w", tunelevated.ErrDenied), want: i18n.TUNDenied(), unwanted: i18n.TUNUnavailable()},
		{name: "unsupported", err: errors.ErrUnsupported, want: i18n.TUNUnavailable(), unwanted: i18n.TUNDenied()},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			port, address := ttFreePort(test)
			opener := &ttTUNOpener{err: scenario.err}
			app, _ := ttNewTUNApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", port)}}, opener)
			ttStart(test, app)
			app.selectTUN("alpha")
			rule := ttWaitStatus(test, app, func(status configs.Status) bool { return status.Rules[0].Error != "" }).Rules[0]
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
			if status := app.menuSnapshot().rules[0].status; !strings.HasSuffix(status, " \u00b7 "+i18n.Stopped()) {
				test.Fatalf("menu status = %q, want it to end in %q", status, i18n.Stopped())
			}
			if selected := ttSelectedTUN(app); selected != "alpha" {
				test.Fatalf("TUN selection after the failure = %q, want alpha kept", selected)
			}
			ttAssertTUNMenu(test, app, "alpha", "alpha")
		})
	}
}

func TestSelectTUNOpenFailureRecovery(test *testing.T) {
	for _, scenario := range []struct {
		name      string
		recover   func(*App)
		selected  string
		wantCalls int32
	}{
		{name: "off", recover: func(app *App) { app.selectTUN("") }, wantCalls: 1},
		{name: "reselect", recover: func(app *App) { app.selectTUN("alpha") }, selected: "alpha", wantCalls: 2},
		{name: "reload", recover: func(app *App) { _ = app.Reload() }, selected: "alpha", wantCalls: 2},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			opener := &ttTUNOpener{err: errors.New("tt open failed")}
			app, _ := ttNewTUNApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}}, opener)
			ttStart(test, app)
			app.selectTUN("alpha")
			ttWaitStatus(test, app, func(status configs.Status) bool { return status.Rules[0].Error != "" })
			scenario.recover(app)
			if scenario.selected == "" {
				ttWaitStatus(test, app, func(status configs.Status) bool {
					return status.Rules[0].Running && status.Rules[0].Tun == "" && status.Rules[0].Error == ""
				})
			} else {
				ttWaitUntil(test, "the TUN to be opened again", func() bool { return opener.calls.Load() >= scenario.wantCalls })
				rule := ttWaitStatus(test, app, func(status configs.Status) bool { return status.Rules[0].Error != "" }).Rules[0]
				if rule.Running || rule.Attempt != 0 || !strings.HasPrefix(rule.Error, i18n.TUNUnavailable()+": ") {
					test.Fatalf("status after the retry = %+v, want stopped at attempt 0 with the TUN error", rule)
				}
			}
			time.Sleep(300 * time.Millisecond)
			if calls := opener.calls.Load(); calls != scenario.wantCalls {
				test.Fatalf("open calls = %d, want %d", calls, scenario.wantCalls)
			}
			if selected := ttSelectedTUN(app); selected != scenario.selected {
				test.Fatalf("TUN selection = %q, want %q", selected, scenario.selected)
			}
			ttAssertTUNMenu(test, app, scenario.selected, "alpha")
		})
	}
}

func TestSelectTUNWithInvalidConfigKeepsOff(test *testing.T) {
	conf := &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)}}
	opener := &ttTUNOpener{}
	app, _ := ttNewTUNApp(test, conf, opener)
	ttStart(test, app)
	if err := app.store.SaveRaw([]byte("rules: [")); err != nil {
		test.Fatal(err)
	}
	app.selectTUN("alpha")
	if selected, calls := ttSelectedTUN(app), opener.calls.Load(); selected != "" || calls != 0 {
		test.Fatalf("selecting with an invalid config: selection = %q, open calls = %d; want off and none", selected, calls)
	}
	app.updateStatus()
	ttAssertTUNMenu(test, app, "", "alpha", "beta")

	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if selected, calls, tun := ttSelectedTUN(app), opener.calls.Load(), app.Status().Rules[0].Tun; selected != "" || calls != 0 || tun != "" {
		test.Fatalf("reload after the fix: selection = %q, open calls = %d, alpha's TUN = %q; want TUN still off", selected, calls, tun)
	}
}

func TestSelectTUNWithInvalidConfigKeepsPrevious(test *testing.T) {
	conf := &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0), ttTUNRule("beta", 0)}}
	opener := &ttTUNOpener{}
	app, _ := ttNewTUNApp(test, conf, opener)
	ttStart(test, app)
	app.selectTUN("alpha")
	ttWaitStatus(test, app, func(status configs.Status) bool { return status.Rules[0].Tun == "utun9" })
	if err := app.store.SaveRaw([]byte("rules: [")); err != nil {
		test.Fatal(err)
	}
	app.selectTUN("beta")
	if selected, calls, closed := ttSelectedTUN(app), opener.calls.Load(), opener.device(0).isClosed(); selected != "alpha" || calls != 1 || closed {
		test.Fatalf("moving with an invalid config: selection = %q, open calls = %d, alpha's device closed = %v; want alpha kept open", selected, calls, closed)
	}
	app.updateStatus()
	ttAssertTUNMenu(test, app, "alpha", "alpha", "beta")

	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if selected, calls, closed := ttSelectedTUN(app), opener.calls.Load(), opener.device(0).isClosed(); selected != "alpha" || calls != 1 || closed {
		test.Fatalf("reload after the fix: selection = %q, open calls = %d, alpha's device closed = %v; want alpha kept open", selected, calls, closed)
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
			var mu sync.Mutex
			direct := 0
			previousDirect := newDirectUDP
			test.Cleanup(func() { newDirectUDP = previousDirect })
			newDirectUDP = func(capture []netip.Prefix) netflow.PacketListener {
				inner := previousDirect(capture)
				return ttListenPacket(func(ctx context.Context, network, address string) (net.PacketConn, error) {
					mu.Lock()
					direct++
					mu.Unlock()
					return inner.ListenPacket(ctx, network, address)
				})
			}
			way, associations := ttStartWaySOCKS5(test)
			rule := ttTUNRule("alpha", 0)
			if scenario.way {
				rule.Forward.Way = []bridgeconfig.Node{{LB: []string{"socks5://" + way}}}
			}
			listens := make(chan netflow.PacketListener, 1)
			previous := serveTUNDevice
			test.Cleanup(func() { serveTUNDevice = previous })
			serveTUNDevice = func(ctx context.Context, opts tunproxy.Options) error {
				listens <- opts.ListenConfig
				return previous(ctx, opts)
			}
			app, _ := ttNewTUNApp(test, &config.Config{NoProxy: config.NoProxy{List: scenario.noProxy}, Rules: []config.Rule{rule}, UDP: scenario.udp}, &ttTUNOpener{})
			ttStart(test, app)
			app.selectTUN("alpha")
			var listen netflow.PacketListener
			select {
			case listen = <-listens:
			case <-time.After(ttWait):
				test.Fatal("no TUN served")
			}
			client := &net.UDPAddr{IP: net.IPv4(198, 18, 0, 2), Port: 50000}
			conn, err := listen.ListenPacket(netflow.WithClientAddr(context.Background(), client), "udp4", ":0")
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
			for _, association := range associations.recorded() {
				carried = append(carried, len(association.sent()))
			}
			slices.Sort(carried)
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(carried, scenario.associations) || direct != scenario.direct {
				test.Fatalf("way associations carried %v destinations and %d sockets opened directly, want %v and %d", carried, direct, scenario.associations, scenario.direct)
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
		{name: "tcp", globalUDP: config.UDP{Idle: 120}, globalDNS: config.DNS{Server: "1.1.1.1:53", Idle: 30}, udpIdle: 120 * time.Second, dns: tunproxy.DNS{Server: "1.1.1.1:53", Idle: 30 * time.Second}},
		{name: "explicit tcp", globalDNS: config.DNS{Mode: config.DNSModeTCP}},
		{name: "udp", globalDNS: config.DNS{Mode: config.DNSModeUDP}, dns: tunproxy.DNS{AsUDP: true}},
		{name: "no IPv6", globalIP: config.IP{DisableIPv6: true}, noIPv6: true},
		{name: "no IPv4", globalDNS: config.DNS{Server: "[2606:4700::1111]:53"}, globalIP: config.IP{DisableIPv4: true}, dns: tunproxy.DNS{Server: "[2606:4700::1111]:53"}, noIPv4: true},
		{name: "no IPv6 with DNS as UDP", globalDNS: config.DNS{Mode: config.DNSModeUDP}, globalIP: config.IP{DisableIPv6: true}, dns: tunproxy.DNS{AsUDP: true}, noIPv6: true},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			served := make(chan tunproxy.Options, 1)
			previous := serveTUNDevice
			test.Cleanup(func() { serveTUNDevice = previous })
			serveTUNDevice = func(ctx context.Context, opts tunproxy.Options) error {
				served <- opts
				return previous(ctx, opts)
			}
			app, _ := ttNewTUNApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}, UDP: scenario.globalUDP, DNS: scenario.globalDNS, IP: scenario.globalIP}, &ttTUNOpener{})
			ttStart(test, app)
			app.selectTUN("alpha")
			select {
			case opts := <-served:
				if opts.UDPIdle != scenario.udpIdle || !reflect.DeepEqual(opts.DNS, scenario.dns) || opts.NoIPv4 != scenario.noIPv4 || opts.NoIPv6 != scenario.noIPv6 {
					test.Fatalf("TUN served with UDP idle %v, DNS %+v and no IPv4 %v, IPv6 %v, want %v, %+v, %v and %v", opts.UDPIdle, opts.DNS, opts.NoIPv4, opts.NoIPv6, scenario.udpIdle, scenario.dns, scenario.noIPv4, scenario.noIPv6)
				}
			case <-time.After(ttWait):
				test.Fatal("no TUN served")
			}
		})
	}
}

func TestSelectTUNSendsTunnelUDPOutOfTheTUNWhateverItsUDPMode(test *testing.T) {
	for _, udpMode := range []string{"", config.UDPModeDirect, config.UDPModeBlock} {
		test.Run(cmp.Or(udpMode, "absent"), func(test *testing.T) {
			var mu sync.Mutex
			direct := 0
			previousDirect := newDirectUDP
			test.Cleanup(func() { newDirectUDP = previousDirect })
			newDirectUDP = func(capture []netip.Prefix) netflow.PacketListener {
				inner := previousDirect(capture)
				return ttListenPacket(func(ctx context.Context, network, address string) (net.PacketConn, error) {
					mu.Lock()
					direct++
					mu.Unlock()
					return inner.ListenPacket(ctx, network, address)
				})
			}
			served := make(chan tunproxy.Options, 1)
			previous := serveTUNDevice
			test.Cleanup(func() { serveTUNDevice = previous })
			serveTUNDevice = func(ctx context.Context, opts tunproxy.Options) error {
				served <- opts
				return previous(ctx, opts)
			}
			app, _ := ttNewTUNApp(test, &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}, UDP: config.UDP{Mode: udpMode}}, &ttTUNOpener{})
			ttStart(test, app)
			app.selectTUN("alpha")
			var opts tunproxy.Options
			select {
			case opts = <-served:
			case <-time.After(ttWait):
				test.Fatal("no TUN served")
			}
			if opts.TunnelUDP == nil {
				test.Fatal("the TUN served without TunnelUDP")
			}
			conn, err := opts.TunnelUDP.ListenPacket(context.Background(), "udp4", ":0")
			if err != nil {
				test.Fatal(err)
			}
			conn.Close()
			mu.Lock()
			defer mu.Unlock()
			if direct != 1 {
				test.Fatalf("TunnelUDP opened %d sockets out of the TUN, want 1", direct)
			}
		})
	}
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
				served := make(chan tunproxy.Options, 1)
				previous := serveTUNDevice
				test.Cleanup(func() { serveTUNDevice = previous })
				serveTUNDevice = func(ctx context.Context, opts tunproxy.Options) error {
					served <- opts
					return previous(ctx, opts)
				}
				app, _ := ttNewTUNApp(test, &config.Config{Rules: []config.Rule{rule}, UDP: config.UDP{Mode: udpMode}, DNS: config.DNS{Mode: dnsMode}}, &ttTUNOpener{})
				ttStart(test, app)
				app.selectTUN("alpha")
				var opts tunproxy.Options
				select {
				case opts = <-served:
				case <-time.After(ttWait):
					test.Fatal("no TUN served")
				}
				ctx, cancel := context.WithCancel(context.Background())
				done := make(chan struct{})
				go func() {
					defer close(done)
					tunproxy.Handler(opts).ServeFlow(ctx, ttTyped(ttNewDNSFlow("192.0.2.1:53")))
				}()
				defer func() {
					cancel()
					<-done
				}()
				select {
				case got := <-dials:
					if want := (ttDial{network: "tcp", address: "192.0.2.1:53"}); got != want {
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
func ttSelectTUNOptions(test *testing.T, conf *config.Config) (*App, tunproxy.Options) {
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

func TestReloadKeepsSelectedTUNDevice(test *testing.T) {
	conf := &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}}
	opener := &ttTUNOpener{}
	app, _ := ttNewTUNApp(test, conf, opener)
	running := func(status configs.Status) bool { return status.Rules[0].Running && status.Rules[0].Tun == "utun9" }
	ttStart(test, app)
	app.selectTUN("alpha")
	ttWaitStatus(test, app, running)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if calls, closed := opener.calls.Load(), opener.device(0).isClosed(); calls != 1 || closed {
		test.Fatalf("unchanged reload: open calls = %d, first device closed = %v; want the device kept", calls, closed)
	}
	if selected := ttSelectedTUN(app); selected != "alpha" {
		test.Fatalf("TUN selection after an unchanged reload = %q, want alpha", selected)
	}
	ttAssertTUNMenu(test, app, "alpha", "alpha")
	conf.NoProxy.List = []string{"10.0.0.0/8"}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	ttWaitUntil(test, "a second open after the no_proxy change", func() bool { return opener.calls.Load() >= 2 })
	ttWaitUntil(test, "the first device to close", opener.device(0).isClosed)
	ttWaitStatus(test, app, running)
	if calls := opener.calls.Load(); calls != 2 {
		test.Fatalf("open calls after the no_proxy change = %d, want 2", calls)
	}
}

func TestReloadUDPDNSOrTUNOptionChangeRestartsSelectedTUN(test *testing.T) {
	conf := &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}}
	opener := &ttTUNOpener{}
	app, _ := ttNewTUNApp(test, conf, opener)
	running := func(status configs.Status) bool { return status.Rules[0].Running && status.Rules[0].Tun == "utun9" }
	ttStart(test, app)
	app.selectTUN("alpha")
	ttWaitStatus(test, app, running)
	for index, change := range []struct {
		name  string
		apply func()
	}{
		{name: "udp.mode", apply: func() { conf.UDP.Mode = config.UDPModeDirect }},
		{name: "udp.nat", apply: func() { conf.UDP.NAT = config.NATSymmetric }},
		{name: "udp.idle", apply: func() { conf.UDP.Idle = 5 }},
		{name: "dns.server", apply: func() { conf.DNS.Server = "192.0.2.53:53" }},
		{name: "dns.idle", apply: func() { conf.DNS.Idle = 5 }},
		{name: "dns.mode", apply: func() { conf.DNS = config.DNS{Mode: config.DNSModeUDP} }},
		{name: "tun.mtu", apply: func() { conf.TUN.MTU = 1400 }},
		{name: "tun.name", apply: func() { conf.TUN.Name = "tt-tun" }},
		{name: "tun.include", apply: func() { conf.TUN.Include = []string{"169.254.169.254"} }},
		{name: "tun.exclude", apply: func() { conf.TUN.Exclude = []string{"203.0.113.0/24"} }},
		{name: "tun.routes", apply: func() { conf.TUN.Routes = []string{"0.0.0.0/1", "128.0.0.0/1"} }},
		{name: "tun.strict_routes", apply: func() { conf.TUN.StrictRoutes = true }},
	} {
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
	if calls := opener.calls.Load(); calls != 13 {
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
			ttWaitStatus(test, app, func(status configs.Status) bool { return status.Rules[0].Tun == "utun9" })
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
			app.buildMenu()
			ttAssertTUNMenu(test, app, "", "beta")
			ttWaitUntil(test, "alpha's device to close", opener.device(0).isClosed)

			if err := app.store.Save(original); err != nil {
				test.Fatal(err)
			}
			if err := app.Reload(); err != nil {
				test.Fatal(err)
			}
			status := ttWaitStatus(test, app, func(status configs.Status) bool {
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
	ttWaitStatus(test, app, func(status configs.Status) bool { return status.Rules[0].Tun == "utun9" })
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

// A connected socket reaches its destination only, which is what tunproxy.Proxied takes a direct conn to be.
func TestDirectBaseConnectsUDPConns(test *testing.T) {
	conn, err := directBase.DialContext(context.Background(), "udp4", "127.0.0.1:9")
	if err != nil {
		test.Fatal(err)
	}
	defer conn.Close()
	if _, connected := conn.(*net.UDPConn); !connected {
		test.Fatalf("directBase udp conn is %T, want a connected *net.UDPConn", conn)
	}
}

func TestBypassBaseListensForPacketsThroughDirect(test *testing.T) {
	ttForceTUNSupported(test)
	socket := ttNewEchoConn()
	var networks []string
	calls := ttSeamTUNUDP(test, ttListenPacket(func(_ context.Context, network, _ string) (net.PacketConn, error) {
		networks = append(networks, network)
		return socket, nil
	}))
	capture := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	conn, err := bypassBase(capture).ListenPacket(context.Background(), "udp4", ":0")
	if err != nil || conn != socket {
		test.Fatalf("ListenPacket = %v, %v; want the socket of tunproxy.Direct's listen config", conn, err)
	}
	if len(calls.direct) != 1 || !slices.Equal(calls.direct[0], capture) {
		test.Fatalf("tunproxy.Direct calls %v, want one with %v", calls.direct, capture)
	}
	if want := []string{"udp4"}; !slices.Equal(networks, want) {
		test.Fatalf("Direct sockets %v, want %v", networks, want)
	}
}

func TestBypassBaseLeavesStreamListensAndOtherNetworksToLocalNetwork(test *testing.T) {
	ttForceTUNSupported(test)
	recorder := &ttLocalRecorder{Network: localNetwork}
	previous := localNetwork
	localNetwork = recorder
	test.Cleanup(func() { localNetwork = previous })
	base := bypassBase([]netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")})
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

func TestSelectTUNBypassDialer(test *testing.T) {
	bypassed := runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows"
	// tun's unroutable blocks, and the no_proxy list below without its hostname and its malformed CIDR.
	want := ttTUNRoutes(ttTUNAddresses, "10.0.0.0/8", "192.0.2.7/32", "2001:db8::/32", "3fff::9/128")
	target := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		io.WriteString(writer, "target")
	}))
	test.Cleanup(target.Close)
	for _, scenario := range []struct {
		name     string
		selected bool
	}{
		{name: "selected", selected: true},
		{name: "off"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			app, recorder := ttNewTUNApp(test, &config.Config{
				NoProxy: config.NoProxy{List: []string{"10.0.0.0/8", "192.0.2.7", "2001:db8::/32", "3fff::9", "example.invalid", "10.1.2.3/33"}},
				Rules:   []config.Rule{ttTUNRule("alpha", 0)},
			}, &ttTUNOpener{})
			ttStart(test, app)
			if scenario.selected {
				app.selectTUN("alpha")
			}
			status := ttWaitStatus(test, app, func(status configs.Status) bool {
				return status.Rules[0].Running && (status.Rules[0].Tun == "utun9") == scenario.selected
			})
			proxy := &url.URL{Scheme: "http", Host: status.Rules[0].Address}
			if code, err := requestThrough(test, proxy, target.URL); err != nil || code != http.StatusOK {
				test.Fatalf("request through the rule = %d, %v; want 200", code, err)
			}
			captures, dialed := recorder.recorded()
			if !scenario.selected || !bypassed {
				if len(captures) != 0 {
					test.Fatalf("newBypassDialer captures = %v, want no call on %s", captures, runtime.GOOS)
				}
				return
			}
			if len(captures) == 0 || slices.ContainsFunc(captures, func(capture []netip.Prefix) bool { return !slices.Equal(capture, want) }) {
				test.Fatalf("newBypassDialer captures = %v, want calls with %v only", captures, want)
			}
			if !slices.Contains(dialed, target.Listener.Addr().String()) {
				test.Fatalf("bypass dialer connected to %q, want the proxied target %s", dialed, target.Listener.Addr())
			}
		})
	}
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
	err      error
	calls    atomic.Int32
	mu       sync.Mutex
	requests []tun.Config
	devices  []*ttTUNDevice
}

func (opener *ttTUNOpener) open(ctx context.Context, cfg tun.Config) (*tun.Device, error) {
	opener.mu.Lock()
	opener.requests = append(opener.requests, cfg)
	opener.mu.Unlock()
	opener.calls.Add(1)
	if opener.err != nil {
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

func (recorder *ttBypassRecorder) newDialer(capture []netip.Prefix) bridge.Dialer {
	recorder.mu.Lock()
	recorder.captures = append(recorder.captures, slices.Clone(capture))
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
func ttNewTUNApp(test *testing.T, conf *config.Config, opener *ttTUNOpener) (*App, *ttBypassRecorder) {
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

// ttForceTUNSupported builds the TUN submenu for the rest of test, even where this platform cannot open a TUN.
func ttForceTUNSupported(test *testing.T) {
	previous := tunSupported
	tunSupported = true
	test.Cleanup(func() { tunSupported = previous })
}

// ttTUNRule is the http proxy rule name on 127.0.0.1:port.
func ttTUNRule(name string, port uint32) config.Rule {
	return config.Rule{Name: name, Listen: config.Listen{Host: "127.0.0.1", Port: port, Protocols: []config.Protocol{{Type: config.ProtocolHTTP}}}}
}

// ttStart reloads app, waits for every rule to run, and builds the menu a tray would show.
func ttStart(test *testing.T, app *App) configs.Status {
	test.Helper()
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	status := ttWaitStatus(test, app, func(status configs.Status) bool {
		for _, rule := range status.Rules {
			if !rule.Running {
				return false
			}
		}
		return len(status.Rules) != 0
	})
	app.buildMenu()
	return status
}

func ttSelectedTUN(app *App) string {
	app.mu.Lock()
	defer app.mu.Unlock()
	return app.tunRule
}

// ttAssertTUNMenu fails unless the TUN submenu holds exactly an item per name, with only selected checked, or Off when selected is empty.
func ttAssertTUNMenu(test *testing.T, app *App, selected string, names ...string) {
	test.Helper()
	app.mu.Lock()
	items := app.menuItems
	app.mu.Unlock()
	if items == nil || items.tunOff == nil {
		test.Fatalf("menu has no TUN Off item: %+v", items)
	}
	if checked := items.tunOff.IsChecked(); checked != (selected == "") {
		test.Fatalf("TUN Off checked = %v with %q selected", checked, selected)
	}
	got := slices.Sorted(maps.Keys(items.tun))
	if !slices.Equal(got, slices.Sorted(slices.Values(names))) {
		test.Fatalf("TUN items = %v, want %v", got, names)
	}
	for _, name := range names {
		if checked := items.tun[name].IsChecked(); checked != (name == selected) {
			test.Fatalf("TUN item %q checked = %v with %q selected", name, checked, selected)
		}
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

func ttWaitStatus(test *testing.T, app *App, ready func(configs.Status) bool) configs.Status {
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

func TestSelectTUNOpensTheConfiguredDevice(test *testing.T) {
	opener := &ttTUNOpener{}
	app, _ := ttNewTUNApp(test, &config.Config{
		NoProxy: config.NoProxy{List: []string{"10.0.0.0/8"}},
		Rules:   []config.Rule{ttTUNRule("alpha", 0)},
		TUN: config.TUN{
			Name:         "tt-tun",
			Addresses:    []string{"100.64.9.1/30"},
			MTU:          1400,
			Routes:       []string{"0.0.0.0/0"},
			Exclude:      []string{"203.0.113.0/24", "192.0.2.9"},
			Include:      []string{"169.254.169.254"},
			StrictRoutes: true,
		},
	}, opener)
	ttStart(test, app)
	app.selectTUN("alpha")
	ttWaitStatus(test, app, func(status configs.Status) bool { return status.Rules[0].Running && status.Rules[0].Tun == "utun9" })
	// The configured lists replace the defaults: 127.0.0.0/8 is routed, and 169.254.169.254 alone of 169.254.0.0/16.
	want := tun.Config{
		Name:      "tt-tun",
		Addresses: []netip.Prefix{netip.MustParsePrefix("100.64.9.1/30")},
		MTU:       1400,
		Routes: netset.PrefixesOf(netip.MustParsePrefix("0.0.0.0/0")).Difference(netset.PrefixesOf(
			netip.MustParsePrefix("203.0.113.0/24"),
			netip.MustParsePrefix("192.0.2.9/32"),
			netip.MustParsePrefix("10.0.0.0/8"),
		)).Union(netset.PrefixesOf(netip.MustParsePrefix("169.254.169.254/32"))).Prefixes(),
	}
	want.Linux.StrictRoutes = true
	if got := opener.request(0); !reflect.DeepEqual(got, want) {
		test.Fatalf("opened TUN with %+v, want %+v", got, want)
	}
}

func TestTUNConfigKeepsTheDefaultsOfUnsetSettings(test *testing.T) {
	defaults := tun.DefaultConfig()
	got := tunConfig(nil, config.TUN{})
	if got.Name != tunName() || !reflect.DeepEqual(got.Addresses, defaults.Addresses) || got.MTU != defaults.MTU ||
		!reflect.DeepEqual(got.Routes, ttTUNRoutes(defaults.Addresses)) || got.Linux.StrictRoutes {
		test.Fatalf("tunConfig without settings = %+v, want tun's defaults named %q but for the overlay networks", got, tunName())
	}
	if addresses := tunAddresses(config.TUN{Addresses: []string{"fd00::1/64"}}); !reflect.DeepEqual(addresses, []netip.Prefix{netip.MustParsePrefix("fd00::1/64")}) {
		test.Fatalf("tunAddresses = %v, want the configured one", addresses)
	}
}

func TestDefaultsAreWhatTheEntriesApply(test *testing.T) {
	device := tun.DefaultConfig()
	for _, goos := range []string{"linux", "windows", "darwin"} {
		got := defaults(goos)
		if got.UDP != (config.UDP{Idle: 60}) {
			test.Errorf("%s: udp defaults = %+v, want only the idle", goos, got.UDP)
		}
		if got.DNS != (config.DNS{Mode: config.DNSModeTCP, Idle: 10}) {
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
		want := config.TUN{
			Name: wantName, Addresses: addresses, MTU: uint32(device.MTU),
			Routes: config.DefaultTUNRoutes, Exclude: config.DefaultTUNExclude, Include: config.DefaultTUNInclude,
		}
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

// ttOverlayNetworks are the blocks of overlay networks such as Tailscale that JumpWay leaves off the TUN on top of tun's defaults.
var ttOverlayNetworks = []string{"100.64.0.0/10", "fd7a:115c:a1e0::/48"}

// ttTUNRoutes is what JumpWay routes by default for addresses, tun's default routes less the overlay networks, less the networks of bypass.
func ttTUNRoutes(addresses []netip.Prefix, bypass ...string) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, network := range slices.Concat(ttOverlayNetworks, bypass) {
		prefixes = append(prefixes, netip.MustParsePrefix(network))
	}
	return tun.DefaultRoutes(addresses).Difference(netset.PrefixesOf(prefixes...)).Prefixes()
}

func TestTUNConfigDefaultsRouteWhatTunRoutes(test *testing.T) {
	for _, addresses := range [][]string{nil, {"198.18.0.1/30"}, {"fd00::1/64"}} {
		got := tunConfig(nil, config.TUN{Addresses: addresses})
		if want := ttTUNRoutes(got.Addresses); !reflect.DeepEqual(got.Routes, want) {
			test.Errorf("tunConfig of %v routes %v, want tun's %v less the overlay networks", addresses, got.Routes, want)
		}
	}
	// Tailscale's hosts and MagicDNS stay with Tailscale's interface, and JumpWay's own sockets to them unbound.
	routes := netset.PrefixesOf(tunConfig(nil, config.TUN{}).Routes...)
	for _, addr := range []string{"100.100.100.100", "100.101.102.103", "fd7a:115c:a1e0::53"} {
		if routes.Contains(netip.MustParseAddr(addr)) {
			test.Errorf("the default TUN routes %s", addr)
		}
	}
	for _, addr := range []string{"100.63.255.255", "100.128.0.0", "fd7a:115c:a1e1::1"} {
		if !routes.Contains(netip.MustParseAddr(addr)) {
			test.Errorf("the default TUN leaves %s out", addr)
		}
	}
	// The NAT64 prefixes stay routed though no_proxy holds ::/8.
	got := netset.PrefixesOf(tunConfig([]string{"::/8"}, config.TUN{}).Routes...)
	if !got.Contains(netip.MustParseAddr("64:ff9b::808:808")) || got.Contains(netip.MustParseAddr("::1")) {
		test.Errorf("tunConfig with no_proxy ::/8 routes %v, want NAT64 and not ::1", got.Prefixes())
	}
}
