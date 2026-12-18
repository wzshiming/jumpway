package fakeip

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/addrport"
)

// DomainDialer dials through d, the address of a dial to a fake address of the pool replaced first: over TCP with its
// domain, which the far side of a way resolves, over UDP with a real address of it, see RealDialer, whose replies come
// from that address. A dial to an address no domain holds fails with ErrUnknown. pool returns the pool of the moment,
// nil for none, which leaves every address as it is.
func DomainDialer(d netflow.Dialer, pool func() *Pool) netflow.Dialer {
	return &domainDialer{dialer: d, pool: pool}
}

// domainDialer is a pointer, as a dialer of a base compares, which a func would not.
type domainDialer struct {
	dialer netflow.Dialer
	pool   func() *Pool
}

func (d *domainDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	p, target, ok := fakeTarget(d.pool, address)
	if !ok {
		return d.dialer.DialContext(ctx, network, address)
	}
	if strings.HasPrefix(network, "udp") {
		return dialReal(ctx, d.dialer, p, network, target)
	}
	domain, ok := p.Domain(target.Addr())
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknown, target.Addr())
	}
	return d.dialer.DialContext(ctx, network, net.JoinHostPort(domain, strconv.Itoa(int(target.Port()))))
}

// RealDialer dials through d, the address of a dial to a fake address of the pool replaced first with a real address
// of its domain, see Pool.Resolve, trying each in turn: for the dials that leave this machine as they are, which no
// domain would leave it by without being resolved here, by DNS that the capture may answer with fake addresses. pool
// is as for DomainDialer.
func RealDialer(d netflow.Dialer, pool func() *Pool) netflow.Dialer {
	return &realDialer{dialer: d, pool: pool}
}

// realDialer is a pointer, as domainDialer.
type realDialer struct {
	dialer netflow.Dialer
	pool   func() *Pool
}

func (d *realDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	p, target, ok := fakeTarget(d.pool, address)
	if !ok {
		return d.dialer.DialContext(ctx, network, address)
	}
	return dialReal(ctx, d.dialer, p, network, target)
}

// fakeTarget returns the pool of the moment and address as an AddrPort, and whether it is a fake address of that pool.
func fakeTarget(pool func() *Pool, address string) (*Pool, netip.AddrPort, bool) {
	p := pool()
	if p == nil {
		return nil, netip.AddrPort{}, false
	}
	target, err := netip.ParseAddrPort(address)
	if err != nil || !p.Contains(target.Addr()) {
		return nil, netip.AddrPort{}, false
	}
	return p, addrport.Unmap(target), true
}

// dialReal dials target, a fake address of p, through d at the real addresses of its domain in turn, until one answers.
func dialReal(ctx context.Context, d netflow.Dialer, p *Pool, network string, target netip.AddrPort) (net.Conn, error) {
	addrs, err := p.Resolve(ctx, target.Addr())
	if err != nil {
		return nil, err
	}
	var errs []error
	for _, addr := range addrs {
		conn, err := d.DialContext(ctx, network, netip.AddrPortFrom(addr, target.Port()).String())
		if err == nil {
			return conn, nil
		}
		errs = append(errs, err)
		if ctx.Err() != nil {
			break
		}
	}
	return nil, errors.Join(errs...)
}

// PacketListener opens its sockets with l, each of which sends the datagrams to a fake address of the pool to a real
// address of its domain, see Pool.Resolve, and has the replies from that address come from the fake one, as its client
// sent them to it. A datagram to an address no domain holds is refused with ErrUnknown. pool is as for DomainDialer: a
// socket opened while it returns none sends every datagram as it is.
func PacketListener(l netflow.PacketListener, pool func() *Pool) netflow.PacketListener {
	return netflow.ListenPacketFunc(func(ctx context.Context, network, address string) (net.PacketConn, error) {
		conn, err := l.ListenPacket(ctx, network, address)
		p := pool()
		if err != nil || p == nil {
			return conn, err
		}
		return &packetConn{PacketConn: conn, ctx: ctx, pool: p}, nil
	})
}

// maxTranslations is how many fake addresses a socket of PacketListener holds the real address of: one more forgets
// them all, which the next datagram to each resolves again.
const maxTranslations = 1024

// packetConn is a socket of PacketListener.
type packetConn struct {
	net.PacketConn
	// ctx is that of the socket, which ends with its session.
	ctx  context.Context
	pool *Pool

	// translates tells that a datagram went to a fake address, before which a reply comes from none: the replies of a
	// session that sends to none are read without the lock.
	translates atomic.Bool
	mu         sync.RWMutex
	// real are the real addresses of the fake ones datagrams were sent to, fake the fake addresses of those.
	real map[netip.AddrPort]netip.AddrPort
	fake map[netip.AddrPort]netip.AddrPort
}

func (c *packetConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	target := addrport.Of(addr)
	if !c.pool.Contains(target.Addr()) {
		return c.PacketConn.WriteTo(b, addr)
	}
	real, err := c.realOf(target)
	if err != nil {
		return 0, err
	}
	return addrport.WriteTo(c.PacketConn, b, real)
}

func (c *packetConn) WriteToAddrPort(b []byte, addr netip.AddrPort) (int, error) {
	target := addrport.Unmap(addr)
	if !c.pool.Contains(target.Addr()) {
		return addrport.WriteTo(c.PacketConn, b, addr)
	}
	real, err := c.realOf(target)
	if err != nil {
		return 0, err
	}
	return addrport.WriteTo(c.PacketConn, b, real)
}

func (c *packetConn) ReadFrom(b []byte) (int, net.Addr, error) {
	n, addr, err := c.PacketConn.ReadFrom(b)
	if fake, ok := c.fakeOf(addrport.Of(addr)); ok {
		return n, net.UDPAddrFromAddrPort(fake), err
	}
	return n, addr, err
}

func (c *packetConn) ReadFromAddrPort(b []byte) (int, netip.AddrPort, error) {
	n, addr, err := addrport.ReadFrom(c.PacketConn, b)
	if fake, ok := c.fakeOf(addrport.Unmap(addr)); ok {
		return n, fake, err
	}
	return n, addr, err
}

// realOf returns the real address the datagrams to target, a fake address, go to: the one it went to before, or the
// first of its domain.
func (c *packetConn) realOf(target netip.AddrPort) (netip.AddrPort, error) {
	c.mu.RLock()
	real, ok := c.real[target]
	c.mu.RUnlock()
	if ok {
		return real, nil
	}
	addrs, err := c.pool.Resolve(c.ctx, target.Addr())
	if err != nil {
		return netip.AddrPort{}, err
	}
	real = netip.AddrPortFrom(addrs[0].Unmap(), target.Port())
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.real == nil || len(c.real) >= maxTranslations {
		c.real, c.fake = map[netip.AddrPort]netip.AddrPort{}, map[netip.AddrPort]netip.AddrPort{}
	}
	c.real[target] = real
	c.fake[real] = target
	c.translates.Store(true)
	return real, nil
}

// fakeOf returns the fake address a datagram from source comes from, and whether it is a real address datagrams to a
// fake one went to.
func (c *packetConn) fakeOf(source netip.AddrPort) (netip.AddrPort, bool) {
	if !c.translates.Load() {
		return netip.AddrPort{}, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	fake, ok := c.fake[source]
	return fake, ok
}
