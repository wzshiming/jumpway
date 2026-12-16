package tunproxy

import (
	"net"
	"net/netip"
	"testing"

	"github.com/wzshiming/netflow/addrport"
)

// ttPacket is the PacketConn of a UDP flow, as netflow's conns are: it takes the address of a datagram as an
// AddrPort, and records the last datagram written.
type ttPacket struct {
	net.Conn
	written []byte
	to      netip.AddrPort
}

func (p *ttPacket) ReadFrom([]byte) (int, net.Addr, error) { return 0, nil, nil }
func (p *ttPacket) WriteTo(b []byte, addr net.Addr) (int, error) {
	return p.WriteToAddrPort(b, addrport.Of(addr))
}
func (p *ttPacket) ReadFromAddrPort([]byte) (int, netip.AddrPort, error) {
	return 0, netip.AddrPort{}, nil
}
func (p *ttPacket) WriteToAddrPort(b []byte, addr netip.AddrPort) (int, error) {
	p.written, p.to = b, addr
	return len(b), nil
}

func TestDNSWrappersKeepTheAddrPortMethods(t *testing.T) {
	type addrPortConn interface {
		ReadFromAddrPort([]byte) (int, netip.AddrPort, error)
		WriteToAddrPort([]byte, netip.AddrPort) (int, error)
	}
	packet := &ttPacket{}
	for _, conn := range []net.PacketConn{
		dnsReplyConn{Conn: packet, packet: packet},
		dnsFilterPacketConn{Conn: packet, packet: packet},
	} {
		if _, ok := conn.(addrPortConn); !ok {
			t.Errorf("%T has not the AddrPort methods netflow's relay reads and writes datagrams with", conn)
		}
	}
}

func TestDNSWrappersSeeOnlyPort53(t *testing.T) {
	for _, tc := range []struct {
		from netip.AddrPort
		dns  bool
	}{
		{netip.MustParseAddrPort("8.8.8.8:53"), true},
		{netip.MustParseAddrPort("[2001:db8::1]:53"), true},
		{netip.MustParseAddrPort("[::ffff:8.8.8.8]:53"), true},
		{netip.MustParseAddrPort("8.8.8.8:5353"), false},
		{netip.MustParseAddrPort("8.8.8.8:443"), false},
	} {
		packet := &ttPacket{}
		var replies int
		reply := dnsReplyConn{Conn: packet, packet: packet, reply: func([]byte) { replies++ }}
		filter := dnsFilterPacketConn{Conn: reply, packet: reply, filter: func([]byte) []byte { return []byte("filtered") }}

		for _, write := range []func() (int, error){
			func() (int, error) { return addrport.WriteTo(filter, []byte("reply"), tc.from) },
			func() (int, error) { return filter.WriteTo([]byte("reply"), net.UDPAddrFromAddrPort(tc.from)) },
		} {
			replies = 0
			if n, err := write(); err != nil || n != len("reply") {
				t.Fatalf("%v: write = %d, %v", tc.from, n, err)
			}
			want := "reply"
			if tc.dns {
				want = "filtered"
			}
			if string(packet.written) != want || addrport.Unmap(packet.to) != addrport.Unmap(tc.from) {
				t.Errorf("%v: wrote %q to %v, want %q", tc.from, packet.written, packet.to, want)
			}
			if wantReplies := map[bool]int{true: 1}[tc.dns]; replies != wantReplies {
				t.Errorf("%v: DNSReply saw %d replies, want %d", tc.from, replies, wantReplies)
			}
		}
	}
}

func BenchmarkDNSWrappersWrite(b *testing.B) {
	packet := &ttPacket{}
	reply := dnsReplyConn{Conn: packet, packet: packet, reply: func([]byte) {}}
	// As the relay holds it: in an interface, once.
	var filter net.PacketConn = dnsFilterPacketConn{Conn: reply, packet: reply, filter: func(p []byte) []byte { return p }}
	payload := make([]byte, 1200)
	to := netip.MustParseAddrPort("203.0.113.7:443")
	b.ReportAllocs()
	for b.Loop() {
		_, _ = addrport.WriteTo(filter, payload, to)
	}
}
