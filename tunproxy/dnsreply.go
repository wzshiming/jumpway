package tunproxy

import (
	"net"
	"net/netip"

	"github.com/wzshiming/netflow/addrport"
)

// fromDNSPort reports whether addr, the source of a datagram to a client, is port 53.
func fromDNSPort(addr netip.AddrPort) bool {
	return addr.IsValid() && addr.Port() == 53
}

// The UDP session wrappers below take the address of a datagram as a netip.AddrPort as well, with the
// ReadFromAddrPort and WriteToAddrPort netflow's relay looks for, see package addrport, so that the datagrams of a
// session they wrap pass through without a *net.UDPAddr allocated and printed for each.

// dnsReplyConn is a UDP session that hands reply each datagram it writes from port 53.
type dnsReplyConn struct {
	net.Conn
	packet net.PacketConn
	reply  func([]byte)
}

func (c dnsReplyConn) ReadFrom(p []byte) (int, net.Addr, error) {
	return c.packet.ReadFrom(p)
}

func (c dnsReplyConn) ReadFromAddrPort(p []byte) (int, netip.AddrPort, error) {
	return addrport.ReadFrom(c.packet, p)
}

func (c dnsReplyConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	if fromDNSPort(addrport.Of(addr)) {
		c.reply(p)
	}
	return c.packet.WriteTo(p, addr)
}

func (c dnsReplyConn) WriteToAddrPort(p []byte, addr netip.AddrPort) (int, error) {
	if fromDNSPort(addr) {
		c.reply(p)
	}
	return addrport.WriteTo(c.packet, p, addr)
}

// dnsFilterPacketConn is a UDP session whose datagrams from port 53 to its client pass through filter.
type dnsFilterPacketConn struct {
	net.Conn
	packet net.PacketConn
	filter func([]byte) []byte
}

func (c dnsFilterPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	return c.packet.ReadFrom(p)
}

func (c dnsFilterPacketConn) ReadFromAddrPort(p []byte) (int, netip.AddrPort, error) {
	return addrport.ReadFrom(c.packet, p)
}

func (c dnsFilterPacketConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	if fromDNSPort(addrport.Of(addr)) {
		if _, err := c.packet.WriteTo(c.filter(p), addr); err != nil {
			return 0, err
		}
		return len(p), nil
	}
	return c.packet.WriteTo(p, addr)
}

func (c dnsFilterPacketConn) WriteToAddrPort(p []byte, addr netip.AddrPort) (int, error) {
	if fromDNSPort(addr) {
		if _, err := addrport.WriteTo(c.packet, c.filter(p), addr); err != nil {
			return 0, err
		}
		return len(p), nil
	}
	return addrport.WriteTo(c.packet, p, addr)
}
