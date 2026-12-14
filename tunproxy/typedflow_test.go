package tunproxy

import (
	"errors"
	"net"
	"net/netip"

	"github.com/wzshiming/netflow"
)

// ttAccepter is a fake flow that hands its conn over through Accept, whatever its network.
type ttAccepter interface {
	netflow.Flow
	Accept() (net.Conn, error)
}

// ttTyped is f as the TCPFlow or UDPFlow of its network, which the handlers take a flow as.
func ttTyped(f ttAccepter) netflow.Flow {
	switch f.Network() {
	case "tcp":
		return ttTypedTCPFlow{f}
	case "udp":
		return ttTypedUDPFlow{f}
	}
	return f
}

type ttTypedTCPFlow struct{ ttAccepter }

func (f ttTypedTCPFlow) AcceptTCP() (netflow.TCPConn, error) {
	conn, err := f.Accept()
	if err != nil {
		return nil, err
	}
	return ttTypedTCPConn{conn}, nil
}

func (f ttTypedTCPFlow) Drop()                        { f.Reject() }
func (f ttTypedTCPFlow) RejectICMP(netflow.ICMPError) { f.Reject() }

type ttTypedTCPConn struct{ net.Conn }

func (c ttTypedTCPConn) CloseWrite() error {
	if closer, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return closer.CloseWrite()
	}
	return errors.ErrUnsupported
}

func (c ttTypedTCPConn) Reset() error { return c.Close() }

type ttTypedUDPFlow struct{ ttAccepter }

func (f ttTypedUDPFlow) AcceptUDP() (netflow.UDPConn, error) {
	conn, err := f.Accept()
	if err != nil {
		return nil, err
	}
	packet, ok := conn.(net.PacketConn)
	if !ok {
		conn.Close()
		return nil, errors.New("the conn of a UDP flow is no net.PacketConn")
	}
	return ttTypedUDPConn{Conn: conn, packet: packet}, nil
}

func (f ttTypedUDPFlow) RejectICMP(netflow.ICMPError) { f.Reject() }

type ttTypedUDPConn struct {
	net.Conn
	packet net.PacketConn
}

func (c ttTypedUDPConn) ReadFrom(b []byte) (int, net.Addr, error) { return c.packet.ReadFrom(b) }
func (c ttTypedUDPConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	return c.packet.WriteTo(b, addr)
}
func (ttTypedUDPConn) WriteICMPTo(netflow.ICMPError, netip.AddrPort) error {
	return errors.ErrUnsupported
}

// ttUntyped is the conn ttTyped wrapped, or conn itself.
func ttUntyped(conn net.Conn) net.Conn {
	switch c := conn.(type) {
	case ttTypedTCPConn:
		return c.Conn
	case ttTypedUDPConn:
		return c.Conn
	}
	return conn
}
