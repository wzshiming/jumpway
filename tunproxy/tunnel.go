package tunproxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"sync"
	"time"

	"github.com/wzshiming/netflow"
)

// splitTunnels returns the listener of the sockets of UDP sessions that send through a socket of inner until the
// session sends a datagram of a VPN tunnel, and from then on through one of direct: the transport of a VPN, such as
// the WireGuard tunnels of Tailscale and their disco messages, is the VPN's own and has to leave the machine as it
// is; sent through a way that may itself go over the VPN, it would wait for itself.
// A socket is opened at the first datagram, so a session that only ever sends tunnel datagrams needs nothing of
// inner, which may refuse UDP altogether.
func splitTunnels(inner, direct netflow.PacketListener) netflow.PacketListener {
	return tunnelSplit{inner: inner, direct: direct}
}

type tunnelSplit struct{ inner, direct netflow.PacketListener }

func (s tunnelSplit) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	return &tunnelConn{ctx: ctx, network: network, address: address, split: s, ready: make(chan struct{}), done: make(chan struct{})}, nil
}

// tunnelConn is a socket of a session of splitTunnels.
type tunnelConn struct {
	ctx              context.Context
	network, address string
	split            tunnelSplit

	// ready is closed once pc is first set, done once the conn is closed.
	ready, done chan struct{}

	mu     sync.Mutex
	pc     net.PacketConn
	tunnel bool
	closed bool
}

// WriteTo sends b through the socket of the session, opening it first, or that of direct once b is a tunnel datagram.
func (c *tunnelConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	pc, err := c.socket(isTunnelDatagram(b))
	if err != nil {
		return 0, err
	}
	return pc.WriteTo(b, addr)
}

// socket returns the socket to send through: the one open unless it is inner's and tunnel asks for direct's.
// A session that cannot open direct's keeps the socket it has.
func (c *tunnelConn) socket(tunnel bool) (net.PacketConn, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, net.ErrClosed
	}
	if c.pc != nil && (c.tunnel || !tunnel) {
		return c.pc, nil
	}
	listener := c.split.inner
	if tunnel {
		listener = c.split.direct
	}
	pc, err := listener.ListenPacket(c.ctx, c.network, c.address)
	if err != nil {
		if c.pc != nil {
			return c.pc, nil
		}
		return nil, err
	}
	old := c.pc
	c.pc, c.tunnel = pc, tunnel
	if old == nil {
		close(c.ready)
	} else {
		// A read on it returns, and goes on with pc.
		old.Close()
	}
	return pc, nil
}

func (c *tunnelConn) current() net.PacketConn {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pc
}

// ReadFrom reads from the socket of the session once one is open, following it to direct's.
func (c *tunnelConn) ReadFrom(b []byte) (int, net.Addr, error) {
	select {
	case <-c.ready:
	case <-c.done:
		return 0, nil, net.ErrClosed
	}
	for {
		pc := c.current()
		n, addr, err := pc.ReadFrom(b)
		if err != nil {
			c.mu.Lock()
			moved := !c.closed && c.pc != pc
			c.mu.Unlock()
			if moved {
				continue
			}
		}
		return n, addr, err
	}
}

func (c *tunnelConn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return net.ErrClosed
	}
	c.closed = true
	close(c.done)
	if c.pc != nil {
		return c.pc.Close()
	}
	return nil
}

func (c *tunnelConn) LocalAddr() net.Addr {
	if pc := c.current(); pc != nil {
		return pc.LocalAddr()
	}
	return &net.UDPAddr{}
}

func (c *tunnelConn) SetDeadline(t time.Time) error {
	if pc := c.current(); pc != nil {
		return pc.SetDeadline(t)
	}
	return nil
}

func (c *tunnelConn) SetReadDeadline(t time.Time) error {
	if pc := c.current(); pc != nil {
		return pc.SetReadDeadline(t)
	}
	return nil
}

func (c *tunnelConn) SetWriteDeadline(t time.Time) error {
	if pc := c.current(); pc != nil {
		return pc.SetWriteDeadline(t)
	}
	return nil
}

// discoMagic starts the disco messages of Tailscale, which find the paths of its WireGuard tunnels: "TS💬".
var discoMagic = []byte("TS\xf0\x9f\x92\xac")

// isTunnelDatagram reports whether b is a WireGuard message, by its type, its three reserved zero bytes and the length
// of its type, or a disco message of Tailscale.
func isTunnelDatagram(b []byte) bool {
	if bytes.HasPrefix(b, discoMagic) {
		return true
	}
	if len(b) < 4 || b[1] != 0 || b[2] != 0 || b[3] != 0 {
		return false
	}
	switch binary.LittleEndian.Uint32(b) {
	case 1: // handshake initiation
		return len(b) == 148
	case 2: // handshake response
		return len(b) == 92
	case 3: // cookie reply
		return len(b) == 64
	case 4: // transport data: a header of 16 bytes, then the payload padded to 16 bytes and its tag of 16
		return len(b) >= 32 && (len(b)-16)%16 == 0
	}
	return false
}
