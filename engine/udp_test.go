package engine

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/netip"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/hostmatcher"
	"github.com/wzshiming/httpproxy"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/jumpway/proxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/permuteproxy"
)

// The TUN's TCP dialer and UDP sessions hand a captured flow's client to the rule; other consumers keep theirs.
func TestUDPListenConfigPassesClientAddr(test *testing.T) {
	captured := &net.UDPAddr{IP: net.IPv4(198, 18, 0, 1), Port: 50000}
	local := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 50000}
	for _, scenario := range []struct {
		name string
		ctx  context.Context
		tcp  bool
		want ttDial
	}{
		{name: "udp captured flow", ctx: netflow.WithClientAddr(context.Background(), captured), want: ttDial{network: "udp4", address: ":0", client: captured.String()}},
		{name: "udp consumer", ctx: proxy.WithClientAddr(context.Background(), local), want: ttDial{network: "udp4", address: ":0", client: local.String()}},
		{name: "tcp captured flow", tcp: true, ctx: netflow.WithClientAddr(context.Background(), captured), want: ttDial{network: "tcp", address: "192.0.2.1:443", client: captured.String()}},
		{name: "tcp no client", tcp: true, ctx: context.Background(), want: ttDial{network: "tcp", address: "192.0.2.1:443"}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			var got ttDial
			if scenario.tcp {
				inner := &ttControlDialer{refuse: errors.New("refused")}
				(capturedDialer{inner: inner}).DialContext(scenario.ctx, "tcp", "192.0.2.1:443")
				got = inner.recorded()[0]
			} else {
				listen := udpListenConfig{PacketListener: ttListenPacket(func(ctx context.Context, network, address string) (net.PacketConn, error) {
					got = ttDial{network: network, address: address, client: ttClientAddr(ctx)}
					return nil, errors.New("refused")
				})}
				listen.ListenPacket(scenario.ctx, "udp4", ":0")
			}
			if got != scenario.want {
				test.Fatalf("rule saw %+v, want %+v", got, scenario.want)
			}
		})
	}
}

// ttWait bounds every wait of the tests.
const ttWait = 5 * time.Second

type ttDial struct{ network, address, client string }

func TestUDPListenConfigProxiesThroughRuleDialer(test *testing.T) {
	for _, scenario := range []struct {
		name string
		way  []bridgeconfig.Node
	}{
		{name: "socks5 exit", way: []bridgeconfig.Node{{LB: []string{"socks5://127.0.0.1:1"}}}},
		{name: "http exit", way: []bridgeconfig.Node{{LB: []string{"http://127.0.0.1:1"}}}},
		{name: "ssh exit", way: []bridgeconfig.Node{{LB: []string{"ssh://user@127.0.0.1:1"}}}},
		{name: "http exit behind socks5 hop", way: []bridgeconfig.Node{{LB: []string{"http://127.0.0.1:1"}}, {LB: []string{"socks5://127.0.0.1:2"}}}},
		{name: "load-balanced exit", way: []bridgeconfig.Node{{LB: []string{"socks5://127.0.0.1:1", "http://127.0.0.1:2"}}}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			calls := ttSeamTUNUDP(test, nil)
			envShuntSetenv(test, "", "")
			dialer := &ttControlDialer{refuse: errors.New("tt refused")}
			rule := config.Rule{Name: "proxied", Forward: config.Forward{Way: scenario.way}}
			listen := newUDPListenConfig(rule, rulePolicy{base: directBase}, dialer, nil, true)
			client := &net.UDPAddr{IP: net.IPv4(198, 18, 0, 2), Port: 50000}
			conn := ttSession(test, listen, client)
			if _, err := conn.WriteTo([]byte("x"), &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 53}); !errors.Is(err, dialer.refuse) {
				test.Fatalf("write = %v, want the rule dialer's %v", err, dialer.refuse)
			}
			if want := []ttDial{{network: "udp", address: "192.0.2.1:53", client: client.String()}}; !slices.Equal(dialer.recorded(), want) {
				test.Fatalf("rule dials %+v, want %+v", dialer.recorded(), want)
			}
			if len(calls.direct) != 0 {
				test.Fatalf("newDirectUDP calls %v, want none", calls.direct)
			}
		})
	}
}

func TestUDPListenConfigNAT(test *testing.T) {
	socksWay := []bridgeconfig.Node{{LB: []string{"socks5://127.0.0.1:1"}}}
	for _, scenario := range []struct {
		name           string
		way            []bridgeconfig.Node
		nat            string
		envNo, envOnly string
		noProxy        []string
		// listener opens the sessions of a SOCKS5 listener, rather than those a TUN or TPROXY entry captures.
		listener  bool
		symmetric bool
	}{
		{name: "full cone", way: socksWay, nat: config.NATFullCone},
		{name: "full cone over a NO_PROXY list", way: socksWay, nat: config.NATFullCone, envNo: "192.0.2.1"},
		{name: "symmetric", way: socksWay, nat: config.NATSymmetric, symmetric: true},
		// Shunting rules stay symmetric by default.
		{name: "NO_PROXY list", way: socksWay, envNo: "192.0.2.1", symmetric: true},
		{name: "ONLY_PROXY list", way: socksWay, envOnly: "192.0.2.1", symmetric: true},
		{name: "no_proxy wildcard", way: socksWay, noProxy: []string{"*"}, symmetric: true},
		{name: "no_proxy IP with port", way: socksWay, noProxy: []string{"192.0.2.1:53"}, symmetric: true},
		{name: "no_proxy IPs, CIDRs and domains", way: socksWay, noProxy: []string{"10.0.0.0/8", "192.0.2.1", "example.com", "*.example.net", "example.org:53", "192.0.2.2/path"}},
		{name: "direct rule with NO_PROXY list", envNo: "192.0.2.1"},
		// Any no_proxy entry can match the destination of a SOCKS5 association, a domain as an IP.
		{name: "listener no_proxy IPs, CIDRs and domains", way: socksWay, listener: true, noProxy: []string{"10.0.0.0/8", "192.0.2.1", "example.com", "*.example.net", "example.org:53", "192.0.2.2/path"}, symmetric: true},
		{name: "listener full cone over a no_proxy list", way: socksWay, listener: true, nat: config.NATFullCone, noProxy: []string{"example.com"}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			calls := ttSeamTUNUDP(test, ttListenPacket(func(context.Context, string, string) (net.PacketConn, error) { return ttNewEchoConn(), nil }))
			envShuntSetenv(test, scenario.envNo, scenario.envOnly)
			rule := config.Rule{Name: "shunt", Forward: config.Forward{Way: scenario.way}}
			policy := rulePolicy{noProxy: scenario.noProxy, base: directBase, udp: config.UDP{NAT: scenario.nat}}
			client := &net.UDPAddr{IP: net.IPv4(203, 0, 113, 1), Port: 50000}
			var capture []netip.Prefix
			if !scenario.listener {
				capture = tunConfig(scenario.noProxy, config.TUN{}).Routes
				policy.routes = ttRoutes(capture)
				client = &net.UDPAddr{IP: net.IPv4(198, 18, 0, 1), Port: 50000}
			}
			dialer := &ttEchoDialer{}
			ttAssertFullCone(test, ttSession(test, newUDPListenConfig(rule, policy, dialer, nil, !scenario.listener), client))
			dials := dialer.dialed()
			if got := len(dials) == 2; got != scenario.symmetric {
				test.Fatalf("UDP symmetric = %v with dials %v, want %v", got, dials, scenario.symmetric)
			}
			if !scenario.symmetric && !scenario.listener {
				ttAssertNoProxySkipsCaptured(test, scenario.noProxy)
			}
			if direct := len(scenario.way) == 0; direct != (len(calls.direct) == 1 && len(dials) == 0) {
				test.Fatalf("newDirectUDP calls %v with dials %v, want the direct rule alone on newDirectUDP", calls.direct, dials)
			}
		})
	}
}

// ttAssertNoProxySkipsCaptured fails when the no_proxy matcher sends an address the TUN rules capture direct: the
// rules let the flows to the narrow networks of no_proxy through before the rule sees them, though the TUN routes them.
func ttAssertNoProxySkipsCaptured(test *testing.T, noProxy []string) {
	test.Helper()
	matcher := hostmatcher.NewMatcher(noProxy)
	rules, sets := tunRules(noProxy, config.TUN{})
	for _, address := range []string{"10.1.2.3:53", "192.0.2.1:53", "192.0.2.2:53", "198.51.100.1:53", "[2001:db8::1]:53"} {
		traffic := rule.Traffic{Network: rule.UDP, Dst: netip.MustParseAddrPort(address)}
		if rule.Decide(rules, sets, traffic) == rule.Capture && matcher.Match(address) {
			test.Fatalf("no_proxy %q matches captured %s", noProxy, address)
		}
	}
}

// ttRuleShapes are a rule's forward shapes and what its UDP does in proxy mode: through the way, directly, or unsupported.
var ttRuleShapes = []struct {
	name    string
	forward config.Forward
	proxy   string
}{
	{name: "way", forward: config.Forward{Way: []bridgeconfig.Node{{LB: []string{"socks5://127.0.0.1:1"}}}}, proxy: config.UDPModeProxy},
	{name: "no way", forward: config.Forward{}, proxy: config.UDPModeDirect},
	{name: "fixed target", forward: config.Forward{Host: "127.0.0.1", Port: 1, Way: []bridgeconfig.Node{{LB: []string{"socks5://127.0.0.1:1"}}}}},
	{name: "virtual target", forward: config.Forward{Virtual: "channel"}},
}

func TestUDPListenConfigModes(test *testing.T) {
	for _, shape := range ttRuleShapes {
		for _, udp := range []config.UDP{
			{},
			{Mode: config.UDPModeProxy},
			{NAT: config.NATSymmetric},
			{Mode: config.UDPModeDirect},
			{Mode: config.UDPModeDirect, NAT: config.NATSymmetric},
			{Mode: config.UDPModeBlock, NAT: config.NATSymmetric},
		} {
			test.Run(shape.name+" "+cmp.Or(udp.Mode, "absent")+" "+cmp.Or(udp.NAT, "default"), func(test *testing.T) {
				calls := ttSeamTUNUDP(test, ttListenPacket(func(context.Context, string, string) (net.PacketConn, error) { return ttNewEchoConn(), nil }))
				envShuntSetenv(test, "", "")
				rule := config.Rule{Name: "rule", Forward: shape.forward}
				registry := metrics.NewRegistry()
				registry.Sync([]config.Rule{rule}, "", nil)
				capture := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
				base, dialer := &ttControlDialer{}, &ttEchoDialer{}
				listen := newUDPListenConfig(rule, rulePolicy{base: base, routes: ttRoutes(capture), udp: udp}, dialer, registry.Rule(rule.Name).WrapPacketConn, true)
				client := &net.UDPAddr{IP: net.IPv4(198, 18, 0, 2), Port: 50000}
				conn, err := listen.ListenPacket(netflow.WithClientAddr(context.Background(), client), "udp4", ":0")
				mode := udp.Mode
				if mode == "" || mode == config.UDPModeProxy {
					mode = shape.proxy
				}
				if mode == "" || mode == config.UDPModeBlock {
					if err == nil {
						conn.Close()
					}
					if (mode == "") != errors.Is(err, errors.ErrUnsupported) || err == nil {
						test.Fatalf("ListenPacket error = %v, want it refused, unsupported = %v", err, mode == "")
					}
					if len(calls.direct) != 0 || len(dialer.dialed()) != 0 || len(base.recorded()) != 0 || len(base.listened()) != 0 {
						test.Fatalf("Direct calls %v, rule dials %v, base dials %v and listens %v; want none", calls.direct, dialer.dialed(), base.recorded(), base.listened())
					}
					return
				}
				if err != nil {
					test.Fatal(err)
				}
				test.Cleanup(func() { conn.Close() })
				echoes := ttAssertFullCone(test, conn)
				symmetric := udp.NAT == config.NATSymmetric
				var wantDirect, wantDials int
				var wantBase []ttDial
				switch {
				case mode == config.UDPModeProxy && symmetric:
					wantDials = 2
				case mode == config.UDPModeProxy:
					wantDials = 1
				case symmetric:
					// Each destination is dialed on its own goroutine, so the dials come in any order.
					wantBase = []ttDial{{network: "udp", address: echoes[0].String(), client: client.String()}, {network: "udp", address: echoes[1].String(), client: client.String()}}
				default:
					wantDirect = 1
				}
				byAddress := func(a, b ttDial) int { return cmp.Compare(a.address, b.address) }
				slices.SortFunc(wantBase, byAddress)
				dials := base.recorded()
				slices.SortFunc(dials, byAddress)
				if len(calls.direct) != wantDirect || wantDirect == 1 && !slices.Equal(calls.direct[0], capture) || len(dialer.dialed()) != wantDials || !slices.Equal(dials, wantBase) {
					test.Fatalf("Direct calls %v, rule dials %v and base dials %+v; want %d Direct with %v, %d rule dials, base dials %+v", calls.direct, dialer.dialed(), dials, wantDirect, capture, wantDials, wantBase)
				}
				if connections := registry.Snapshot().Rules[0].Connections; mode == config.UDPModeDirect && (len(connections) != 1 || connections[0].Client != client.String()) {
					test.Fatalf("connections = %+v, want the session from %s", connections, client)
				}
			})
		}
	}
}

func TestUDPListenConfigSOCKS5Way(test *testing.T) {
	for _, scenario := range []struct {
		name, scheme, user string
		hop                bool
		nat                string
		// associations are the control connections and relay sockets the base opens: one per session, or per destination.
		associations int
	}{
		{name: "socks5 with auth", scheme: "socks5", user: "user", associations: 1},
		{name: "socks5h", scheme: "socks5h", associations: 1},
		{name: "behind an http hop", scheme: "socks5", hop: true, associations: 1},
		{name: "symmetric", scheme: "socks5", nat: config.NATSymmetric, associations: 2},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			way := ttStartWaySOCKS5(test, scenario.user, "secret")
			proxy := scenario.scheme + "://" + way.address
			if scenario.user != "" {
				proxy = scenario.scheme + "://" + scenario.user + ":secret@" + way.address
			}
			nodes := []bridgeconfig.Node{{LB: []string{proxy}}}
			control := way.address
			if scenario.hop {
				hop, err := httpproxy.NewSimpleServer("http://127.0.0.1:0")
				if err != nil {
					test.Fatal(err)
				}
				if err := hop.Start(context.Background()); err != nil {
					test.Fatal(err)
				}
				test.Cleanup(func() { hop.Close() })
				nodes, control = append(nodes, bridgeconfig.Node{LB: []string{hop.ProxyURL()}}), hop.Address
			}
			base := &ttControlDialer{}
			rule := config.Rule{Name: "socks", Forward: config.Forward{Way: nodes}}
			listen, registry := ttRuleUDP(test, rule, base, config.UDP{NAT: scenario.nat})
			client := &net.UDPAddr{IP: net.IPv4(198, 18, 0, 1), Port: 50000}
			conn := ttSession(test, listen, client)
			echoes := ttAssertFullCone(test, conn)
			wantDials := slices.Repeat([]ttDial{{network: "tcp", address: control, client: client.String()}}, scenario.associations)
			wantListens := slices.Repeat([]ttDial{{network: "udp", address: ":0", client: client.String()}}, scenario.associations)
			if !slices.Equal(base.recorded(), wantDials) || !slices.Equal(base.listened(), wantListens) {
				test.Fatalf("base dials %+v and packet listens %+v, want %+v and %+v", base.recorded(), base.listened(), wantDials, wantListens)
			}
			if scenario.associations == 1 && !scenario.hop {
				payload := int64(len("first") + len("second"))
				snapshot := registry.Snapshot().Rules[0]
				if len(snapshot.Targets) != 1 || snapshot.Targets[0].Address != echoes[0].String() || snapshot.Targets[0].Stats.Up != payload || snapshot.Targets[0].Stats.Down != payload {
					test.Fatalf("targets = %+v, want only %s with %d bytes each way", snapshot.Targets, echoes[0], payload)
				}
				if len(snapshot.Connections) != 1 || snapshot.Connections[0].Client != client.String() || snapshot.Connections[0].Target != echoes[0].String() {
					test.Fatalf("connections = %+v, want one from %s to %s", snapshot.Connections, client, echoes[0])
				}
				if stats := snapshot.Forward[0].URLs[0].Stats; stats.Dials != 1 || stats.DialFailures != 0 || stats.Up != payload || stats.Down != payload {
					test.Fatalf("forward hop 0 = %+v, want one dial with %d bytes each way", stats, payload)
				}
			}
			// A datagram from anything but the proxy's relay is skipped.
			foreign, err := net.ListenPacket("udp4", "127.0.0.1:0")
			if err != nil {
				test.Fatal(err)
			}
			defer foreign.Close()
			relay := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: base.socket(0).LocalAddr().(*net.UDPAddr).Port}
			if _, err := foreign.WriteTo([]byte("foreign"), relay); err != nil {
				test.Fatal(err)
			}
			if _, err := conn.WriteTo([]byte("third"), echoes[0]); err != nil {
				test.Fatalf("write after a foreign datagram: %v", err)
			}
			guard := time.AfterFunc(ttWait, func() { conn.Close() })
			defer guard.Stop()
			buf := make([]byte, 64)
			if n, source, err := conn.ReadFrom(buf); err != nil || string(buf[:n]) != "third" || source.String() != echoes[0].String() {
				test.Fatalf("read after a foreign datagram = %q from %v, %v; want %q from %s", buf[:n], source, err, "third", echoes[0])
			}
			// Closing the session ends its control connection.
			select {
			case <-way.ended:
				test.Fatal("the proxy's control connection ended while the session was open")
			default:
			}
			if err := conn.Close(); err != nil {
				test.Fatalf("Close = %v, want nil", err)
			}
			select {
			case <-way.ended:
			case <-time.After(ttWait):
				test.Fatalf("the proxy's control connection still open %v after the session closed", ttWait)
			}
		})
	}
}

func TestUDPListenConfigHTTPExitDropsDatagrams(test *testing.T) {
	rule := config.Rule{Name: "http", Forward: config.Forward{Way: []bridgeconfig.Node{{LB: []string{"http://127.0.0.1:1"}}}}}
	base := &ttControlDialer{}
	listen, registry := ttRuleUDP(test, rule, base)
	conn := ttSession(test, listen, &net.UDPAddr{IP: net.IPv4(198, 18, 0, 1), Port: 50000})
	// An http hop carries no UDP, so its dial is refused before any I/O, and not retried.
	if _, err := conn.WriteTo([]byte("x"), ttUDPEcho(test)); !errors.Is(err, permuteproxy.ErrUnsupported) {
		test.Fatalf("write through an http exit = %v, want %v", err, permuteproxy.ErrUnsupported)
	}
	if stats := registry.Snapshot().Rules[0].Forward[0].URLs[0].Stats; stats.Dials != 1 || stats.DialFailures != 1 {
		test.Fatalf("forward hop 0 = %+v, want one failed dial", stats)
	}
	if dials, listens := base.recorded(), base.listened(); len(dials) != 0 || len(listens) != 0 {
		test.Fatalf("base dials %+v and packet listens %+v, want none", dials, listens)
	}
}

// ttRuleUDP builds rule's dialer over base and its TUN listen config as startRule does, with the rule's metrics and the global udp options, if given.
func ttRuleUDP(test *testing.T, rule config.Rule, base *ttControlDialer, udp ...config.UDP) (netflow.PacketListener, *metrics.Registry) {
	test.Helper()
	envShuntSetenv(test, "", "")
	registry := metrics.NewRegistry()
	registry.Sync([]config.Rule{rule}, "", nil)
	rs := registry.Rule(rule.Name)
	policy := rulePolicy{base: base}
	if len(udp) != 0 {
		policy.udp = udp[0]
	}
	dialer, err := (&Engine{}).buildDialer(context.Background(), rule, rs, policy)
	if err != nil {
		test.Fatal(err)
	}
	listen := newUDPListenConfig(rule, policy, dialer, rs.WrapPacketConn, true)
	if listen == nil {
		test.Fatal("no TUN listen config, want one")
	}
	return listen, registry
}

// ttSession opens a UDP session's socket of listen for client, closed when the test ends.
func ttSession(test *testing.T, listen netflow.PacketListener, client net.Addr) net.PacketConn {
	test.Helper()
	conn, err := listen.ListenPacket(netflow.WithClientAddr(context.Background(), client), "udp4", ":0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { conn.Close() })
	return conn
}

// ttControlDialer dials and listens for real, or fails dials with refuse unless nil, and records each dial and packet
// listen with its jumpway client address.
type ttControlDialer struct {
	refuse  error
	mu      sync.Mutex
	dials   []ttDial
	listens []ttDial
	sockets []net.PacketConn
}

func (dialer *ttControlDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	dialer.mu.Lock()
	dialer.dials = append(dialer.dials, ttDial{network: network, address: address, client: ttClientAddr(ctx)})
	dialer.mu.Unlock()
	if dialer.refuse != nil {
		return nil, dialer.refuse
	}
	return (&net.Dialer{}).DialContext(ctx, network, address)
}

func (dialer *ttControlDialer) recorded() []ttDial {
	dialer.mu.Lock()
	defer dialer.mu.Unlock()
	return slices.Clone(dialer.dials)
}

func (dialer *ttControlDialer) Listen(ctx context.Context, network, address string) (net.Listener, error) {
	return (&net.ListenConfig{}).Listen(ctx, network, address)
}

func (dialer *ttControlDialer) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	conn, err := (&net.ListenConfig{}).ListenPacket(ctx, network, address)
	if err != nil {
		return nil, err
	}
	dialer.mu.Lock()
	dialer.listens = append(dialer.listens, ttDial{network: network, address: address, client: ttClientAddr(ctx)})
	dialer.sockets = append(dialer.sockets, conn)
	dialer.mu.Unlock()
	return conn, nil
}

func (dialer *ttControlDialer) listened() []ttDial {
	dialer.mu.Lock()
	defer dialer.mu.Unlock()
	return slices.Clone(dialer.listens)
}

// socket is the packet socket the base opened at index.
func (dialer *ttControlDialer) socket(index int) net.PacketConn {
	dialer.mu.Lock()
	defer dialer.mu.Unlock()
	return dialer.sockets[index]
}

// ttAssertFullCone writes from conn to two echo servers, wants each echo back from its source, and returns them in order.
func ttAssertFullCone(test *testing.T, conn net.PacketConn) []*net.UDPAddr {
	test.Helper()
	var targets []*net.UDPAddr
	want := map[string]string{}
	for _, payload := range []string{"first", "second"} {
		echo := ttUDPEcho(test)
		targets = append(targets, echo)
		want[echo.String()] = payload
		if _, err := conn.WriteTo([]byte(payload), echo); err != nil {
			test.Fatalf("write to %s: %v", echo, err)
		}
	}
	type echo struct {
		source  net.Addr
		payload string
		err     error
	}
	// A proxy's packet conn may ignore read deadlines, so the wait ends by closing conn.
	echoes := make(chan echo, len(want))
	go func() {
		buf := make([]byte, 64)
		for range len(want) {
			n, source, err := conn.ReadFrom(buf)
			echoes <- echo{source: source, payload: string(buf[:n]), err: err}
			if err != nil {
				return
			}
		}
	}()
	got := map[string]string{}
	timeout := time.After(ttWait)
	for range len(want) {
		select {
		case echo := <-echoes:
			if echo.err != nil {
				test.Fatalf("read echoes %v: %v, want %v", got, echo.err, want)
			}
			udp, ok := echo.source.(*net.UDPAddr)
			if !ok {
				test.Fatalf("echo source %v is a %T, want a *net.UDPAddr", echo.source, echo.source)
			}
			got[udp.String()] = echo.payload
		case <-timeout:
			conn.Close()
			test.Fatalf("read echoes %v: none more within %v, want %v", got, ttWait, want)
		}
	}
	if !reflect.DeepEqual(got, want) {
		test.Fatalf("echoes by source %v, want %v", got, want)
	}
	return targets
}

// ttUDPEcho serves a UDP echo on IPv4 loopback until the test ends and returns its address.
func ttUDPEcho(test *testing.T) *net.UDPAddr {
	test.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 64)
		for {
			n, source, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			conn.WriteTo(buf[:n], source)
		}
	}()
	return conn.LocalAddr().(*net.UDPAddr)
}

// ttUDPCalls records the calls of newDirectUDP.
type ttUDPCalls struct {
	direct [][]netip.Prefix
}

// ttSeamTUNUDP swaps newDirectUDP for a fake recording its calls and returning listen.
func ttSeamTUNUDP(test *testing.T, listen netflow.PacketListener) *ttUDPCalls {
	calls := &ttUDPCalls{}
	previous := newDirectUDP
	test.Cleanup(func() { newDirectUDP = previous })
	newDirectUDP = func(routes func() netset.Prefixes) netflow.PacketListener {
		calls.direct = append(calls.direct, routes().Prefixes())
		return listen
	}
	return calls
}

// ttListenPacket is a UDP listen config opening each session's socket with its func.
type ttListenPacket func(ctx context.Context, network, address string) (net.PacketConn, error)

func (listen ttListenPacket) Listen(ctx context.Context, network, address string) (net.Listener, error) {
	return nil, errors.ErrUnsupported
}

func (listen ttListenPacket) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	return listen(ctx, network, address)
}

// ttEchoConn is an in-memory UDP socket on which each datagram comes back from the address it was sent to.
type ttEchoConn struct {
	net.PacketConn
	replies chan ttDatagram
	closed  chan struct{}
	once    sync.Once
}

type ttDatagram struct {
	payload []byte
	source  net.Addr
}

func ttNewEchoConn() *ttEchoConn {
	return &ttEchoConn{replies: make(chan ttDatagram, 8), closed: make(chan struct{})}
}

func (conn *ttEchoConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	conn.replies <- ttDatagram{payload: slices.Clone(p), source: addr}
	return len(p), nil
}

func (conn *ttEchoConn) ReadFrom(p []byte) (int, net.Addr, error) {
	select {
	case datagram := <-conn.replies:
		return copy(p, datagram.payload), datagram.source, nil
	case <-conn.closed:
		return 0, nil, net.ErrClosed
	}
}

func (conn *ttEchoConn) Close() error {
	conn.once.Do(func() { close(conn.closed) })
	return nil
}

func (conn *ttEchoConn) LocalAddr() net.Addr { return &net.UDPAddr{} }

// ttEchoDialer dials each address as a ttDialedEcho and records the addresses.
type ttEchoDialer struct {
	mu        sync.Mutex
	addresses []string
}

func (dialer *ttEchoDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	remote, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		return nil, err
	}
	conn := ttDialedEcho{ttEchoConn: ttNewEchoConn(), remote: remote}
	dialer.mu.Lock()
	defer dialer.mu.Unlock()
	dialer.addresses = append(dialer.addresses, address)
	return conn, nil
}

func (dialer *ttEchoDialer) dialed() []string {
	dialer.mu.Lock()
	defer dialer.mu.Unlock()
	return slices.Clone(dialer.addresses)
}

// ttDialedEcho is a ttEchoConn dialed to remote: it can address any destination, and Write and Read are with remote.
type ttDialedEcho struct {
	*ttEchoConn
	remote net.Addr
}

func (conn ttDialedEcho) Write(p []byte) (int, error) { return conn.WriteTo(p, conn.remote) }

func (conn ttDialedEcho) Read(p []byte) (int, error) {
	n, _, err := conn.ReadFrom(p)
	return n, err
}

func (conn ttDialedEcho) RemoteAddr() net.Addr { return conn.remote }

// ttClientAddr is the client address proxy.WithClientAddr put in ctx, empty without one.
func ttClientAddr(ctx context.Context) string {
	if addr := proxy.ClientAddr(ctx); addr != nil {
		return addr.String()
	}
	return ""
}
