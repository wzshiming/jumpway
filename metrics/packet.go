package metrics

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wzshiming/netflow/addrport"
)

// WrapPacketConn accounts a UDP session's socket as one connection of the rule from the client in ctx, from its first
// WriteTo, whose destination is its target, until Close.
func (r *Rule) WrapPacketConn(ctx context.Context, inner net.PacketConn) net.PacketConn {
	return &packetConn{PacketConn: inner, rule: r, client: clientAddr(ctx), network: clientNetwork(ctx)}
}

type packetConn struct {
	net.PacketConn
	rule    *Rule
	client  string
	network string

	// counts is set once, by the first packet written, so that each packet after reads it without taking mu.
	counts atomic.Pointer[packetCounts]
	// mu orders the first packet written with Close, so that a session closed before it starts never does.
	mu     sync.Mutex
	closed bool

	once sync.Once
	err  error
}

// packetCounts are the entries a UDP session counts in once started.
type packetCounts struct {
	count      *counter
	generation uint64
	// id is the session's live connection and liveCount its counter, both absent when the rule was replaced.
	id        uint64
	liveCount *counter
}

func (c *packetConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	c.open(func() string {
		if udp, ok := addr.(*net.UDPAddr); ok {
			return addrport.Unmap(udp.AddrPort()).String()
		}
		return addr.String()
	})
	size, err := c.PacketConn.WriteTo(p, addr)
	c.record(size, false)
	return size, err
}

// WriteToAddrPort writes as WriteTo does, without a *net.UDPAddr for addr; see package addrport.
func (c *packetConn) WriteToAddrPort(p []byte, addr netip.AddrPort) (int, error) {
	c.open(func() string { return addrport.Unmap(addr).String() })
	size, err := addrport.WriteTo(c.PacketConn, p, addr)
	c.record(size, false)
	return size, err
}

func (c *packetConn) ReadFrom(p []byte) (int, net.Addr, error) {
	size, addr, err := c.PacketConn.ReadFrom(p)
	c.record(size, true)
	return size, addr, err
}

// ReadFromAddrPort reads as ReadFrom does, without a *net.UDPAddr for the source; see package addrport.
func (c *packetConn) ReadFromAddrPort(p []byte) (int, netip.AddrPort, error) {
	size, addr, err := addrport.ReadFrom(c.PacketConn, p)
	c.record(size, true)
	return size, addr, err
}

// open starts the session's entries with the address target returns as target, unless started or closed.
func (c *packetConn) open(target func() string) {
	if c.counts.Load() != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.counts.Load() != nil || c.closed {
		return
	}
	address := target()
	registry := c.rule.registry
	registry.mu.Lock()
	defer registry.mu.Unlock()
	path := c.rule.path(c.rule.exit(), nil)
	var via string
	if len(path) != 0 {
		via = endpoint(path[0].URL)
	}
	counts := &packetCounts{count: c.rule.target(targetKey{network: "udp", address: address, via: via})}
	counts.generation = counts.count.open()
	entry := &liveConn{
		rule:          c.rule,
		network:       "udp",
		client:        c.client,
		clientNetwork: transport(c.network),
		target:        address,
		via:           via,
		path:          path,
		started:       time.Now(),
		conn:          c,
	}
	if registry.addLive(entry) {
		counts.id, counts.liveCount = entry.id, entry.count
	}
	c.counts.Store(counts)
}

// record counts size bytes read from or written to the socket; what it writes goes up, to the target.
func (c *packetConn) record(size int, read bool) {
	if size <= 0 {
		return
	}
	counts := c.counts.Load()
	if counts == nil {
		return
	}
	up := !read
	now := transferNow()
	counts.count.addBytes(up, int64(size), now)
	if counts.liveCount != nil {
		counts.liveCount.addBytes(up, int64(size), now)
	}
}

func (c *packetConn) Close() error {
	c.once.Do(func() {
		c.err = c.PacketConn.Close()
		c.mu.Lock()
		defer c.mu.Unlock()
		c.closed = true
		counts := c.counts.Load()
		if counts == nil {
			return
		}
		registry := c.rule.registry
		registry.mu.Lock()
		defer registry.mu.Unlock()
		counts.count.close(counts.generation)
		if counts.liveCount != nil {
			delete(registry.live, counts.id)
		}
	})
	return c.err
}
