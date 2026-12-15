package tunproxy

import "net"

// dnsReplyConn is a UDP session that hands reply each datagram it writes from port 53.
type dnsReplyConn struct {
	net.Conn
	packet net.PacketConn
	reply  func([]byte)
}

func (c dnsReplyConn) ReadFrom(p []byte) (int, net.Addr, error) {
	return c.packet.ReadFrom(p)
}

func (c dnsReplyConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	if addr != nil {
		if _, port, err := net.SplitHostPort(addr.String()); err == nil && port == "53" {
			c.reply(p)
		}
	}
	return c.packet.WriteTo(p, addr)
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

func (c dnsFilterPacketConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	if addr != nil {
		if _, port, err := net.SplitHostPort(addr.String()); err == nil && port == "53" {
			if _, err := c.packet.WriteTo(c.filter(p), addr); err != nil {
				return 0, err
			}
			return len(p), nil
		}
	}
	return c.packet.WriteTo(p, addr)
}
