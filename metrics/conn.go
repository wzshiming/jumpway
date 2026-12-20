package metrics

import (
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"

	"github.com/wzshiming/netflow/addrport"
)

// routeCount is the counter of a route a conn took, opened at generation.
type routeCount struct {
	count      *counter
	generation uint64
}

// conn counts the bytes read from and written to its net.Conn in its counters, and its life in their connections.
type conn struct {
	net.Conn
	count *counter
	extra *counter
	// routes are the counters of the routes of its rule the conn took, each opened at its generation.
	routes     []routeCount
	accepted   bool
	generation uint64
	onClose    func()
	once       sync.Once
	err        error
}

func newConn(inner net.Conn, count *counter, accepted bool) *conn {
	return &conn{Conn: inner, count: count, accepted: accepted, generation: count.open()}
}

func (c *conn) Read(buffer []byte) (int, error) {
	size, err := c.Conn.Read(buffer)
	c.record(size, true)
	return size, err
}

func (c *conn) Write(buffer []byte) (int, error) {
	size, err := c.Conn.Write(buffer)
	c.record(size, false)
	return size, err
}

// record counts size bytes read from or written to the conn; what an accepted conn reads, or a dialed one writes, goes up.
func (c *conn) record(size int, read bool) {
	if size <= 0 {
		return
	}
	up := read == c.accepted
	now := transferNow()
	c.count.addBytes(up, int64(size), now)
	if c.extra != nil {
		c.extra.addBytes(up, int64(size), now)
	}
	for _, route := range c.routes {
		route.count.addBytes(up, int64(size), now)
	}
}

// ReadFrom copies r to the conn until EOF, counting what it writes as Write does, and what it reads as Read does
// when r is a conn too: io.Copy to the conn takes this way, so that between two TCP sockets the copy splices.
func (c *conn) ReadFrom(r io.Reader) (int64, error) {
	to, dst := unwrap(io.Writer(c))
	from, src := unwrap(r)
	return countedCopy(to, dst, from, src)
}

// WriteTo copies the conn to w until EOF, counting what it reads as Read does, and what it writes as Write does when w
// is a conn too: io.Copy from the conn takes this way, so that between two TCP sockets the copy splices.
func (c *conn) WriteTo(w io.Writer) (int64, error) {
	to, dst := unwrap(w)
	from, src := unwrap(io.Reader(c))
	return countedCopy(to, dst, from, src)
}

// RelayConn returns the conn it counts, which its reads, writes, deadlines and copies go to: the tcp handler of netflow
// then copies from the conn with io.Copy, as from the socket itself, see WriteTo.
func (c *conn) RelayConn() net.Conn { return c.Conn }

func (c *conn) Close() error {
	c.once.Do(func() {
		c.err = c.Conn.Close()
		c.count.close(c.generation)
		for _, route := range c.routes {
			route.count.close(route.generation)
		}
		if c.onClose != nil {
			c.onClose()
		}
	})
	return c.err
}

func (c *conn) CloseWrite() error {
	if closer, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return closer.CloseWrite()
	}
	return errors.ErrUnsupported
}

// exposed is c, a net.PacketConn too when its conn can address any destination.
func (c *conn) exposed() net.Conn {
	if _, connected := c.Conn.(*net.UDPConn); connected {
		return c
	}
	if packet, ok := c.Conn.(net.PacketConn); ok {
		return &fullConeConn{conn: c, packet: packet}
	}
	return c
}

// fullConeConn counts ReadFrom and WriteTo as conn counts Read and Write.
type fullConeConn struct {
	*conn
	packet net.PacketConn
}

func (c *fullConeConn) ReadFrom(buffer []byte) (int, net.Addr, error) {
	size, addr, err := c.packet.ReadFrom(buffer)
	c.record(size, true)
	return size, addr, err
}

func (c *fullConeConn) WriteTo(buffer []byte, addr net.Addr) (int, error) {
	size, err := c.packet.WriteTo(buffer, addr)
	c.record(size, false)
	return size, err
}

// ReadFromAddrPort reads as ReadFrom does, without a *net.UDPAddr for the source; see package addrport.
func (c *fullConeConn) ReadFromAddrPort(buffer []byte) (int, netip.AddrPort, error) {
	size, addr, err := addrport.ReadFrom(c.packet, buffer)
	c.record(size, true)
	return size, addr, err
}

// WriteToAddrPort writes as WriteTo does, without a *net.UDPAddr for addr; see package addrport.
func (c *fullConeConn) WriteToAddrPort(buffer []byte, addr netip.AddrPort) (int, error) {
	size, err := addrport.WriteTo(c.packet, buffer, addr)
	c.record(size, false)
	return size, err
}

type listener struct {
	net.Listener
	count *counter
}

func (l *listener) Accept() (net.Conn, error) {
	accepted, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return newConn(accepted, l.count, true), nil
}
