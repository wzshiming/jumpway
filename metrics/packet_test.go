package metrics

import (
	"context"
	"net"
	"net/netip"
	"testing"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/proxy"
	"github.com/wzshiming/jumpway/sockowner"
	"github.com/wzshiming/netflow/addrport"
)

type ttEntry struct {
	client, target string
	up, down       int64
}

func TestRuleWrapPacketConnAccountsSessionAsOneEntry(t *testing.T) {
	// The session is read and written through ReadFrom and WriteTo, or through the AddrPort methods netflow's relay
	// uses, see package addrport, which take the first destination unmapped as the target all the same.
	for _, viaAddrPort := range []bool{false, true} {
		t.Run(map[bool]string{false: "net.Addr", true: "AddrPort"}[viaAddrPort], func(t *testing.T) {
			testWrapPacketConnAccountsSessionAsOneEntry(t, viaAddrPort)
		})
	}
}

func testWrapPacketConnAccountsSessionAsOneEntry(t *testing.T, viaAddrPort bool) {
	readFrom := func(conn net.PacketConn, b []byte) (int, net.Addr, error) { return conn.ReadFrom(b) }
	writeTo := func(conn net.PacketConn, b []byte, to net.Addr) (int, error) { return conn.WriteTo(b, to) }
	if viaAddrPort {
		readFrom = func(conn net.PacketConn, b []byte) (int, net.Addr, error) {
			n, from, err := addrport.ReadFrom(conn, b)
			return n, net.UDPAddrFromAddrPort(from), err
		}
		writeTo = func(conn net.PacketConn, b []byte, to net.Addr) (int, error) {
			ap := to.(*net.UDPAddr).AddrPort()
			return addrport.WriteTo(conn, b, netip.AddrPortFrom(netip.AddrFrom16(ap.Addr().As16()), ap.Port()))
		}
	}
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "tun"}}, "tun", ttTUNPrefixes)
	registry.lookup = nil
	client := netip.MustParseAddrPort("198.18.0.1:50000")
	first := net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.1:53"))
	second := net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.2:443"))
	inner := &ttPacketConn{reads: make(chan ttPacket, 3)}
	ctx := proxy.WithClientAddr(context.Background(), net.UDPAddrFromAddrPort(client))
	conn := registry.Rule("tun").WrapPacketConn(ctx, inner)
	inner.reads <- ttPacket{size: 13, peer: second}
	if _, _, err := readFrom(conn, make([]byte, 64)); err != nil {
		t.Fatal(err)
	}
	if rule := registry.Snapshot().Rules[0]; len(rule.Connections) != 0 || len(rule.Targets) != 0 {
		t.Fatalf("before the first write connections %+v and targets %+v, want none", rule.Connections, rule.Targets)
	}
	for _, write := range []struct {
		size int
		to   net.Addr
	}{{3, first}, {5, second}, {2, first}} {
		if _, err := writeTo(conn, make([]byte, write.size), write.to); err != nil {
			t.Fatal(err)
		}
	}
	inner.reads <- ttPacket{size: 7, peer: first}
	inner.reads <- ttPacket{size: 11, peer: second}
	for range 2 {
		if _, _, err := readFrom(conn, make([]byte, 64)); err != nil {
			t.Fatal(err)
		}
	}
	want := ttEntry{client: client.String(), target: first.String(), up: 10, down: 18}
	rule := registry.Snapshot().Rules[0]
	if len(rule.Connections) != 1 {
		t.Fatalf("connections = %+v, want one for the session", rule.Connections)
	}
	if connection := rule.Connections[0]; (ttEntry{connection.Client, connection.Target, connection.Stats.Up, connection.Stats.Down}) != want {
		t.Fatalf("connection = %+v, want %+v", connection, want)
	}
	if connection := rule.Connections[0]; connection.Network != "udp" {
		t.Fatalf("connection network = %q, want udp", connection.Network)
	}
	if len(rule.Targets) != 1 || rule.Targets[0].Network != "udp" || rule.Targets[0].Address != want.target || rule.Targets[0].Stats.Active != 1 || rule.Targets[0].Stats.Up != want.up || rule.Targets[0].Stats.Down != want.down {
		t.Fatalf("targets = %+v, want only %s, active with %d bytes up and %d down", rule.Targets, want.target, want.up, want.down)
	}

	if err := conn.Close(); err != nil || !inner.closed {
		t.Fatalf("Close = %v, inner closed = %v; want nil and closed", err, inner.closed)
	}
	rule = registry.Snapshot().Rules[0]
	if len(rule.Connections) != 0 || rule.Targets[0].Stats.Active != 0 || rule.Targets[0].Stats.Total != 1 {
		t.Fatalf("after Close connections %+v and target %+v, want none and active 0 of total 1", rule.Connections, rule.Targets[0])
	}
}

func TestRuleWrapPacketConnResolvesUDPOwner(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "tun"}}, "tun", ttTUNPrefixes)
	client := netip.MustParseAddrPort("198.18.0.1:50000")
	want := sockowner.Process{PID: 4242, Name: "dig"}
	registry.lookup = func(context.Context, []sockowner.Socket) (map[sockowner.Socket]sockowner.Process, error) {
		return map[sockowner.Socket]sockowner.Process{
			{Network: "tcp", Addr: client}: {PID: 1, Name: "tcp"},
			{Network: "udp", Addr: netip.AddrPortFrom(netip.IPv4Unspecified(), client.Port())}: want,
		}, nil
	}
	ctx := proxy.WithClientAddr(context.Background(), net.UDPAddrFromAddrPort(client))
	conn := registry.Rule("tun").WrapPacketConn(ctx, &ttPacketConn{reads: make(chan ttPacket)})
	if _, err := conn.WriteTo([]byte("x"), net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.1:443"))); err != nil {
		t.Fatal(err)
	}
	connections := registry.Snapshot().Rules[0].Connections
	if len(connections) != 1 || connections[0].Process == nil || *connections[0].Process != want {
		t.Fatalf("connections = %+v, want one owned by the UDP socket's %+v", connections, want)
	}
}
