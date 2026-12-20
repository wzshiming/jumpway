package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/netflow/addrport"
	"github.com/wzshiming/permuteproxy"
)

// Epoch tells the times apart between which the sockets of a base leave this machine another way: a hop may carry
// all its connections over one it keeps, as those of ssh and quic do, whose socket a capture that came up since takes.
// A hop built at an epoch before the current one takes no new connection: another one is built in its place, for the
// dials that wait for the old one as well. Its zero value is the first epoch.
type Epoch struct {
	mu    sync.Mutex
	count uint64
	ended chan struct{}
}

// Next ends the current epoch.
func (e *Epoch) Next() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.count++
	if e.ended != nil {
		close(e.ended)
		e.ended = nil
	}
}

// current is the current epoch and a channel that closes once it ended; a nil Epoch never ends.
func (e *Epoch) current() (uint64, <-chan struct{}) {
	if e == nil {
		return 0, nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ended == nil {
		e.ended = make(chan struct{})
	}
	return e.count, e.ended
}

// hopStall is how long a hop may leave a dial waiting while it completes no other before a new hop takes its place:
// one whose shared connection never comes up or never answers would keep every connection to come waiting as well.
// It is more than the 15 seconds the first hop has to connect.
const hopStall = 20 * time.Second

// hop is a built hop of a balancer and what it still carries. Its fields after stale are guarded by the mutex of
// the balancer.
type hop struct {
	bridge.Dialer
	closer io.Closer
	epoch  uint64
	// stale closes once the epoch of the hop ended.
	stale <-chan struct{}
	// answered is when the hop last completed a dial, or failed one.
	answered time.Time
	// held counts the dials under way and what they opened, until each is closed. A retired hop is closed once it
	// holds nothing: what it carries may well go on.
	held    int
	retired bool
}

// newHop builds the client of the proxy URL address over previous. A previous that cannot bind datagram sockets leaves
// those of the client to the system.
func newHop(previous bridge.Dialer, address string) (permuteproxy.Network, error) {
	uri, err := permuteproxy.ParseURI(address)
	if err != nil {
		return nil, err
	}
	engine := permuteproxy.ClientEngine{Base: hopBase{previous}}
	if _, ok := previous.(bridge.ListenPacketConfig); ok {
		engine.Local = engine.Base
	}
	return engine.Client(uri)
}

// hopBase is the dialer before a hop as the network the hop is reached over.
type hopBase struct{ bridge.Dialer }

func (b hopBase) Listen(ctx context.Context, network, address string) (net.Listener, error) {
	listen, ok := b.Dialer.(bridge.ListenConfig)
	if !ok {
		return nil, fmt.Errorf("%T could not listen: %w", b.Dialer, permuteproxy.ErrUnsupported)
	}
	return listen.Listen(ctx, network, address)
}

func (b hopBase) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	listen, ok := b.Dialer.(bridge.ListenPacketConfig)
	if !ok {
		return nil, fmt.Errorf("%T could not listen packet: %w", b.Dialer, permuteproxy.ErrUnsupported)
	}
	return listen.ListenPacket(ctx, network, address)
}

// holdConn is inner, a net.PacketConn too when inner can address any destination, which calls release once closed.
func holdConn(inner net.Conn, release func()) net.Conn {
	held := &heldConn{Conn: inner, release: sync.OnceFunc(release)}
	if _, connected := inner.(*net.UDPConn); connected {
		return held
	}
	if packet, ok := inner.(net.PacketConn); ok {
		return &heldFullConeConn{heldConn: held, packets: packets{packet}}
	}
	return held
}

type heldConn struct {
	net.Conn
	release func()
}

func (c *heldConn) Close() error {
	defer c.release()
	return c.Conn.Close()
}

func (c *heldConn) CloseWrite() error {
	if closer, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return closer.CloseWrite()
	}
	return errors.ErrUnsupported
}

// RelayConn returns the conn it holds the hop for, which its reads, writes, deadlines and copies go to.
func (c *heldConn) RelayConn() net.Conn { return c.Conn }

type heldFullConeConn struct {
	*heldConn
	packets
}

// packets are the datagrams of a net.PacketConn, read and written with a netip.AddrPort too, see package addrport.
type packets struct{ inner net.PacketConn }

func (p packets) ReadFrom(b []byte) (int, net.Addr, error) { return p.inner.ReadFrom(b) }

func (p packets) WriteTo(b []byte, addr net.Addr) (int, error) { return p.inner.WriteTo(b, addr) }

func (p packets) ReadFromAddrPort(b []byte) (int, netip.AddrPort, error) {
	return addrport.ReadFrom(p.inner, b)
}

func (p packets) WriteToAddrPort(b []byte, addr netip.AddrPort) (int, error) {
	return addrport.WriteTo(p.inner, b, addr)
}

type heldPacketConn struct {
	net.PacketConn
	packets
	release func()
}

func holdPacketConn(inner net.PacketConn, release func()) net.PacketConn {
	return &heldPacketConn{PacketConn: inner, packets: packets{inner}, release: sync.OnceFunc(release)}
}

func (c *heldPacketConn) ReadFrom(b []byte) (int, net.Addr, error) { return c.packets.ReadFrom(b) }

func (c *heldPacketConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	return c.packets.WriteTo(b, addr)
}

func (c *heldPacketConn) Close() error {
	defer c.release()
	return c.PacketConn.Close()
}

// heldListener holds the hop for the listener and, with hold, for each conn it accepts, which may outlive it.
type heldListener struct {
	net.Listener
	hold    func() (release func())
	release func()
}

func (l *heldListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return holdConn(conn, l.hold()), nil
}

func (l *heldListener) Close() error {
	defer l.release()
	return l.Listener.Close()
}
