//go:build e2e && (darwin || linux || windows)

package engine

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/bridge/chain"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/tproxy/bypass"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
	"github.com/wzshiming/tun"
)

// The tests of this file turn the TUN and the TPROXY entry on, off and from one to the other on one engine, as a user does
// from the tray, and check after every step that only the entry selected captures, exactly once, and that the other left
// nothing behind: no interface, route or policy rule of a TUN, no packet filter rule of TPROXY, no socket still relayed.

// ttE2ESwitchMode is the capture entry a step leaves selected: none, the TUN or the TPROXY entry.
type ttE2ESwitchMode string

const (
	ttE2ESwitchOff    ttE2ESwitchMode = "off"
	ttE2ESwitchTUN    ttE2ESwitchMode = config.CaptureTUN
	ttE2ESwitchTPROXY ttE2ESwitchMode = config.CaptureTPROXY
)

// ttE2ETUNTable is the routing table, 0x74756e, where tun keeps the capture routes on Linux, which its policy rules look up.
const ttE2ETUNTable = "7632238"

// ttE2ESwitchGate skips unless JUMPWAY_SWITCH_E2E=1, the test runs privileged and -test.run names TestE2E, so no run ever prompts to elevate.
func ttE2ESwitchGate(t *testing.T) {
	t.Helper()
	if os.Getenv("JUMPWAY_SWITCH_E2E") != "1" {
		t.Skip("changes the host's interfaces, routes and packet filter rules; set JUMPWAY_SWITCH_E2E=1 to run")
	}
	if !ttE2EPrivileged() {
		t.Skip(ttE2ENotPrivileged)
	}
	if run := flag.Lookup("test.run"); run == nil || !strings.Contains(run.Value.String(), "TestE2E") {
		t.Skip("runs only when -test.run names the TestE2E tests")
	}
	// CreateTUN would write the interface name to the file this names.
	os.Unsetenv("WG_TUN_NAME_FILE")
}

// ttE2ESwitch is an engine whose rule e2e can carry either capture entry, the real ones, with the proxy of its way and
// what the host looked like before either ran.
type ttE2ESwitch struct {
	app    *Engine
	opener *ttE2ESwitchOpener
	proxy  *ttE2ESOCKS5
	// source is the address the host sends from to ttE2ETarget4 with no capture.
	source netip.Addr
	// tunAddresses are those of the TUN the entry opens.
	tunAddresses []netip.Prefix
}

// ttE2EStartSwitch starts an app of the rule e2e, whose way is a SOCKS5 proxy that echoes ttE2ETarget4 over TCP and the
// UDP test targets, and whose TUN takes the settings tunSettings, with no system proxy nor proxy environment, after
// checking the host holds no trace of either capture.
func ttE2EStartSwitch(t *testing.T, tunSettings config.TUN) *ttE2ESwitch {
	t.Helper()
	previousProxy := setSystemProxy
	setSystemProxy = func(string) {}
	t.Cleanup(func() { setSystemProxy = previousProxy })
	previousNoProxy, previousOnlyProxy := chain.NoProxy, chain.OnlyProxy
	chain.NoProxy, chain.OnlyProxy = nil, nil
	t.Cleanup(func() { chain.NoProxy, chain.OnlyProxy = previousNoProxy, previousOnlyProxy })

	if traces := ttE2ETUNTraces(t); len(traces) != 0 {
		t.Fatalf("the host holds traces of a TUN before the test:\n%s", strings.Join(traces, "\n"))
	}
	if traces := ttE2ETPROXYTraces(t); len(traces) != 0 {
		t.Fatalf("the host holds traces of TPROXY before the test:\n%s", strings.Join(traces, "\n"))
	}
	s := &ttE2ESwitch{source: ttE2ERouteSource(t), tunAddresses: tunAddresses(tunSettings)}
	t.Logf("the host sends to %s from %s", ttE2ETarget4, s.source)

	conf := &config.Config{Rules: []config.Rule{ttTUNRule("e2e", 0)}, TUN: tunSettings}
	noProxy := conf.NoProxy.GetList(t.TempDir())
	forward := &ttE2ESwitchForward{
		echo:   ttStartE2ETCPEcho(t),
		tun:    newBypassDialer(ttRoutes(tunConfig(noProxy, tunSettings).Routes)),
		tproxy: bypass.NewDialer(),
	}
	s.proxy = ttStartE2ESOCKS5(t, forward, ttE2EUDPTarget4, ttE2EUDPTarget4Other)
	conf.Rules[0].Forward.Way = []bridgeconfig.Node{{LB: []string{"socks5://" + s.proxy.addr}}}

	// Registered after the proxy, so the app and its captures stop before the proxy closes.
	s.app = newTestApp(t, conf)
	forward.app.Store(s.app)
	s.opener = &ttE2ESwitchOpener{}
	s.app.openTUN = s.opener.open
	s.app.runTPROXY = tproxyelevated.Run
	watchdog := time.AfterFunc(8*time.Minute, func() {
		s.app.stop()
		s.opener.closeAll()
	})
	t.Cleanup(func() { watchdog.Stop() })
	ttStart(t, s.app)
	// Runs before the app stops, so a failure shows the state the captures left.
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("on failure, status %+v; proxy saw %s", s.app.Status(), s.proxy.summary())
			ttE2ELogRoutes(t)
			ttE2ELogInterfaces(t)
			ttE2ELogPacketFilter(t)
		}
	})
	return s
}

// selectSync runs the selection of the TUN or the TPROXY entry on the actions worker, as the tray does, and returns once
// the worker applied it, whether the capture came up yet or not.
func (s *ttE2ESwitch) selectSync(mode ttE2ESwitchMode, name string) {
	_ = s.app.doSync(func() error {
		switch mode {
		case ttE2ESwitchTUN:
			s.app.selectTUN(name)
		case ttE2ESwitchTPROXY:
			s.app.selectTPROXY(name)
		}
		return nil
	})
}

// wait polls for up to 60s until rule e2e runs with only the entry of mode, failing early when a TUN failed to open or,
// unless the step is one of many selections in a row, the rule stopped with an error.
func (s *ttE2ESwitch) wait(t *testing.T, mode ttE2ESwitchMode, settling bool) api.RuleStatus {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		status := s.app.Status()
		if len(status.Rules) == 1 {
			rule := status.Rules[0]
			if rule.Running && (rule.Tun != "") == (mode == ttE2ESwitchTUN) && (rule.TProxy != "") == (mode == ttE2ESwitchTPROXY) {
				return rule
			}
			if !settling && !rule.Running && rule.Error != "" {
				t.Fatalf("waiting for the rule to run with %s, it stopped: %s", mode, rule.Error)
			}
		}
		if errs := s.opener.failures(); len(errs) != 0 {
			t.Fatalf("waiting for the rule to run with %s, openTUN failed: %v; status %+v", mode, errs, status)
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited 60s for the rule to run with %s; status %+v", mode, status)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// expect waits for the rule to run with only the entry of mode, then checks the host holds the traces of that entry
// alone and that captured TCP and UDP go through the rule exactly once each, or not at all with none.
func (s *ttE2ESwitch) expect(t *testing.T, mode ttE2ESwitchMode, settling bool) api.RuleStatus {
	t.Helper()
	rule := s.wait(t, mode, settling)
	t.Logf("rule e2e runs with %s: Tun %q, TProxy %q", mode, rule.Tun, rule.TProxy)

	if relayed := s.app.tproxyEscape.Relayed(); relayed != (mode == ttE2ESwitchTPROXY) {
		t.Errorf("with %s, the rules' own sockets go through the TPROXY capture side = %v", mode, relayed)
	}
	if tunRoutes := s.app.tunRoutes.load(); tunRoutes.IsEmpty() == (mode == ttE2ESwitchTUN) {
		t.Errorf("with %s, the bypass keeps the TUN routes %s out", mode, tunRoutes)
	}
	if mode == ttE2ESwitchTUN {
		if open := s.opener.running(); len(open) != 1 || open[0].Interface != rule.Tun {
			t.Errorf("with %s on %s, the open TUNs are %v, want that one alone", mode, rule.Tun, ttE2EInterfaces(open))
		}
	}

	// A capture that is gone takes its traces with it, its interface may take a moment more.
	ttE2EEventually(t, 15*time.Second, fmt.Sprintf("the host to hold the traces of %s alone", mode), func() []string {
		var problems []string
		for _, dev := range s.opener.all() {
			if mode == ttE2ESwitchTUN && dev.Interface == rule.Tun {
				if _, err := net.InterfaceByName(dev.Interface); err != nil {
					problems = append(problems, fmt.Sprintf("the TUN %s of the rule: %v", dev.Interface, err))
				}
				continue
			}
			if _, err := net.InterfaceByName(dev.Interface); err == nil {
				problems = append(problems, fmt.Sprintf("the closed TUN %s still exists", dev.Interface))
			}
		}
		source := ttE2ERouteSource(t)
		switch inTUN := slices.ContainsFunc(s.tunAddresses, func(p netip.Prefix) bool { return p.Contains(source) }); {
		case mode == ttE2ESwitchTUN && !inTUN:
			problems = append(problems, fmt.Sprintf("the host sends to %s from %s, not from the TUN's %v", ttE2ETarget4, source, s.tunAddresses))
		case mode != ttE2ESwitchTUN && source != s.source:
			problems = append(problems, fmt.Sprintf("the host sends to %s from %s, want %s as before any capture", ttE2ETarget4, source, s.source))
		}
		tunTraces, tproxyTraces := ttE2ETUNTraces(t), ttE2ETPROXYTraces(t)
		if mode != ttE2ESwitchTUN && len(tunTraces) != 0 {
			problems = append(problems, "TUN policy rules left:\n"+strings.Join(tunTraces, "\n"))
		}
		if mode == ttE2ESwitchTUN && runtime.GOOS == "linux" && len(tunTraces) == 0 {
			problems = append(problems, "no TUN policy rules")
		}
		if mode != ttE2ESwitchTPROXY && len(tproxyTraces) != 0 {
			problems = append(problems, "TPROXY packet filter rules left:\n"+strings.Join(tproxyTraces, "\n"))
		}
		if mode == ttE2ESwitchTPROXY && runtime.GOOS != "windows" && len(tproxyTraces) == 0 {
			problems = append(problems, "no TPROXY packet filter rules")
		}
		return problems
	})
	if t.Failed() {
		t.FailNow()
	}

	payload := fmt.Sprintf("%s-%d", mode, time.Now().UnixNano())
	if mode == ttE2ESwitchOff {
		before4, beforeUDP := s.proxy.connectsTo(ttE2ETarget4), s.proxy.count(ttE2EUDPTarget4)
		ttE2EDialAndDrop("tcp", ttE2ETarget4, 2*time.Second)
		ttE2EUDPSendAndDrop("udp4", ttE2EUDPTarget4, 2*time.Second)
		if after4, afterUDP := s.proxy.connectsTo(ttE2ETarget4), s.proxy.count(ttE2EUDPTarget4); after4 != before4 || afterUDP != beforeUDP {
			t.Fatalf("with no capture, the proxy's CONNECTs to %s went %d -> %d and datagrams to %s %d -> %d, want both unchanged; proxy saw %s",
				ttE2ETarget4, before4, after4, ttE2EUDPTarget4, beforeUDP, afterUDP, s.proxy.summary())
		}
		return rule
	}
	ttE2ESwitchEcho(t, s.proxy, payload)
	ttE2EUDPEchoViaProxy(t, s.proxy, ttE2EListenUDP(t, "udp4"), ttE2EUDPTarget4, "udp-"+payload)
	return rule
}

// ttE2ESwitchEcho dials ttE2ETarget4 plainly, echoes payload and checks the proxy got exactly one CONNECT for each dial that
// reached it: a flow captured twice, by a TUN and by TPROXY, or by a capture of before, would show as more.
func ttE2ESwitchEcho(t *testing.T, proxy *ttE2ESOCKS5, payload string) {
	t.Helper()
	before := proxy.connectsTo(ttE2ETarget4)
	var conn net.Conn
	attempts := 0
	deadline := time.Now().Add(10 * time.Second)
	for {
		attempts++
		c, err := net.DialTimeout("tcp", ttE2ETarget4, 5*time.Second)
		if err == nil {
			conn = c
			break
		}
		t.Logf("dial %s: %v", ttE2ETarget4, err)
		if time.Now().After(deadline) {
			t.Fatalf("dial %s through the capture: %v; proxy saw %s", ttE2ETarget4, err, proxy.summary())
		}
		time.Sleep(500 * time.Millisecond)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(conn, payload); err != nil {
		t.Fatalf("write to %s: %v", ttE2ETarget4, err)
	}
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, got); err != nil {
		t.Fatalf("read the echo from %s: %v; proxy saw %s", ttE2ETarget4, err, proxy.summary())
	}
	if string(got) != payload {
		t.Fatalf("echo from %s = %q, want %q", ttE2ETarget4, got, payload)
	}
	if n := proxy.connectsTo(ttE2ETarget4) - before; n < 1 || (attempts == 1 && n != 1) || n > attempts {
		t.Fatalf("proxy CONNECTs to %s = %d after %d dial attempts, want exactly one per reaching dial; proxy saw %s", ttE2ETarget4, n, attempts, proxy.summary())
	}
}

func TestE2ETraySwitchTUNAndTPROXY(t *testing.T) {
	ttE2ESwitchGate(t)
	s := ttE2EStartSwitch(t, config.TUN{})

	t.Run("S1 nothing captures before a selection", func(t *testing.T) {
		s.expect(t, ttE2ESwitchOff, false)
	})

	var first api.RuleStatus
	t.Run("S2 the TUN entry on", func(t *testing.T) {
		s.selectSync(ttE2ESwitchTUN, "e2e")
		first = s.expect(t, ttE2ESwitchTUN, false)
	})

	t.Run("S3 selecting it again opens no second TUN", func(t *testing.T) {
		opened := len(s.opener.all())
		s.selectSync(ttE2ESwitchTUN, "e2e")
		if rule := s.expect(t, ttE2ESwitchTUN, false); rule.Tun != first.Tun {
			t.Errorf("the TUN went %s -> %s, want it kept", first.Tun, rule.Tun)
		}
		if n := len(s.opener.all()); n != opened {
			t.Errorf("TUNs opened went %d -> %d, want it unchanged", opened, n)
		}
	})

	t.Run("S4 from the TUN to the TPROXY entry", func(t *testing.T) {
		s.selectSync(ttE2ESwitchTPROXY, "e2e")
		s.expect(t, ttE2ESwitchTPROXY, false)
	})

	t.Run("S5 turning the TUN entry off leaves TPROXY on", func(t *testing.T) {
		s.selectSync(ttE2ESwitchTUN, "")
		s.expect(t, ttE2ESwitchTPROXY, false)
	})

	t.Run("S6 from the TPROXY to the TUN entry", func(t *testing.T) {
		s.selectSync(ttE2ESwitchTUN, "e2e")
		s.expect(t, ttE2ESwitchTUN, false)
	})

	t.Run("S7 turning the TPROXY entry off leaves the TUN on", func(t *testing.T) {
		s.selectSync(ttE2ESwitchTPROXY, "")
		s.expect(t, ttE2ESwitchTUN, false)
	})

	t.Run("S8 the TUN entry off", func(t *testing.T) {
		s.selectSync(ttE2ESwitchTUN, "")
		s.expect(t, ttE2ESwitchOff, false)
	})

	t.Run("S9 the TPROXY entry on and off", func(t *testing.T) {
		s.selectSync(ttE2ESwitchTPROXY, "e2e")
		s.expect(t, ttE2ESwitchTPROXY, false)
		s.selectSync(ttE2ESwitchTPROXY, "")
		s.expect(t, ttE2ESwitchOff, false)
	})

	t.Run("S10 the TUN entry on again after off", func(t *testing.T) {
		s.selectSync(ttE2ESwitchTUN, "e2e")
		s.expect(t, ttE2ESwitchTUN, false)
	})

	// Each selection is applied as soon as the one before it is, whether its capture came up or is still coming up.
	for i, steps := range [][]ttE2ESwitchStep{
		{{ttE2ESwitchTPROXY, "e2e"}, {ttE2ESwitchTUN, "e2e"}, {ttE2ESwitchTPROXY, "e2e"}, {ttE2ESwitchTUN, "e2e"}, {ttE2ESwitchTPROXY, "e2e"}},
		{{ttE2ESwitchTUN, ""}, {ttE2ESwitchTUN, "e2e"}, {ttE2ESwitchTPROXY, ""}, {ttE2ESwitchTPROXY, "e2e"}, {ttE2ESwitchTUN, "e2e"}},
		{{ttE2ESwitchTPROXY, "e2e"}, {ttE2ESwitchTPROXY, ""}, {ttE2ESwitchTUN, "e2e"}, {ttE2ESwitchTUN, ""}},
	} {
		want := ttE2ESwitchSettled(steps)
		t.Run(fmt.Sprintf("S11.%d selections in a row %v settle on %s", i+1, steps, want), func(t *testing.T) {
			for _, step := range steps {
				s.selectSync(step.mode, step.name)
			}
			s.expect(t, want, true)
		})
	}

	t.Run("S12 quitting while TPROXY runs restores the host", func(t *testing.T) {
		s.selectSync(ttE2ESwitchTPROXY, "e2e")
		s.expect(t, ttE2ESwitchTPROXY, false)
		s.app.stop()
		s.app.wg.Wait()
		ttE2ERequireRestored(t, s)
	})
}

func TestE2ETraySwitchQuitMidSwitch(t *testing.T) {
	ttE2ESwitchGate(t)
	s := ttE2EStartSwitch(t, config.TUN{})
	s.selectSync(ttE2ESwitchTUN, "e2e")
	s.expect(t, ttE2ESwitchTUN, false)
	// The TUN is closing and the TPROXY capture coming up when the app stops.
	s.selectSync(ttE2ESwitchTPROXY, "e2e")
	s.app.stop()
	s.app.wg.Wait()
	ttE2ERequireRestored(t, s)
}

// ttE2ERequireRestored fails unless the host holds no trace of either capture once the app stopped: no TUN interface,
// policy rule nor route, no packet filter rule of TPROXY, and no socket relayed.
func ttE2ERequireRestored(t *testing.T, s *ttE2ESwitch) {
	t.Helper()
	if s.app.tproxyEscape.Relayed() {
		t.Error("the app stopped, but the rules' sockets still go through the TPROXY capture side")
	}
	if open := s.opener.running(); len(open) != 0 {
		t.Errorf("the app stopped, but the TUNs %v are still open", ttE2EInterfaces(open))
	}
	ttE2EEventually(t, 15*time.Second, "the host to be restored", func() []string {
		var problems []string
		for _, dev := range s.opener.all() {
			if _, err := net.InterfaceByName(dev.Interface); err == nil {
				problems = append(problems, fmt.Sprintf("the TUN %s still exists", dev.Interface))
			}
		}
		if source := ttE2ERouteSource(t); source != s.source {
			problems = append(problems, fmt.Sprintf("the host sends to %s from %s, want %s as before", ttE2ETarget4, source, s.source))
		}
		if traces := ttE2ETUNTraces(t); len(traces) != 0 {
			problems = append(problems, "TUN policy rules left:\n"+strings.Join(traces, "\n"))
		}
		if traces := ttE2ETPROXYTraces(t); len(traces) != 0 {
			problems = append(problems, "TPROXY packet filter rules left:\n"+strings.Join(traces, "\n"))
		}
		return problems
	})
	before := s.proxy.connectsTo(ttE2ETarget4)
	ttE2EDialAndDrop("tcp", ttE2ETarget4, 2*time.Second)
	if after := s.proxy.connectsTo(ttE2ETarget4); after != before {
		t.Errorf("the app stopped, but the proxy's CONNECTs to %s went %d -> %d", ttE2ETarget4, before, after)
	}
}

// ttE2ESwitchStep is one selection: the entry of mode served from the rule name, or turned off for an empty name.
type ttE2ESwitchStep struct {
	mode ttE2ESwitchMode
	name string
}

func (s ttE2ESwitchStep) String() string {
	if s.name == "" {
		return string(s.mode) + " off"
	}
	return string(s.mode) + " on"
}

// ttE2ESwitchSettled is the entry the selections leave on: turning an entry off leaves the other alone.
func ttE2ESwitchSettled(steps []ttE2ESwitchStep) ttE2ESwitchMode {
	mode := ttE2ESwitchOff
	for _, step := range steps {
		switch {
		case step.name != "":
			mode = step.mode
		case mode == step.mode:
			mode = ttE2ESwitchOff
		}
	}
	return mode
}

// ttE2EEventually polls check for up to timeout until it reports no problems, and fails the test with the last ones otherwise.
func ttE2EEventually(t *testing.T, timeout time.Duration, what string, check func() []string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		problems := check()
		if len(problems) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Errorf("waited %s for %s:\n%s", timeout, what, strings.Join(problems, "\n"))
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// ttE2ERouteSource is the address the host sends from to ttE2ETarget4, as the routes it holds now choose it.
func ttE2ERouteSource(t *testing.T) netip.Addr {
	t.Helper()
	conn, err := net.Dial("udp4", ttE2ETarget4)
	if err != nil {
		t.Fatalf("route to %s: %v", ttE2ETarget4, err)
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
}

// ttE2ETUNTraces returns what a TUN leaves in the host's configuration apart from its interface and routes, which go with
// it: on Linux the policy rules that send traffic to its table.
func ttE2ETUNTraces(t *testing.T) []string {
	t.Helper()
	if runtime.GOOS != "linux" {
		return nil
	}
	var traces []string
	for _, family := range []string{"-4", "-6"} {
		traces = append(traces, ttE2EMatchingLines(exec.Command("ip", family, "rule", "show"), "lookup "+ttE2ETUNTable)...)
	}
	return traces
}

// ttE2ETPROXYTraces returns the rules TPROXY installs in the host's packet filter; Windows keeps none.
func ttE2ETPROXYTraces(t *testing.T) []string {
	t.Helper()
	var traces []string
	switch runtime.GOOS {
	case "darwin":
		// The anchors of each family hold the rules of TPROXY, the main ruleset the hooks of the anchors.
		for _, anchor := range []string{"tproxy", "tproxy6"} {
			for _, args := range [][]string{{"-a", anchor, "-s", "rules"}, {"-a", anchor, "-s", "nat"}, {"-a", anchor + "-inbound", "-s", "rules"}} {
				traces = append(traces, ttE2EMatchingLines(exec.Command("pfctl", args...), "route-to", "rdr", "nat on", "if-bound", "pass in")...)
			}
		}
		for _, args := range [][]string{{"-s", "rules"}, {"-s", "nat"}} {
			traces = append(traces, ttE2EMatchingLines(exec.Command("pfctl", args...), `"tproxy"`, `"tproxy-inbound"`, `"tproxy6"`, `"tproxy6-inbound"`)...)
		}
	case "linux":
		for _, command := range []string{"iptables", "ip6tables"} {
			if _, err := exec.LookPath(command); err != nil {
				continue
			}
			// SNET is the chain of the versions before; the filter rules that reject what a rule refuses carry the comment.
			traces = append(traces, ttE2EMatchingLines(exec.Command(command, "-t", "nat", "-S"), "TPROXY_OUTPUT", "SNET")...)
			traces = append(traces, ttE2EMatchingLines(exec.Command(command, "-t", "filter", "-S", "OUTPUT"), "--comment tproxy")...)
		}
		if _, err := exec.LookPath("nft"); err == nil {
			for _, family := range []string{"ip", "ip6"} {
				traces = append(traces, ttE2EMatchingLines(exec.Command("nft", "list", "table", family, "tproxy_nat"), "redirect", "return")...)
			}
		}
	}
	return traces
}

// ttE2EMatchingLines returns the lines of the command's output that contain one of the markers; a command that fails,
// as pfctl does for an anchor that does not exist, gives none.
func ttE2EMatchingLines(cmd *exec.Cmd, markers ...string) []string {
	out, _ := cmd.Output()
	var lines []string
	for line := range strings.SplitSeq(string(out), "\n") {
		if slices.ContainsFunc(markers, func(marker string) bool { return strings.Contains(line, marker) }) {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	return lines
}

// ttE2ELogPacketFilter logs the host's packet filter and policy rules.
func ttE2ELogPacketFilter(t *testing.T) {
	t.Helper()
	var commands [][]string
	switch runtime.GOOS {
	case "linux":
		commands = [][]string{{"ip", "rule"}, {"ip", "-6", "rule"}, {"iptables-save"}, {"nft", "list", "ruleset"}}
	case "darwin":
		commands = [][]string{{"pfctl", "-s", "all"}}
	default:
		return
	}
	for _, args := range commands {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		out, err := exec.CommandContext(ctx, args[0], args[1:]...).CombinedOutput()
		cancel()
		t.Logf("%s (err %v):\n%s", strings.Join(args, " "), err, out)
	}
}

// ttE2ESwitchOpener is the real tun.Open, recording every device it opened and every failure not caused by the end of
// its ctx: a TUN still coming up when the selection moves on is cancelled, which is no failure.
type ttE2ESwitchOpener struct {
	mu      sync.Mutex
	devices []*ttE2ESwitchDevice
	errs    []error
}

// ttE2ESwitchDevice is an opened TUN and whether it was closed since.
type ttE2ESwitchDevice struct {
	*tun.Device
	closed atomic.Bool
}

func (o *ttE2ESwitchOpener) open(ctx context.Context, cfg tun.Config) (*tun.Device, error) {
	dev, err := tun.Open(ctx, cfg)
	o.mu.Lock()
	defer o.mu.Unlock()
	if err != nil {
		if ctx.Err() == nil && !errors.Is(err, context.Canceled) {
			o.errs = append(o.errs, err)
		}
		return nil, err
	}
	recorded := &ttE2ESwitchDevice{Device: dev}
	o.devices = append(o.devices, recorded)
	// The capture closes the device once its ctx ends; tun.Device has no other way to tell.
	go func() {
		<-ctx.Done()
		recorded.closed.Store(true)
	}()
	return dev, nil
}

// all returns every TUN opened so far.
func (o *ttE2ESwitchOpener) all() []*ttE2ESwitchDevice {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.devices)
}

// running returns the TUNs whose capture still runs.
func (o *ttE2ESwitchOpener) running() []*ttE2ESwitchDevice {
	return slices.DeleteFunc(o.all(), func(dev *ttE2ESwitchDevice) bool { return dev.closed.Load() })
}

func (o *ttE2ESwitchOpener) failures() []error {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.errs)
}

func (o *ttE2ESwitchOpener) closeAll() {
	for _, dev := range o.all() {
		dev.Close()
	}
}

func ttE2EInterfaces(devices []*ttE2ESwitchDevice) []string {
	names := make([]string, 0, len(devices))
	for _, dev := range devices {
		names = append(names, dev.Interface)
	}
	return names
}

// ttE2ESwitchForward is what the test proxy dials: ttE2ETarget4 is the loopback TCP echo server, which neither capture
// takes, and anything else of the runner leaves out of whichever capture runs.
type ttE2ESwitchForward struct {
	echo   string
	tun    ttE2EDialer
	tproxy ttE2EDialer
	app    atomic.Pointer[Engine]
}

func (f *ttE2ESwitchForward) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if address == ttE2ETarget4 {
		var d net.Dialer
		return d.DialContext(ctx, network, f.echo)
	}
	if app := f.app.Load(); app != nil && app.tproxyEscape.Relayed() {
		return f.tproxy.DialContext(ctx, network, address)
	}
	return f.tun.DialContext(ctx, network, address)
}

// ttStartE2ETCPEcho starts a loopback TCP server that echoes what each connection sends, and returns its address.
func ttStartE2ETCPEcho(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen on 127.0.0.1: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				io.Copy(conn, conn)
			}()
		}
	}()
	return ln.Addr().String()
}

// connectsTo is how many CONNECTs the proxy got for address.
func (p *ttE2ESOCKS5) connectsTo(address string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, got := range p.connects {
		if got == address {
			n++
		}
	}
	return n
}

// TestE2ETraySwitchMixedStack switches between the TUN entry, whose TCP the system's TCP terminates, and the TPROXY entry.
func TestE2ETraySwitchMixedStack(t *testing.T) {
	ttE2ESwitchGate(t)
	s := ttE2EStartSwitch(t, config.TUN{Stack: config.TUNStackMixed})

	t.Run("M1 the TUN entry on with the mixed stack", func(t *testing.T) {
		s.selectSync(ttE2ESwitchTUN, "e2e")
		s.expect(t, ttE2ESwitchTUN, false)
	})
	t.Run("M2 from the TUN to the TPROXY entry", func(t *testing.T) {
		s.selectSync(ttE2ESwitchTPROXY, "e2e")
		s.expect(t, ttE2ESwitchTPROXY, false)
	})
	t.Run("M3 from the TPROXY to the TUN entry", func(t *testing.T) {
		s.selectSync(ttE2ESwitchTUN, "e2e")
		s.expect(t, ttE2ESwitchTUN, false)
	})
	t.Run("M4 the TUN entry off", func(t *testing.T) {
		s.selectSync(ttE2ESwitchTUN, "")
		s.expect(t, ttE2ESwitchOff, false)
	})
	t.Run("M5 quitting while the TUN runs restores the host", func(t *testing.T) {
		s.selectSync(ttE2ESwitchTUN, "e2e")
		s.expect(t, ttE2ESwitchTUN, false)
		s.app.stop()
		s.app.wg.Wait()
		ttE2ERequireRestored(t, s)
	})
}
