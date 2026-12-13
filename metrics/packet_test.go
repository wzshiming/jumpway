package metrics

import (
	"context"
	"net"
	"net/netip"
	"testing"

	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/netproc"
	"golang.org/x/net/dns/dnsmessage"
)

// ttPacket is one datagram of a ttPacketConn, with its peer.
type ttPacket struct {
	size int
	peer net.Addr
}

// ttPacketConn reads the datagrams queued in reads and discards every write.
type ttPacketConn struct {
	net.PacketConn
	reads  chan ttPacket
	closed bool
}

func (c *ttPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	packet, ok := <-c.reads
	if !ok {
		return 0, nil, net.ErrClosed
	}
	return packet.size, packet.peer, nil
}

func (c *ttPacketConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	return len(p), nil
}

func (c *ttPacketConn) Close() error {
	c.closed = true
	return nil
}

type ttEntry struct {
	client, target string
	up, down       int64
}

func TestRuleWrapPacketConnAccountsSessionAsOneEntry(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "tun"}}, "tun", ttTUNPrefixes)
	registry.lookup = nil
	client := netip.MustParseAddrPort("198.18.0.1:50000")
	first := net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.1:53"))
	second := net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.2:443"))
	inner := &ttPacketConn{reads: make(chan ttPacket, 3)}
	ctx := jumpway.WithClientAddr(context.Background(), net.UDPAddrFromAddrPort(client))
	conn := registry.Rule("tun").WrapPacketConn(ctx, inner)
	inner.reads <- ttPacket{size: 13, peer: second}
	if _, _, err := conn.ReadFrom(make([]byte, 64)); err != nil {
		t.Fatal(err)
	}
	if rule := registry.Snapshot().Rules[0]; len(rule.Connections) != 0 || len(rule.Targets) != 0 {
		t.Fatalf("before the first write connections %+v and targets %+v, want none", rule.Connections, rule.Targets)
	}
	for _, write := range []struct {
		size int
		to   net.Addr
	}{{3, first}, {5, second}, {2, first}} {
		if _, err := conn.WriteTo(make([]byte, write.size), write.to); err != nil {
			t.Fatal(err)
		}
	}
	inner.reads <- ttPacket{size: 7, peer: first}
	inner.reads <- ttPacket{size: 11, peer: second}
	for range 2 {
		if _, _, err := conn.ReadFrom(make([]byte, 64)); err != nil {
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
	want := netproc.Process{PID: 4242, Name: "dig"}
	registry.lookup = func(context.Context) (map[netproc.Socket]netproc.Process, error) {
		return map[netproc.Socket]netproc.Process{
			{Network: "tcp", Addr: client}: {PID: 1, Name: "tcp"},
			{Network: "udp", Addr: netip.AddrPortFrom(netip.IPv4Unspecified(), client.Port())}: want,
		}, nil
	}
	ctx := jumpway.WithClientAddr(context.Background(), net.UDPAddrFromAddrPort(client))
	conn := registry.Rule("tun").WrapPacketConn(ctx, &ttPacketConn{reads: make(chan ttPacket)})
	if _, err := conn.WriteTo([]byte("x"), net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.1:443"))); err != nil {
		t.Fatal(err)
	}
	connections := registry.Snapshot().Rules[0].Connections
	if len(connections) != 1 || connections[0].Process == nil || *connections[0].Process != want {
		t.Fatalf("connections = %+v, want one owned by the UDP socket's %+v", connections, want)
	}
}

func TestRegistryNamesTargetsByDNSReplies(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "tun"}}, "tun", ttTUNPrefixes)
	registry.lookup = nil
	name := dnsmessage.MustNewName("Example.COM.")
	reply, err := (&dnsmessage.Message{
		Header:    dnsmessage.Header{Response: true},
		Questions: []dnsmessage.Question{{Name: name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}},
		Answers: []dnsmessage.Resource{
			{Header: dnsmessage.ResourceHeader{Name: name, Class: dnsmessage.ClassINET}, Body: &dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName("edge.example.net.")}},
			{Header: dnsmessage.ResourceHeader{Name: name, Class: dnsmessage.ClassINET}, Body: &dnsmessage.AResource{A: [4]byte{192, 0, 2, 80}}},
			{Header: dnsmessage.ResourceHeader{Name: name, Class: dnsmessage.ClassINET}, Body: &dnsmessage.AAAAResource{AAAA: netip.MustParseAddr("2001:db8::80").As16()}},
		},
	}).Pack()
	if err != nil {
		t.Fatal(err)
	}
	registry.RecordDNS(reply)
	registry.RecordDNS([]byte("not dns"))
	ctx := jumpway.WithClientAddr(context.Background(), net.UDPAddrFromAddrPort(netip.MustParseAddrPort("198.18.0.1:50000")))
	for _, target := range []string{"192.0.2.80:443", "[2001:db8::80]:443", "192.0.2.81:443"} {
		conn := registry.Rule("tun").WrapPacketConn(ctx, &ttPacketConn{reads: make(chan ttPacket)})
		if _, err := conn.WriteTo([]byte("x"), net.UDPAddrFromAddrPort(netip.MustParseAddrPort(target))); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]string{"192.0.2.80:443": "example.com", "[2001:db8::80]:443": "example.com", "192.0.2.81:443": ""}
	rule := registry.Snapshot().Rules[0]
	for _, connection := range rule.Connections {
		if connection.Host != want[connection.Target] {
			t.Errorf("connection to %s has host %q, want %q", connection.Target, connection.Host, want[connection.Target])
		}
	}
	for _, target := range rule.Targets {
		if target.Host != want[target.Address] {
			t.Errorf("target %s has host %q, want %q", target.Address, target.Host, want[target.Address])
		}
	}
	if len(rule.Connections) != 3 || len(rule.Targets) != 3 {
		t.Fatalf("connections %+v and targets %+v, want three each", rule.Connections, rule.Targets)
	}
}

func TestRegistryDisconnectClosesPacketConn(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "tun"}}, "", nil)
	inner := &ttPacketConn{reads: make(chan ttPacket)}
	conn := registry.Rule("tun").WrapPacketConn(context.Background(), inner)
	if _, err := conn.WriteTo([]byte("x"), net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.1:53"))); err != nil {
		t.Fatal(err)
	}
	connections := registry.Snapshot().Rules[0].Connections
	if len(connections) != 1 {
		t.Fatalf("connections = %+v, want one", connections)
	}
	if err := registry.Disconnect(connections[0].ID); err != nil || !inner.closed {
		t.Fatalf("Disconnect = %v, inner closed = %v; want nil and closed", err, inner.closed)
	}
	if connections := registry.Snapshot().Rules[0].Connections; len(connections) != 0 {
		t.Fatalf("connections after Disconnect = %+v, want none", connections)
	}
}
