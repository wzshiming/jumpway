package engine

import (
	"context"
	"maps"
	"net"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/socks5"
)

func TestListenerUDPModes(test *testing.T) {
	for _, scenario := range []struct {
		name string
		way  bool
		udp  config.UDP
		// associations are the destinations each way association carried, sorted; sockets the sender ports the destinations
		// saw; connections those the rule counts, unless the listener sends the datagrams itself.
		associations         []int
		sockets, connections int
		blocked              bool
	}{
		{name: "proxy full cone", way: true, udp: config.UDP{Mode: config.UDPModeProxy, NAT: config.NATFullCone}, associations: []int{2}, sockets: 1, connections: 1},
		{name: "proxy symmetric", way: true, udp: config.UDP{Mode: config.UDPModeProxy, NAT: config.NATSymmetric}, associations: []int{1, 1}, sockets: 2, connections: 2},
		{name: "proxy without way", udp: config.UDP{Mode: config.UDPModeProxy}, sockets: 1, connections: 1},
		{name: "direct", way: true, udp: config.UDP{Mode: config.UDPModeDirect}, sockets: 1, connections: 1},
		{name: "direct symmetric", way: true, udp: config.UDP{Mode: config.UDPModeDirect, NAT: config.NATSymmetric}, sockets: 2, connections: 1},
		// Without a mode the listener's own SOCKS5 server sends the datagrams, not the rule.
		{name: "absent", way: true, sockets: 1},
		{name: "block", way: true, udp: config.UDP{Mode: config.UDPModeBlock}, blocked: true},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			way := ttStartWaySOCKS5(test, "", "")
			address := ""
			if scenario.way {
				address = way.address
			}
			app, listener := ttListenerUDPApp(test, address, scenario.udp)
			if scenario.blocked {
				client, err := socks5.NewDialer("socks5://" + listener)
				if err != nil {
					test.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), ttWait)
				defer cancel()
				if conn, err := client.DialContext(ctx, "udp", ttUDPEcho(test).String()); err == nil {
					conn.Close()
					test.Fatal("UDP dial through a block rule's listener succeeded, want it refused")
				}
			} else {
				conn, control := ttListenerAssociate(test, listener)
				echoes := []*net.UDPAddr{ttUDPPortEcho(test), ttUDPPortEcho(test)}
				ports := map[string]string{}
				for _, echo := range []*net.UDPAddr{echoes[0], echoes[1], echoes[0]} {
					port := ttListenerSenderPort(test, conn, echo)
					if seen, ok := ports[echo.String()]; ok && seen != port {
						test.Fatalf("%s saw sender ports %s and %s, want one socket per destination", echo, seen, port)
					}
					ports[echo.String()] = port
				}
				if sockets := len(slices.Compact(slices.Sorted(maps.Values(ports)))); sockets != scenario.sockets {
					test.Fatalf("destinations saw sender ports %v, want %d sockets", ports, scenario.sockets)
				}
				connections := app.metrics.Snapshot().Rules[0].Connections
				if len(connections) != scenario.connections || slices.ContainsFunc(connections, func(connection metrics.Connection) bool {
					return connection.Client != control || connection.Target != echoes[0].String() && connection.Target != echoes[1].String()
				}) {
					test.Fatalf("connections = %+v, want %d from %s to %v", connections, scenario.connections, control, echoes)
				}
			}
			var carried []int
			for _, association := range way.recorded() {
				carried = append(carried, len(association.sent()))
			}
			if slices.Sort(carried); !slices.Equal(carried, scenario.associations) {
				test.Fatalf("way associations carried %v destinations, want %v", carried, scenario.associations)
			}
		})
	}
}

func TestListenerUDPIdleEndsIdleWayAssociation(test *testing.T) {
	way := ttStartWaySOCKS5(test, "", "")
	_, listener := ttListenerUDPApp(test, way.address, config.UDP{Mode: config.UDPModeProxy, NAT: config.NATSymmetric, Idle: 1})
	conn, _ := ttListenerAssociate(test, listener)
	guard := time.AfterFunc(2*ttWait, func() { conn.Close() })
	defer guard.Stop()
	idled, other := ttUDPEcho(test), ttUDPEcho(test)
	exchange := func(to net.Addr) {
		if _, err := conn.WriteTo([]byte("x"), to); err != nil {
			test.Fatal(err)
		}
		if _, _, err := conn.ReadFrom(make([]byte, 8)); err != nil {
			test.Fatal(err)
		}
	}
	exchange(idled)
	recorded := way.recorded()
	if len(recorded) != 1 {
		test.Fatalf("way associations %d after one destination, want one", len(recorded))
	}
	deadline := time.After(ttWait)
	for {
		select {
		case <-recorded[0].closed:
			return
		case <-time.After(100 * time.Millisecond):
			exchange(other)
		case <-deadline:
			test.Fatalf("way association still open %v after it idled past udp.idle of 1s", ttWait)
		}
	}
}

// ttListenerUDPApp reloads an app with one SOCKS5 rule whose way is the SOCKS5 proxy at way, or none when empty, and
// the global udp is udp, and returns it with the rule's listener address.
func ttListenerUDPApp(test *testing.T, way string, udp config.UDP) (*Engine, string) {
	test.Helper()
	envShuntSetenv(test, "", "")
	var forward config.Forward
	if way != "" {
		forward.Way = []bridgeconfig.Node{{LB: []string{"socks5://" + way}}}
	}
	app := newTestApp(test, &config.Config{Rules: []config.Rule{{
		Name:    "rule",
		Listen:  config.Listen{Host: "127.0.0.1", Protocols: []config.Protocol{{Type: config.ProtocolSOCKS5}}},
		Forward: forward,
	}}, UDP: udp})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	status := app.Status()
	if len(status.Rules) != 1 || !status.Rules[0].Running {
		test.Fatalf("rule not running: %+v", status)
	}
	return app, status.Rules[0].Address
}

// ttListenerAssociate opens a UDP association through the SOCKS5 listener and returns it with its control
// connection's local address, the association's client.
func ttListenerAssociate(test *testing.T, listener string) (net.PacketConn, string) {
	test.Helper()
	client, err := socks5.NewDialer("socks5://" + listener)
	if err != nil {
		test.Fatal(err)
	}
	var control string
	client.ProxyDial = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
		if err == nil {
			control = conn.LocalAddr().String()
		}
		return conn, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), ttWait)
	defer cancel()
	conn, err := client.DialContext(ctx, "udp", ttUDPEcho(test).String())
	if err != nil {
		test.Fatalf("UDP dial through the rule's listener: %v", err)
	}
	test.Cleanup(func() { conn.Close() })
	packet, ok := conn.(net.PacketConn)
	if !ok {
		test.Fatalf("socks5 UDP conn %T is not a net.PacketConn", conn)
	}
	return packet, control
}

// ttWaySOCKS5 is a SOCKS5 proxy with UDP ASSOCIATE at address recording the target socket of each association it
// serves; ended closes once a client connection ends.
type ttWaySOCKS5 struct {
	address      string
	ended        chan struct{}
	endOnce      sync.Once
	mu           sync.Mutex
	associations []*ttWayAssociation
}

func (way *ttWaySOCKS5) recorded() []*ttWayAssociation {
	way.mu.Lock()
	defer way.mu.Unlock()
	return slices.Clone(way.associations)
}

// ttWayAssociation is an association's target socket recording its destinations; closed closes on its first Close.
type ttWayAssociation struct {
	net.PacketConn
	mu           sync.Mutex
	destinations []string
	closed       chan struct{}
	once         sync.Once
}

func (association *ttWayAssociation) WriteTo(p []byte, addr net.Addr) (int, error) {
	association.mu.Lock()
	if !slices.Contains(association.destinations, addr.String()) {
		association.destinations = append(association.destinations, addr.String())
	}
	association.mu.Unlock()
	return association.PacketConn.WriteTo(p, addr)
}

func (association *ttWayAssociation) Close() error {
	association.once.Do(func() { close(association.closed) })
	return association.PacketConn.Close()
}

func (association *ttWayAssociation) sent() []string {
	association.mu.Lock()
	defer association.mu.Unlock()
	return slices.Clone(association.destinations)
}

// ttStartWaySOCKS5 serves SOCKS5 with UDP ASSOCIATE on IPv4 loopback until the test ends, asking for user and password
// unless user is empty.
func ttStartWaySOCKS5(test *testing.T, user, password string) *ttWaySOCKS5 {
	test.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { listener.Close() })
	way := &ttWaySOCKS5{address: listener.Addr().String(), ended: make(chan struct{})}
	server := socks5.NewServer()
	if user != "" {
		server.Authentication = socks5.UserAuth(user, password)
	}
	server.ProxyOutgoingListenPacket = func(ctx context.Context, network, address string) (net.PacketConn, error) {
		conn, err := (&net.ListenConfig{}).ListenPacket(ctx, network, address)
		if err != nil {
			return nil, err
		}
		association := &ttWayAssociation{PacketConn: conn, closed: make(chan struct{})}
		way.mu.Lock()
		way.associations = append(way.associations, association)
		way.mu.Unlock()
		return association, nil
	}
	go server.Serve(&ttEndListener{Listener: listener, way: way})
	return way
}

// ttEndListener closes its way's ended when a Read of any accepted connection fails.
type ttEndListener struct {
	net.Listener
	way *ttWaySOCKS5
}

func (listener *ttEndListener) Accept() (net.Conn, error) {
	conn, err := listener.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &ttEndConn{Conn: conn, way: listener.way}, nil
}

type ttEndConn struct {
	net.Conn
	way *ttWaySOCKS5
}

func (conn *ttEndConn) Read(p []byte) (int, error) {
	n, err := conn.Conn.Read(p)
	if err != nil {
		conn.way.endOnce.Do(func() { close(conn.way.ended) })
	}
	return n, err
}

// ttUDPPortEcho serves UDP on IPv4 loopback until the test ends, answering each datagram with its sender's port.
func ttUDPPortEcho(test *testing.T) *net.UDPAddr {
	test.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 64)
		for {
			_, source, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			conn.WriteToUDP([]byte(strconv.Itoa(source.Port)), source)
		}
	}()
	return conn.LocalAddr().(*net.UDPAddr)
}

// ttListenerSenderPort sends a datagram from an association to a ttUDPPortEcho and returns the sender port it saw.
func ttListenerSenderPort(test *testing.T, conn net.PacketConn, echo *net.UDPAddr) string {
	test.Helper()
	if _, err := conn.WriteTo([]byte("x"), echo); err != nil {
		test.Fatalf("write to %s: %v", echo, err)
	}
	// The wait ends by closing conn, whose reads may ignore deadlines.
	guard := time.AfterFunc(ttWait, func() { conn.Close() })
	defer guard.Stop()
	buf := make([]byte, 64)
	n, source, err := conn.ReadFrom(buf)
	if err != nil || source.String() != echo.String() {
		test.Fatalf("read %q from %v, %v; want the sender port from %s", buf[:n], source, err, echo)
	}
	return string(buf[:n])
}

// Changing the udp options restarts the proxy rules, whose SOCKS5 listeners follow them, and leaves the forward rules.
func TestEnabledRulesFoldUDPIntoProxyRules(test *testing.T) {
	rules := []config.Rule{
		{Name: "proxy"},
		{Name: "forward", Forward: config.Forward{Host: "127.0.0.1", Port: 5432}},
	}
	_, before := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "", "", "", nil)
	_, after := enabledRules(rules, nil, config.UDP{Mode: config.UDPModeDirect}, config.DNS{}, config.IP{}, "", "", "", nil)
	if before["proxy"] == after["proxy"] || before["forward"] != after["forward"] {
		test.Fatalf("fingerprints %q then %q, want only the proxy rule's changed", before, after)
	}
}

func TestEnabledRulesRestartTheCaptureWithTheWayOfTheDNSRule(test *testing.T) {
	rules := []config.Rule{{Name: "alpha"}, {Name: "beta"}}
	dns := config.DNS{Rule: "beta"}
	_, before := enabledRules(rules, nil, config.UDP{}, dns, config.IP{}, "alpha", config.CaptureTUN, "", nil)
	rules[1].Forward.Way = []bridgeconfig.Node{{LB: []string{"socks5://192.0.2.1:1080"}}}
	_, after := enabledRules(rules, nil, config.UDP{}, dns, config.IP{}, "alpha", config.CaptureTUN, "", nil)
	if before["alpha"] == after["alpha"] {
		test.Fatal("the rule carrying the TUN kept its fingerprint when the way of dns.rule changed, want it restarted")
	}
	_, other := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "alpha", config.CaptureTUN, "", nil)
	rules[1].Forward.Way = nil
	_, unchanged := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "alpha", config.CaptureTUN, "", nil)
	if other["alpha"] != unchanged["alpha"] {
		test.Fatal("the rule carrying the TUN changed its fingerprint with the way of a rule DNS does not use")
	}
}
