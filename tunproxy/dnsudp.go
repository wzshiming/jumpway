package tunproxy

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"time"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/addrport"
)

// listenPeer opens a socket of listen for the DNS server at address, an IP and port, as the conn a dns.Handler asks it
// over UDP on: see peerConn. dns.Handler.ListenPacket would open the socket itself, but it is not told the server the
// socket is for, and the servers of DNS.Direct take their sockets from another listener than the rest.
func listenPeer(ctx context.Context, listen netflow.PacketListener, address string) (net.Conn, error) {
	server, err := netip.ParseAddrPort(address)
	if err != nil {
		return nil, fmt.Errorf("dns over udp to %s: %w", address, err)
	}
	server = addrport.Unmap(server)
	network := "udp4"
	if server.Addr().Is6() {
		network = "udp6"
	}
	packet, err := listen.ListenPacket(ctx, network, ":0")
	if err != nil {
		return nil, err
	}
	return peerConn{PacketConn: packet, peer: server}, nil
}

// peerConn is a socket as the conn of its one peer, as a dialled UDP conn is: each Write goes to the peer as a datagram,
// and each Read returns a datagram from the peer, those from anywhere else dropped.
type peerConn struct {
	net.PacketConn
	peer netip.AddrPort
}

func (c peerConn) Read(p []byte) (int, error) {
	for {
		n, from, err := c.ReadFrom(p)
		if err != nil {
			return n, err
		}
		if c.from(from) {
			return n, nil
		}
	}
}

// from reports whether addr, the source of a datagram as the socket tells it, is the peer.
func (c peerConn) from(addr net.Addr) bool {
	return addrport.Of(addr) == c.peer
}

func (c peerConn) Write(p []byte) (int, error) {
	return c.WriteTo(p, net.UDPAddrFromAddrPort(c.peer))
}

func (c peerConn) RemoteAddr() net.Addr { return net.UDPAddrFromAddrPort(c.peer) }

// SetDeadline is that of the socket, as the methods of net.PacketConn and net.Conn share it.
func (c peerConn) SetDeadline(t time.Time) error { return c.PacketConn.SetDeadline(t) }
