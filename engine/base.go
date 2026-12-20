package engine

import (
	"context"
	"errors"
	"net"
	"os"
	"sync"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/permuteproxy"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
	"github.com/wzshiming/tun/bypass"
)

// localNetwork reaches the networks of this machine by name, as cmd runs the commands of cmd: and nc: hops.
var localNetwork = chain.Local

// directBase is the first-hop base without a TUN; its net.Dialer connects a udp conn to its peer, as chain.Local does not.
var directBase permuteproxy.Network = localBase{Network: localNetwork, dialer: &net.Dialer{}, packet: localNetwork}

// dialTimeout bounds each dial of tcp or udp from this machine, the first hop of a rule: a target or a hop that drops
// the SYN would otherwise keep the dial for as long as the system tries, over two minutes on Linux, for each retry.
// The dialers of localBase use ctx for the dial alone, so the conn outlives it.
const dialTimeout = 15 * time.Second

// localBase dials tcp and udp through dialer, each within dialTimeout, and opens udp sockets through packet; stream
// listens and every other network, such as cmd, go to Network.
type localBase struct {
	permuteproxy.Network
	dialer bridge.Dialer
	packet bridge.ListenPacketConfig
}

func (base localBase) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	switch network {
	case "tcp", "tcp4", "tcp6", "udp", "udp4", "udp6":
		ctx, cancel := context.WithTimeout(ctx, dialTimeout)
		defer cancel()
		return base.dialer.DialContext(ctx, network, address)
	}
	return base.Network.DialContext(ctx, network, address)
}

func (base localBase) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	switch network {
	case "udp", "udp4", "udp6":
		return base.packet.ListenPacket(ctx, network, address)
	}
	return base.Network.ListenPacket(ctx, network, address)
}

// newDirectUDP gives each UDP session one socket, bound outside the TUN when its first destination is among the routes
// routes returns then.
var newDirectUDP = func(routes func() netset.Prefixes) netflow.PacketListener {
	return bypass.NewPacketListener(routes)
}

// directUDP opens the sockets of direct UDP sessions: policy's own while a TPROXY capture runs, else one per session bound out of the TUN's routes.
func (policy rulePolicy) directUDP() netflow.PacketListener {
	if policy.packet != nil {
		return policy.packet
	}
	routes := policy.routes
	if routes == nil {
		routes = func() netset.Prefixes { return netset.Prefixes{} }
	}
	return newDirectUDP(routes)
}

// splitBase is the first-hop base while the TUN and the TPROXY capture run side by side: its dials and packet sockets
// go through escape, whose sockets are marked out of the capture and, to the routes of the TUN, bound off it, see
// config.TUNRoutesSet; while the helper does not run, as before it comes up, they are bound out of the TUN whose
// routes routes returns, as bypassBase's are. The listen config of direct UDP is the same.
func splitBase(escape *tproxyelevated.Escape, routes func() netset.Prefixes) (permuteproxy.Network, netflow.PacketListener) {
	if !tunSupported {
		return tproxyBase(escape)
	}
	split := splitEscape{escape: escape, dialer: newBypassDialer(routes), packet: newDirectUDP(routes)}
	return localBase{Network: localNetwork, dialer: split, packet: split}, split
}

// splitEscape opens sockets through escape while its helper runs, and through dialer and packet otherwise.
type splitEscape struct {
	escape *tproxyelevated.Escape
	dialer bridge.Dialer
	packet netflow.PacketListener
}

func (s splitEscape) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if s.escape.Relayed() {
		return s.escape.DialContext(ctx, network, address)
	}
	return s.dialer.DialContext(ctx, network, address)
}

// ListenPacket returns a session whose socket opens at its first datagram, through escape for that datagram's
// destination while its helper runs, so that the helper binds it off the TUN when the TUN routes the destination, and
// through packet otherwise.
func (s splitEscape) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	if !s.escape.Relayed() {
		return s.packet.ListenPacket(ctx, network, address)
	}
	switch network {
	case "udp", "udp4", "udp6":
	default:
		return nil, &net.OpError{Op: "listen", Net: network, Err: net.UnknownNetworkError(network)}
	}
	return &escapePacketConn{ctx: context.WithoutCancel(ctx), split: s, network: network, address: address, opened: make(chan struct{})}, nil
}

// escapePacketConn is a UDP session of splitEscape, whose socket opens at its first datagram; later datagrams to other
// destinations go out the same socket, as one full cone mapping. Until then LocalAddr is the zero UDP address and
// ReadFrom waits for the socket, for Close or for its read deadline.
type escapePacketConn struct {
	ctx              context.Context
	split            splitEscape
	network, address string

	mu                          sync.Mutex
	conn                        net.PacketConn
	closed                      bool
	readDeadline, writeDeadline time.Time
	// opened is closed once conn is set or the session closed.
	opened chan struct{}
}

// open opens the socket for the first datagram, to destination; c.mu is held.
func (c *escapePacketConn) open(destination net.Addr) error {
	var (
		conn net.PacketConn
		err  error
	)
	if c.split.escape.Relayed() {
		conn, err = c.split.escape.ListenPacketTo(c.ctx, c.network, c.address, destination.String())
	} else {
		// The helper stopped: no capture to escape any more.
		conn, err = c.split.packet.ListenPacket(c.ctx, c.network, c.address)
	}
	if err != nil {
		return err
	}
	if err := conn.SetReadDeadline(c.readDeadline); err != nil {
		conn.Close()
		return err
	}
	if err := conn.SetWriteDeadline(c.writeDeadline); err != nil {
		conn.Close()
		return err
	}
	c.conn = conn
	close(c.opened)
	return nil
}

func (c *escapePacketConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return 0, &net.OpError{Op: "write", Net: c.network, Addr: addr, Err: net.ErrClosed}
	}
	if c.conn == nil {
		if addr == nil {
			c.mu.Unlock()
			return 0, &net.OpError{Op: "write", Net: c.network, Err: errors.New("no destination")}
		}
		if err := c.open(addr); err != nil {
			c.mu.Unlock()
			return 0, err
		}
	}
	conn := c.conn
	c.mu.Unlock()
	return conn.WriteTo(p, addr)
}

func (c *escapePacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	c.mu.Lock()
	deadline := c.readDeadline
	c.mu.Unlock()
	var timeout <-chan time.Time
	if !deadline.IsZero() {
		timer := time.NewTimer(time.Until(deadline))
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case <-c.opened:
	case <-timeout:
		return 0, nil, &net.OpError{Op: "read", Net: c.network, Err: os.ErrDeadlineExceeded}
	}
	c.mu.Lock()
	conn, closed := c.conn, c.closed
	c.mu.Unlock()
	if closed || conn == nil {
		return 0, nil, &net.OpError{Op: "read", Net: c.network, Err: net.ErrClosed}
	}
	return conn.ReadFrom(p)
}

func (c *escapePacketConn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	if c.conn == nil {
		close(c.opened)
		return nil
	}
	return c.conn.Close()
}

func (c *escapePacketConn) LocalAddr() net.Addr {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return &net.UDPAddr{}
	}
	return c.conn.LocalAddr()
}

func (c *escapePacketConn) SetDeadline(t time.Time) error {
	return errors.Join(c.SetReadDeadline(t), c.SetWriteDeadline(t))
}

// SetReadDeadline sets the read deadline of the socket, or of the socket to come; a ReadFrom that already waits for
// the socket keeps the deadline it started with.
func (c *escapePacketConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.readDeadline = t
	if c.conn == nil {
		return nil
	}
	return c.conn.SetReadDeadline(t)
}

func (c *escapePacketConn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writeDeadline = t
	if c.conn == nil {
		return nil
	}
	return c.conn.SetWriteDeadline(t)
}
