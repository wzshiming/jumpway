//go:build e2e && (darwin || linux || windows)

package engine

import (
	"context"
	"errors"
	"flag"
	"io"
	"net"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/bridge/chain"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/tproxy/bypass"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
)

// ttE2ETPROXYGate skips unless JUMPWAY_TPROXY_E2E=1, the test runs privileged and -test.run names TestE2E, so no run ever prompts to elevate.
func ttE2ETPROXYGate(t *testing.T) {
	t.Helper()
	if os.Getenv("JUMPWAY_TPROXY_E2E") != "1" {
		t.Skip("changes the host's packet filter rules; set JUMPWAY_TPROXY_E2E=1 to run")
	}
	if !ttE2EPrivileged() {
		t.Skip("needs root or an elevated process, so the TPROXY capture runs in this process with no prompt")
	}
	if run := flag.Lookup("test.run"); run == nil || !strings.Contains(run.Value.String(), "TestE2E") {
		t.Skip("runs only when -test.run names the TestE2E tests")
	}
}

// ttE2ETPROXYApp starts an app of conf, with no system proxy nor proxy environment, whose TPROXY entry runs the real capture: in this process, as it is privileged.
func ttE2ETPROXYApp(t *testing.T, conf *config.Config) *Engine {
	t.Helper()
	previousProxy := setSystemProxy
	setSystemProxy = func(systemProxyWant) {}
	t.Cleanup(func() { setSystemProxy = previousProxy })
	previousNoProxy, previousOnlyProxy := chain.NoProxy, chain.OnlyProxy
	chain.NoProxy, chain.OnlyProxy = nil, nil
	t.Cleanup(func() { chain.NoProxy, chain.OnlyProxy = previousNoProxy, previousOnlyProxy })

	app := newTestApp(t, conf)
	app.runTPROXY = func(ctx context.Context, args []string, out io.Writer, run tproxyelevated.RunFunc) error {
		return tproxyelevated.Run(ctx, nil, args, out, run)
	}
	// Stopping the app ends the capture, which removes its rules.
	watchdog := time.AfterFunc(3*time.Minute, app.stop)
	t.Cleanup(func() { watchdog.Stop() })
	ttStart(t, app)
	// Runs before the app stops, so a failure shows the state the capture left.
	t.Cleanup(func() {
		if t.Failed() {
			ttE2ELogRoutes(t)
		}
	})
	return app
}

// ttE2EWaitTPROXY polls for up to 60s until the e2e rule's status satisfies ready, failing early once the rule stopped with an error.
func ttE2EWaitTPROXY(t *testing.T, app *Engine, what string, ready func(api.RuleStatus) bool) api.RuleStatus {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		status := app.Status()
		if len(status.Rules) == 1 {
			rule := status.Rules[0]
			if ready(rule) {
				return rule
			}
			if !rule.Running && rule.Error != "" {
				t.Fatalf("waiting for %s, the rule stopped: %s", what, rule.Error)
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited 60s for %s; status %+v", what, status)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// ttE2ESelectTPROXY selects the TPROXY entry on rule e2e and waits for its capture, whose first hops then go through its capture side.
func ttE2ESelectTPROXY(t *testing.T, app *Engine) {
	t.Helper()
	app.selectTPROXY("e2e")
	status := ttE2EWaitTPROXY(t, app, "the rule to run with TPROXY", func(rule api.RuleStatus) bool {
		return rule.Running && rule.TProxy != ""
	})
	if !app.tproxyEscape.Relayed() {
		t.Fatal("TPROXY is up but the rules' own sockets do not go through its capture side")
	}
	t.Logf("TPROXY %s serves rule e2e", status.TProxy)
}

// ttE2EDeselectTPROXY turns the TPROXY entry off and waits for the rule to run without it.
func ttE2EDeselectTPROXY(t *testing.T, app *Engine) {
	t.Helper()
	app.selectTPROXY("")
	ttE2EWaitTPROXY(t, app, "the rule to run without TPROXY", func(rule api.RuleStatus) bool {
		return rule.Running && rule.TProxy == ""
	})
	if app.tproxyEscape.Relayed() {
		t.Fatal("TPROXY is off but the rules' own sockets still go through its capture side")
	}
}

func TestE2ETrayTPROXYCaptureThroughRule(t *testing.T) {
	ttE2ETPROXYGate(t)
	// Other captured TCP of the runner is forwarded on out of the capture, so only the test target echoes.
	hop := ttStartE2EHop(t, bypass.NewDialer(), ttE2ETarget4)
	conf := &config.Config{Rules: []config.Rule{ttTUNRule("e2e", 0)}}
	conf.Rules[0].Forward.Way = []bridgeconfig.Node{{LB: []string{"http://" + hop.addr}}}
	// Registered after the hop, so the app and its capture stop before the hop closes.
	app := ttE2ETPROXYApp(t, conf)

	t.Run("P1 no capture before selection", func(t *testing.T) {
		ttE2EDialAndDrop("tcp", ttE2ETarget4, 2*time.Second)
		if n := hop.count(ttE2ETarget4); n != 0 {
			t.Fatalf("hop CONNECTs to %s before selecting TPROXY = %d, want 0", ttE2ETarget4, n)
		}
	})

	ttE2ESelectTPROXY(t, app)

	t.Run("P2 tcp4 through the rule", func(t *testing.T) {
		ttE2EEchoViaHop(t, hop, ttE2ETarget4, "ping-tproxy-v4")
	})
	t.Run("P2 the rule counts the captured flows", func(t *testing.T) {
		deadline := time.Now().Add(10 * time.Second)
		for {
			stats := app.metrics.Snapshot().Rules[0].Stats
			if stats.Total >= 1 && stats.Up > 0 && stats.Down > 0 {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("rule e2e's own stats after the echo = %+v, want a total of at least 1 and bytes both ways", stats)
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	t.Run("P3 bypass dialer escapes the capture", func(t *testing.T) {
		before := hop.count(ttE2ETarget4)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		conn, err := bypass.NewDialer().DialContext(ctx, "tcp", ttE2ETarget4)
		if err == nil {
			conn.Close()
		}
		t.Logf("bypass dial %s: %v", ttE2ETarget4, err)
		if after := hop.count(ttE2ETarget4); after != before {
			t.Fatalf("hop CONNECTs to %s went %d -> %d on a bypass dial, want it unchanged", ttE2ETarget4, before, after)
		}
	})

	t.Run("P3b a probe sent as another process is captured", func(t *testing.T) { ttE2EProbes(t, app, hop, true) })

	ttE2EDeselectTPROXY(t, app)
	t.Run("P3c a probe sent as another process leaves directly", func(t *testing.T) { ttE2EProbes(t, app, hop, false) })
	t.Run("P4 no capture after deselection", func(t *testing.T) {
		before := hop.count(ttE2ETarget4)
		ttE2EDialAndDrop("tcp", ttE2ETarget4, 2*time.Second)
		if after := hop.count(ttE2ETarget4); after != before {
			t.Fatalf("hop CONNECTs to %s went %d -> %d after deselecting TPROXY, want it unchanged", ttE2ETarget4, before, after)
		}
	})
}

func TestE2ETrayTPROXYUDPThroughRule(t *testing.T) {
	ttE2ETPROXYGate(t)
	// The runner's own TCP is forwarded on out of the capture; its foreign UDP is dropped.
	proxy := ttStartE2ESOCKS5(t, bypass.NewDialer(), ttE2EUDPTarget4, ttE2EUDPTarget4Other)
	// The plugin tailscale has the WireGuard sessions leave out of the way.
	conf := &config.Config{Rules: []config.Rule{ttTUNRule("e2e", 0)}, Compatibility: ttTailscaleOn}
	conf.Rules[0].Forward.Way = []bridgeconfig.Node{{LB: []string{"socks5://" + proxy.addr}}}
	// Registered after the proxy, so the app and its capture stop before the proxy closes.
	app := ttE2ETPROXYApp(t, conf)
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("on failure, proxy saw %s", proxy.summary())
		}
	})

	t.Run("Q1 no UDP capture before selection", func(t *testing.T) {
		ttE2EUDPSendAndDrop("udp4", ttE2EUDPTarget4, 2*time.Second)
		if n := proxy.count(ttE2EUDPTarget4); n != 0 {
			t.Fatalf("proxy datagrams to %s before selecting TPROXY = %d, want 0; proxy saw %s", ttE2EUDPTarget4, n, proxy.summary())
		}
	})

	ttE2ESelectTPROXY(t, app)

	t.Run("Q2 udp4 through one association, full cone", func(t *testing.T) {
		conn := ttE2EListenUDP(t, "udp4")
		ttE2EUDPEchoViaProxy(t, proxy, conn, ttE2EUDPTarget4, "udp-tproxy-v4")
		ttE2EUDPEchoViaProxy(t, proxy, conn, ttE2EUDPTarget4Other, "udp-tproxy-v4-other")
		first, other := proxy.associationsOf(ttE2EUDPTarget4), proxy.associationsOf(ttE2EUDPTarget4Other)
		if len(first) != 1 || !slices.Equal(first, other) {
			t.Fatalf("associations carrying %s = %v and %s = %v, want the same single one; proxy saw %s", ttE2EUDPTarget4, first, ttE2EUDPTarget4Other, other, proxy.summary())
		}
		t.Logf("proxy saw %s", proxy.summary())
	})

	t.Run("Q2a a probe sent as another process is captured", func(t *testing.T) {
		conn, err := app.ProbePacket(context.Background(), api.ProbeVia{Process: true})
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		ttE2EUDPEchoViaProxy(t, proxy, conn, ttE2EUDPTarget4, "udp-tproxy-probe")
	})

	t.Run("Q2b WireGuard datagrams leave out of the way", func(t *testing.T) {
		conn := ttE2EListenUDP(t, "udp4")
		before := proxy.count(ttE2EUDPTarget4)
		keepalive := make([]byte, 32)
		keepalive[0] = 4
		for range 3 {
			if _, err := conn.WriteTo(keepalive, ttE2EUDPTarget4); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(2 * time.Second)
		if after := proxy.count(ttE2EUDPTarget4); after != before {
			t.Fatalf("proxy datagrams to %s went %d -> %d for a WireGuard session, want it unchanged; proxy saw %s", ttE2EUDPTarget4, before, after, proxy.summary())
		}
	})

	ttE2EDeselectTPROXY(t, app)
	t.Run("Q3 no UDP capture after deselection", func(t *testing.T) {
		before := proxy.count(ttE2EUDPTarget4)
		ttE2EUDPSendAndDrop("udp4", ttE2EUDPTarget4, 2*time.Second)
		if after := proxy.count(ttE2EUDPTarget4); after != before {
			t.Fatalf("proxy datagrams to %s went %d -> %d after deselecting TPROXY, want it unchanged; proxy saw %s", ttE2EUDPTarget4, before, after, proxy.summary())
		}
	})
}

func TestE2ETrayTPROXYRefusesTheDisabledFamilyAtOnce(t *testing.T) {
	ttE2ETPROXYGate(t)
	hop := ttStartE2EHop(t, bypass.NewDialer(), ttE2ETarget4)
	// With ip.disable_ipv4, a captured IPv4 connection is refused rather than dialed through the way;
	// the runner has no IPv6 to test the usual case, IPv6 kept out, with.
	conf := &config.Config{Rules: []config.Rule{ttTUNRule("e2e", 0)}, IP: config.IP{DisableIPv4: true}}
	conf.Rules[0].Forward.Way = []bridgeconfig.Node{{LB: []string{"http://" + hop.addr}}}
	app := ttE2ETPROXYApp(t, conf)
	ttE2ESelectTPROXY(t, app)

	conn, err := net.DialTimeout("tcp", ttE2ETarget4, 5*time.Second)
	if err == nil {
		defer conn.Close()
		// The packet filter answers the handshake; the refusal is the reset that follows at once.
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, err = conn.Read(make([]byte, 1))
	}
	if err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("a captured IPv4 connection got %v, want it refused at once", err)
	}
	t.Logf("captured IPv4 connection: %v", err)
	if n := hop.count(ttE2ETarget4); n != 0 {
		t.Fatalf("hop CONNECTs to %s = %d, want none", ttE2ETarget4, n)
	}
}
