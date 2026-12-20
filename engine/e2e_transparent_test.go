//go:build e2e && (darwin || linux || windows)

package engine

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/bridge/chain"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/tunproxy"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
)

// ttE2ERefusingDialer refuses every dial: the proxy of the test counts the CONNECTs of the rule, and reaches nothing.
type ttE2ERefusingDialer struct{}

func (ttE2ERefusingDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	return nil, errors.New("the test proxy reaches nothing over TCP")
}

// ttE2ELogPacketFilter logs the rules and the counters of the packet filter, and its states of hosts, which tell
// whether the TPROXY capture took the traffic of the test.
func ttE2ELogPacketFilter(t *testing.T, hosts ...string) {
	t.Helper()
	var commands [][]string
	switch runtime.GOOS {
	case "darwin":
		commands = [][]string{
			{"pfctl", "-a", "tproxy", "-v", "-s", "rules"},
			{"pfctl", "-a", "tproxy", "-v", "-s", "nat"},
			{"pfctl", "-a", "tproxy6", "-v", "-s", "rules"},
			{"pfctl", "-a", "tproxy6", "-v", "-s", "nat"},
			{"pfctl", "-s", "states"},
		}
	case "linux":
		commands = [][]string{
			{"iptables", "-t", "nat", "-L", "-v", "-n"},
			{"ip6tables", "-t", "nat", "-L", "-v", "-n"},
			{"ip6tables", "-t", "mangle", "-L", "-v", "-n"},
		}
	default:
		return
	}
	for _, args := range commands {
		out, err := exec.Command(args[0], args[1:]...).CombinedOutput()
		text := string(out)
		if args[len(args)-1] == "states" {
			var lines []string
			for line := range strings.SplitSeq(text, "\n") {
				for _, host := range hosts {
					if strings.Contains(line, host) {
						lines = append(lines, line)
						break
					}
				}
			}
			text = strings.Join(lines, "\n")
		}
		t.Logf("%s (err %v):\n%s", strings.Join(args, " "), err, text)
	}
}

// TestE2ETransparentAutoThroughRule runs the transparent proxy with the preset auto on one rule: the TUN carries
// what the system routes into it, and the TPROXY capture what leaves past it, both through the rule, neither capturing the sockets of JumpWay. The TUN has
// an IPv4 address alone, and routes IPv4 alone, so that it runs where IPv6 is missing too.
func TestE2ETransparentAutoThroughRule(t *testing.T) {
	ttE2EGate(t)
	if os.Getenv("JUMPWAY_TPROXY_E2E") != "1" {
		t.Skip("changes the host's packet filter rules as well; set JUMPWAY_TPROXY_E2E=1 to run")
	}
	previousProxy := setSystemProxy
	setSystemProxy = func(systemProxyWant) {}
	t.Cleanup(func() { setSystemProxy = previousProxy })
	previousNoProxy, previousOnlyProxy := chain.NoProxy, chain.OnlyProxy
	chain.NoProxy, chain.OnlyProxy = nil, nil
	t.Cleanup(func() { chain.NoProxy, chain.OnlyProxy = previousNoProxy, previousOnlyProxy })

	proxy := ttStartE2ESOCKS5(t, ttE2ERefusingDialer{}, ttE2EUDPTarget4, ttE2EUDPTarget4Other)
	conf := &config.Config{
		Rules:   []config.Rule{ttTUNRule("e2e", 0)},
		TUN:     config.TUN{Addresses: []string{"198.18.0.1/30"}},
		Capture: config.Capture{Mode: config.CaptureAuto},
	}
	conf.Rules[0].Forward.Way = []bridgeconfig.Node{{LB: []string{"socks5://" + proxy.addr}}}
	ttE2EVariant(t, conf)

	// Registered after the proxy, so the app and its captures stop before the proxy closes.
	app := newTestApp(t, conf)
	opener := &ttE2EOpener{}
	app.openTUN = opener.open
	app.runTPROXY = func(ctx context.Context, args []string, out io.Writer, _ tproxyelevated.RunFunc) error {
		return tproxyelevated.Run(ctx, nil, args, out, tunproxy.RunRelay)
	}
	watchdog := time.AfterFunc(3*time.Minute, func() {
		app.stop()
		opener.closeAll()
	})
	t.Cleanup(func() { watchdog.Stop() })
	ttStart(t, app)
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("on failure, proxy saw %s", proxy.summary())
			ttE2ELogRoutes(t)
			ttE2ELogPacketFilter(t, "1.1.1.1")
		}
	})

	app.selectTransparentProxy("e2e")
	status := ttE2EWaitStatus(t, app, opener, "the rule to run with the TUN and the TPROXY capture", func(rule api.RuleStatus) bool {
		return rule.Running && rule.Tun != "" && rule.TProxy != ""
	})
	t.Logf("TUN %s and TPROXY %s serve rule e2e", status.Tun, status.TProxy)
	if !app.tproxyEscape.Relayed() {
		t.Fatal("both entries are up but the rules' own sockets do not go through the capture side")
	}

	// Whatever entry carries it, the TCP goes through the rule: what the packet filter lets through is captured by the TUN,
	// never let out past the proxies.
	t.Run("A1 tcp4 through the rule", func(t *testing.T) {
		before := ttE2EConnects(proxy, ttE2ETarget4)
		ttE2EDialAndDrop("tcp", ttE2ETarget4, 3*time.Second)
		deadline := time.Now().Add(10 * time.Second)
		for ttE2EConnects(proxy, ttE2ETarget4) == before {
			if time.Now().After(deadline) {
				t.Fatalf("no CONNECT to %s through the rule; proxy saw %s", ttE2ETarget4, proxy.summary())
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	t.Run("A2 udp4 through one association, full cone", func(t *testing.T) {
		conn := ttE2EListenUDP(t, "udp4")
		ttE2EUDPEchoViaProxy(t, proxy, conn, ttE2EUDPTarget4, "udp-auto-v4")
		ttE2EUDPEchoViaProxy(t, proxy, conn, ttE2EUDPTarget4Other, "udp-auto-v4-other")
		first, other := proxy.associationsOf(ttE2EUDPTarget4), proxy.associationsOf(ttE2EUDPTarget4Other)
		if len(first) != 1 || !slices.Equal(first, other) {
			t.Fatalf("associations carrying %s = %v and %s = %v, want the same single one; proxy saw %s", ttE2EUDPTarget4, first, ttE2EUDPTarget4Other, other, proxy.summary())
		}
	})

	app.selectTransparentProxy("")
	ttE2EWaitStatus(t, app, opener, "the rule to run without either capture", func(rule api.RuleStatus) bool {
		return rule.Running && rule.Tun == "" && rule.TProxy == ""
	})
	t.Run("A3 no capture after turning it off", func(t *testing.T) {
		before := ttE2EConnects(proxy, ttE2ETarget4)
		ttE2EDialAndDrop("tcp", ttE2ETarget4, 2*time.Second)
		before4 := proxy.count(ttE2EUDPTarget4)
		ttE2EUDPSendAndDrop("udp4", ttE2EUDPTarget4, 2*time.Second)
		if ttE2EConnects(proxy, ttE2ETarget4) != before || proxy.count(ttE2EUDPTarget4) != before4 {
			t.Fatalf("traffic still went through the rule once the transparent proxy is off; proxy saw %s", proxy.summary())
		}
	})
}
