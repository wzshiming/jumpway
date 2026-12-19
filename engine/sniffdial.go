package engine

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"sync"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/route"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/addrport"
	"github.com/wzshiming/netflow/sniff"
)

// sniffDialer sniffs the connections of a proxy listener before it dials them with Dialer, as a capture sniffs its
// flows, for the routes of the rule to match them by their protocol and by the domain they ask for: those the first
// route that may match depends on it for, see needs. The dial of such a connection returns at once, so that the
// listener tells its client it is connected, and reads what the client sends first; Dialer dials it once that tells
// its protocol, with a ctx that carries it, as sniff.ProtocolOf and netflow.Domain read them. A dial that then fails,
// or that the routes reject, ends the connection.
type sniffDialer struct {
	bridge.Dialer
	needs func(ctx context.Context, network, address string) bool
}

// sniffingDialer is dialer sniffing the connections routes may need to, see sniffDialer; dialer itself where routes
// never need what sniffing finds.
func (e *Engine) sniffingDialer(dialer bridge.Dialer, routes []config.Route) bridge.Dialer {
	needs := e.sniffsDial(routes)
	if needs == nil {
		return dialer
	}
	return sniffDialer{Dialer: dialer, needs: needs}
}

func (d sniffDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if sniff.ProtocolOf(ctx) != "" || !d.needs(ctx, network, address) {
		return d.Dialer.DialContext(ctx, network, address)
	}
	switch network {
	case "tcp", "tcp4", "tcp6":
		return newSniffedStream(ctx, d.Dialer, network, address), nil
	case "udp", "udp4", "udp6":
		return newSniffedDatagrams(ctx, d.Dialer, network, address), nil
	}
	return d.Dialer.DialContext(ctx, network, address)
}

// sniffsDial tells the dials of a proxy listener whose connections are sniffed before they are dialled: those the
// first route that may match depends on what sniffing finds for. It is nil for routes that match by none of it.
func (e *Engine) sniffsDial(routes []config.Route) func(context.Context, string, string) bool {
	root, err := forkOf(routes, e.routedRule)
	if err != nil || !root.sniffs() {
		return nil
	}
	env := e.routeEnv()
	return func(ctx context.Context, network, address string) bool {
		r := route.NewRequest(network, address)
		r.Source, r.SourceNetwork = clientOf(ctx)
		// A fake address stands for a domain the dial learns later, as that of a captured flow does.
		if pool := e.fakeIP.Load(); pool != nil && pool.Contains(r.Addr) {
			r.Addr = netip.Addr{}
		}
		ctx, cancel := context.WithTimeout(ctx, routeTimeout)
		defer cancel()
		return root.waitsForSniff(ctx, env, &r)
	}
}

// sniffedConn is the conn of a dial sniffed before it is dialled: what is written to it goes to the sniffer, and from
// there to the conn dialled once the sniffer told the protocol, or straight to that conn once a TCP dial switched to
// it; what is read from it comes from that conn.
type sniffedConn struct {
	// write writes to the sniffer, or to the conn dialled once the stream switched, and closeWrite ends what is
	// written to it.
	write      func([]byte) (int, error)
	closeWrite func() error
	// stop ends the sniffing and the relay to the conn dialled.
	stop func()
	// stream is what the sniffer of a TCP dial reads, nil for UDP.
	stream *streamBuffer

	ready  chan struct{}
	remote net.Conn
	err    error

	readBy, writeBy *deadline

	mu     sync.Mutex
	closed bool
	// local and peer stand for the addresses of the conn until it is dialled.
	local, peer net.Addr
}

func newSniffedConn(network, address string) *sniffedConn {
	c := &sniffedConn{ready: make(chan struct{}), readBy: newDeadline(), writeBy: newDeadline()}
	if addr, err := netip.ParseAddrPort(address); err == nil {
		switch network {
		case "udp", "udp4", "udp6":
			c.local, c.peer = &net.UDPAddr{}, net.UDPAddrFromAddrPort(addr)
		default:
			c.local, c.peer = &net.TCPAddr{}, net.TCPAddrFromAddrPort(addr)
		}
	} else {
		c.local, c.peer = dialAddr{network, ""}, dialAddr{network, address}
	}
	return c
}

// dialAddr is the address of a dial that names a domain.
type dialAddr struct{ network, address string }

func (a dialAddr) Network() string { return a.network }
func (a dialAddr) String() string  { return a.address }

// dialled hands c the conn its dial returned, and tells whether c is still open to relay it.
func (c *sniffedConn) dialled(remote net.Conn, err error) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed && err == nil {
		remote.Close()
		err = net.ErrClosed
	}
	c.remote, c.err = remote, err
	if err == nil {
		if t := c.readBy.get(); !t.IsZero() {
			remote.SetReadDeadline(t)
		}
		if t := c.writeBy.get(); !t.IsZero() {
			remote.SetWriteDeadline(t)
		}
	}
	close(c.ready)
	return err == nil
}

// dialledConn waits for the conn dialled, as long as the read deadline lets it.
func (c *sniffedConn) dialledConn() (net.Conn, error) {
	if err := c.readBy.wait(c.ready); err != nil {
		return nil, err
	}
	return c.remote, c.err
}

func (c *sniffedConn) Read(b []byte) (int, error) {
	remote, err := c.dialledConn()
	if err != nil {
		return 0, err
	}
	return remote.Read(b)
}

func (c *sniffedConn) Write(b []byte) (int, error) {
	if err := c.dialError(); err != nil {
		return 0, err
	}
	n, err := c.write(b)
	if err != nil {
		// A write held until the dial failed tells why.
		if dialErr := c.dialError(); dialErr != nil {
			err = dialErr
		}
	}
	return n, err
}

// dialError is the error of the dial once it failed, nil while it did not.
func (c *sniffedConn) dialError() error {
	select {
	case <-c.ready:
		return c.err
	default:
		return nil
	}
}

// CloseWrite ends what the client sends, which the conn dialled is told once it has all of it.
func (c *sniffedConn) CloseWrite() error { return c.closeWrite() }

func (c *sniffedConn) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return net.ErrClosed
	}
	c.closed = true
	remote := c.remote
	c.mu.Unlock()
	c.stop()
	if remote != nil {
		return remote.Close()
	}
	return nil
}

func (c *sniffedConn) LocalAddr() net.Addr {
	select {
	case <-c.ready:
		if c.remote != nil {
			return c.remote.LocalAddr()
		}
	default:
	}
	return c.local
}

func (c *sniffedConn) RemoteAddr() net.Addr {
	select {
	case <-c.ready:
		if c.remote != nil {
			return c.remote.RemoteAddr()
		}
	default:
	}
	return c.peer
}

func (c *sniffedConn) SetDeadline(t time.Time) error {
	c.SetReadDeadline(t)
	return c.SetWriteDeadline(t)
}

func (c *sniffedConn) SetReadDeadline(t time.Time) error {
	c.readBy.set(t)
	if remote := c.dialledNow(); remote != nil {
		return remote.SetReadDeadline(t)
	}
	return nil
}

func (c *sniffedConn) SetWriteDeadline(t time.Time) error {
	c.writeBy.set(t)
	if remote := c.dialledNow(); remote != nil {
		return remote.SetWriteDeadline(t)
	}
	return nil
}

// dialledNow is the conn dialled, nil while it is not.
func (c *sniffedConn) dialledNow() net.Conn {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.remote
}

// newSniffedStream returns the conn of a TCP dial of address that dialer dials once the bytes written to it tell
// their protocol: the sniffer reads them from a streamBuffer, which then relays them to the conn dialled, and hands
// the conn the client's writes from there on.
func newSniffedStream(ctx context.Context, dialer bridge.Dialer, network, address string) net.Conn {
	c := newSniffedConn(network, address)
	target := targetOf(address)
	buffer := newStreamBuffer(net.TCPAddrFromAddrPort(target), netflow.ClientAddr(ctx), c.writeBy)
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	c.stream, c.write, c.closeWrite = buffer, buffer.push, buffer.end
	c.stop = func() {
		cancel()
		buffer.Close()
	}
	flow := streamFlow{&sniffFlow{network: "tcp", target: target, client: addrport.Of(netflow.ClientAddr(ctx)), conn: buffer}}
	go (&sniff.Handler{Handler: netflow.HandlerFunc(func(ctx context.Context, f netflow.Flow) {
		conn, err := netflow.Accept(f)
		if err != nil {
			c.dialled(nil, err)
			return
		}
		remote, err := dialer.DialContext(ctx, network, address)
		if !c.dialled(remote, err) {
			return
		}
		buffer.relay(conn, remote)
	})}).ServeFlow(ctx, flow)
	return c
}

// newSniffedDatagrams returns the conn of a UDP dial of address, one destination of a session, that dialer dials once
// the datagrams written to it tell their protocol, a QUIC ClientHello or none: the sniffer reads them from a queue,
// and then relays them to the conn dialled. A datagram written while the queue is full is dropped, as a busy link
// drops one.
func newSniffedDatagrams(ctx context.Context, dialer bridge.Dialer, network, address string) net.Conn {
	c := newSniffedConn(network, address)
	target := targetOf(address)
	queue := newDatagramQueue(net.UDPAddrFromAddrPort(target), netflow.ClientAddr(ctx))
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	c.write = queue.push
	c.closeWrite = func() error { return nil }
	c.stop = func() {
		cancel()
		queue.Close()
	}
	flow := datagramFlow{&sniffFlow{network: "udp", target: target, client: addrport.Of(netflow.ClientAddr(ctx)), conn: queue}}
	go (&sniff.Handler{Handler: netflow.HandlerFunc(func(ctx context.Context, f netflow.Flow) {
		conn, err := netflow.Accept(f)
		if err != nil {
			c.dialled(nil, err)
			return
		}
		remote, err := dialer.DialContext(ctx, network, address)
		if !c.dialled(remote, err) {
			return
		}
		buf := make([]byte, 64<<10)
		for {
			n, err := conn.Read(buf)
			if err != nil {
				return
			}
			if _, err := remote.Write(buf[:n]); err != nil && !isTemporary(err) {
				remote.Close()
				return
			}
		}
	})}).ServeFlow(ctx, flow)
	return c
}

// isTemporary tells an error of a write that the next may not meet.
func isTemporary(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// targetOf is the address of a dial as the target of a flow: a domain stands at the unspecified address, with its
// port, which the sniffer only compares with the datagrams it reads, all of them to that same target.
func targetOf(address string) netip.AddrPort {
	if addr, err := netip.ParseAddrPort(address); err == nil {
		return addrport.Unmap(addr)
	}
	_, port, _ := net.SplitHostPort(address)
	number, _ := netip.ParseAddrPort("0.0.0.0:" + port)
	return number
}

// sniffFlow is the flow of a dial for the sniffer to read, which conn carries; streamFlow and datagramFlow are those
// of each network, for netflow.AsTCP and netflow.AsUDP to tell them apart.
type sniffFlow struct {
	network        string
	target, client netip.AddrPort
	conn           net.Conn

	once sync.Once
}

func (f *sniffFlow) Network() string              { return f.network }
func (f *sniffFlow) Target() netip.AddrPort       { return f.target }
func (f *sniffFlow) Client() netip.AddrPort       { return f.client }
func (f *sniffFlow) Reject()                      { f.once.Do(func() { f.conn.Close() }) }
func (f *sniffFlow) RejectICMP(netflow.ICMPError) { f.Reject() }

// accept tells whether the flow was neither accepted nor refused before.
func (f *sniffFlow) accept() bool {
	accepted := false
	f.once.Do(func() { accepted = true })
	return accepted
}

var errAccepted = errors.New("flow accepted or refused already")

type streamFlow struct{ *sniffFlow }

func (f streamFlow) Drop() { f.Reject() }

func (f streamFlow) AcceptTCP() (netflow.TCPConn, error) {
	if !f.accept() {
		return nil, errAccepted
	}
	return f.conn.(netflow.TCPConn), nil
}

type datagramFlow struct{ *sniffFlow }

func (f datagramFlow) AcceptUDP() (netflow.UDPConn, error) {
	if !f.accept() {
		return nil, errAccepted
	}
	return f.conn.(netflow.UDPConn), nil
}

var (
	_ netflow.TCPFlow = streamFlow{}
	_ netflow.UDPFlow = datagramFlow{}
)

// relayBufferSize is the size of the buffers that hold what the client of a sniffed TCP dial writes before it is
// dialled, and of those that relay it.
const relayBufferSize = 32 << 10

// relayBuffers are the buffers of relayBufferSize, lent to a sniffed TCP dial while it holds what its client writes.
var relayBuffers = sync.Pool{New: func() any {
	b := make([]byte, relayBufferSize)
	return &b
}}

// errSwitched ends the relay of a streamBuffer that switched: what its client writes goes to the conn dialled now.
var errSwitched = errors.New("sniffed stream switched to the conn dialled")

// streamBuffer is the conn the sniffer of a TCP dial reads, a TCP conn that cannot half-close and resets by closing:
// it holds what the client writes to the dial, as much as a buffer of relayBufferSize takes, a write that finds it
// full waiting for the sniffer, or the relay to the conn dialled, to read it. The relay switches it once it wrote all
// of it, the sniffer's first bytes before: what the client writes then goes straight to the conn dialled, and a write
// that comes while the relay empties it waits for that, so that no byte overtakes one written before it.
type streamBuffer struct {
	local, peer net.Addr
	// readBy is the deadline of the sniffer's reads, and writeBy that of the client's writes.
	readBy, writeBy *deadline

	// writing has the client's writes take their turns while they are held.
	writing sync.Mutex

	mu sync.Mutex
	// lent is the buffer of data, lent from relayBuffers until the stream switches or closes; nil before the client
	// writes.
	lent *[]byte
	data []byte
	// relaying tells that WriteTo writes data with mu unlocked, while the client may add to it.
	relaying bool
	// to is the conn dialled once the relay began, and switched tells that it ended, for the client to write to.
	to       net.Conn
	switched bool
	// ended tells the client ended what it writes, and closed that the stream is closed.
	ended, closed bool
	// changed is closed when the state changes, for those that wait for it; nil while none does.
	changed chan struct{}
}

func newStreamBuffer(local *net.TCPAddr, peer net.Addr, writeBy *deadline) *streamBuffer {
	if peer == nil {
		peer = &net.TCPAddr{}
	}
	return &streamBuffer{local: local, peer: peer, readBy: newDeadline(), writeBy: writeBy}
}

// push writes b of the client: to the conn dialled once the stream switched, else into the buffer, as much as it
// takes, waiting for room for the rest while the write deadline lets it.
func (s *streamBuffer) push(b []byte) (int, error) {
	s.mu.Lock()
	if s.switched {
		to := s.to
		s.mu.Unlock()
		// Behind a write that the switch found partly buffered, whose rest is to reach the conn dialled first.
		s.writing.Lock()
		defer s.writing.Unlock()
		return to.Write(b)
	}
	s.mu.Unlock()
	s.writing.Lock()
	defer s.writing.Unlock()
	if s.writeBy.passed() {
		return 0, os.ErrDeadlineExceeded
	}
	s.mu.Lock()
	n := 0
	for {
		switch {
		case s.switched:
			to := s.to
			s.mu.Unlock()
			m, err := to.Write(b[n:])
			return n + m, err
		case s.closed || s.ended:
			s.mu.Unlock()
			return n, net.ErrClosed
		case n == len(b):
			s.mu.Unlock()
			return n, nil
		case s.to == nil && (s.lent == nil || len(s.data) < cap(s.data)):
			if s.lent == nil {
				s.lent = relayBuffers.Get().(*[]byte)
				s.data = (*s.lent)[:0]
			}
			m := copy(s.data[len(s.data):cap(s.data)], b[n:])
			s.data = s.data[:len(s.data)+m]
			n += m
			s.signal()
			continue
		}
		if err := s.wait(s.writeBy); err != nil {
			s.mu.Unlock()
			return n, err
		}
	}
}

// end ends what the client writes: the conn dialled is told once the relay wrote all of it, or at once if the stream
// switched already. A conn dialled that cannot half-close is closed, as all the client sent cannot reach its target
// otherwise.
func (s *streamBuffer) end() error {
	s.mu.Lock()
	if !s.switched {
		s.ended = true
		s.signal()
		s.mu.Unlock()
		return nil
	}
	to := s.to
	s.mu.Unlock()
	if cw, ok := to.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return to.Close()
}

// relay writes what conn, the conn the sniffer handed on, reads to remote, the conn dialled: the bytes the sniffer
// read, then those s holds, until s switches once it is empty, or the client ends what it writes, which remote is
// told then. A relay that fails closes remote, as all the client sent cannot reach its target.
func (s *streamBuffer) relay(conn, remote net.Conn) {
	s.mu.Lock()
	s.to = remote
	s.signal()
	s.mu.Unlock()
	var err error
	if _, ok := conn.(io.WriterTo); ok {
		_, err = io.Copy(remote, conn)
	} else {
		buf := relayBuffers.Get().(*[]byte)
		_, err = io.CopyBuffer(struct{ io.Writer }{remote}, struct{ io.Reader }{conn}, *buf)
		relayBuffers.Put(buf)
	}
	if errors.Is(err, errSwitched) {
		return
	}
	if err == nil {
		if cw, ok := remote.(interface{ CloseWrite() error }); ok {
			cw.CloseWrite()
			return
		}
	}
	remote.Close()
}

// Read reads what the client wrote, io.EOF once it ended what it writes and all was read; errSwitched once the relay
// began and all was read, which switches the stream.
func (s *streamBuffer) Read(b []byte) (int, error) {
	if s.readBy.passed() {
		return 0, os.ErrDeadlineExceeded
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		switch {
		case s.closed:
			return 0, net.ErrClosed
		case len(s.data) > 0:
			n := copy(b, s.data)
			s.data = s.data[:copy(s.data, s.data[n:])]
			s.signal()
			return n, nil
		case s.ended:
			return 0, io.EOF
		case s.to != nil:
			s.switchTo()
			return 0, errSwitched
		}
		if err := s.wait(s.readBy); err != nil {
			return 0, err
		}
	}
}

// WriteTo writes what the client wrote to w, straight from the buffer, as Read would read it: it returns once the
// client ended what it writes and all was written, or with errSwitched once the relay began and all was written.
func (s *streamBuffer) WriteTo(w io.Writer) (int64, error) {
	var written int64
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		switch {
		case s.closed:
			return written, net.ErrClosed
		case len(s.data) > 0:
			// The client only adds to data while it is written, beyond what is written.
			held := s.data
			s.relaying = true
			s.mu.Unlock()
			n, err := w.Write(held)
			s.mu.Lock()
			s.relaying = false
			written += int64(n)
			s.data = s.data[:copy(s.data, s.data[n:])]
			s.signal()
			s.release()
			if err != nil {
				return written, err
			}
			continue
		case s.ended:
			return written, nil
		case s.to != nil:
			s.switchTo()
			return written, errSwitched
		}
		if err := s.wait(s.readBy); err != nil {
			return written, err
		}
	}
}

// switchTo switches the stream to the conn dialled, with mu locked: the writes of the client that wait go to it.
func (s *streamBuffer) switchTo() {
	s.switched = true
	s.release()
	s.signal()
}

// release gives the buffer back to relayBuffers, with mu locked, once the stream switched or closed and no relay
// writes from it.
func (s *streamBuffer) release() {
	if s.lent == nil || s.relaying || !(s.switched || s.closed) {
		return
	}
	relayBuffers.Put(s.lent)
	s.lent, s.data = nil, nil
}

// signal wakes those that wait for the state to change, with mu locked.
func (s *streamBuffer) signal() {
	if s.changed != nil {
		close(s.changed)
		s.changed = nil
	}
}

// wait waits, with mu locked, for the state to change, or the deadline d; os.ErrDeadlineExceeded once it passed.
func (s *streamBuffer) wait(d *deadline) error {
	wake, passed, stop, err := d.timer()
	if err != nil {
		return err
	}
	if s.changed == nil {
		s.changed = make(chan struct{})
	}
	changed := s.changed
	s.mu.Unlock()
	select {
	case <-changed:
	case <-wake:
	case <-passed:
	}
	stop()
	s.mu.Lock()
	return nil
}

// Write would answer the client; the sniffer answers none.
func (s *streamBuffer) Write(b []byte) (int, error) { return len(b), nil }

// CloseWrite would end what the sniffer answers, which it cannot.
func (s *streamBuffer) CloseWrite() error { return errors.ErrUnsupported }

// Reset closes the stream, which has no client to reset.
func (s *streamBuffer) Reset() error { return s.Close() }

// Close closes the stream: the reads and the writes of the client that are held end, those to come fail, until it
// switched.
func (s *streamBuffer) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.release()
	s.signal()
	return nil
}

func (s *streamBuffer) LocalAddr() net.Addr               { return s.local }
func (s *streamBuffer) RemoteAddr() net.Addr              { return s.peer }
func (s *streamBuffer) SetDeadline(t time.Time) error     { return s.SetReadDeadline(t) }
func (s *streamBuffer) SetReadDeadline(t time.Time) error { s.readBy.set(t); return nil }
func (s *streamBuffer) SetWriteDeadline(time.Time) error  { return nil }

var _ netflow.TCPConn = (*streamBuffer)(nil)

// datagramQueue is the session of a sniffed UDP dial, as the sniffer reads it: the datagrams written to the dial,
// each from the client to target.
type datagramQueue struct {
	target *net.UDPAddr
	client net.Addr
	in     chan []byte
	done   chan struct{}
	once   sync.Once
	readBy *deadline
}

func newDatagramQueue(target *net.UDPAddr, client net.Addr) *datagramQueue {
	if client == nil {
		client = &net.UDPAddr{}
	}
	return &datagramQueue{target: target, client: client, in: make(chan []byte, 64), done: make(chan struct{}), readBy: newDeadline()}
}

// push queues a copy of the datagram b, or drops it while the queue is full.
func (q *datagramQueue) push(b []byte) (int, error) {
	select {
	case <-q.done:
		return 0, net.ErrClosed
	default:
	}
	select {
	case q.in <- append([]byte(nil), b...):
	default:
	}
	return len(b), nil
}

func (q *datagramQueue) ReadFrom(b []byte) (int, net.Addr, error) {
	for {
		wake, timer, stop, err := q.readBy.timer()
		if err != nil {
			return 0, nil, err
		}
		select {
		case d := <-q.in:
			stop()
			return copy(b, d), q.target, nil
		case <-q.done:
			stop()
			return 0, nil, net.ErrClosed
		case <-wake:
		case <-timer:
		}
		stop()
	}
}

func (q *datagramQueue) Read(b []byte) (int, error) {
	n, _, err := q.ReadFrom(b)
	return n, err
}

// Write and WriteTo would answer the client; the sniffer answers none.
func (q *datagramQueue) Write(b []byte) (int, error)               { return len(b), nil }
func (q *datagramQueue) WriteTo(b []byte, _ net.Addr) (int, error) { return len(b), nil }
func (q *datagramQueue) WriteICMPTo(netflow.ICMPError, netip.AddrPort) error {
	return errors.ErrUnsupported
}

func (q *datagramQueue) Close() error {
	q.once.Do(func() { close(q.done) })
	return nil
}

func (q *datagramQueue) LocalAddr() net.Addr               { return q.target }
func (q *datagramQueue) RemoteAddr() net.Addr              { return q.client }
func (q *datagramQueue) SetDeadline(t time.Time) error     { return q.SetReadDeadline(t) }
func (q *datagramQueue) SetReadDeadline(t time.Time) error { q.readBy.set(t); return nil }
func (q *datagramQueue) SetWriteDeadline(time.Time) error  { return nil }

// deadline is a deadline that can change while it is waited for.
type deadline struct {
	mu   sync.Mutex
	t    time.Time
	wake chan struct{}
}

func newDeadline() *deadline { return &deadline{wake: make(chan struct{})} }

func (d *deadline) get() time.Time {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.t
}

// set changes the deadline, waking those that wait for it to see the new one.
func (d *deadline) set(t time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.t = t
	close(d.wake)
	d.wake = make(chan struct{})
}

// passed tells whether the deadline passed.
func (d *deadline) passed() bool {
	t := d.get()
	return !t.IsZero() && !time.Now().Before(t)
}

// timer returns what tells that the deadline changed and that it passed, nil for none, with what stops the timer;
// os.ErrDeadlineExceeded once it passed.
func (d *deadline) timer() (wake <-chan struct{}, passed <-chan time.Time, stop func(), err error) {
	d.mu.Lock()
	t, wake := d.t, d.wake
	d.mu.Unlock()
	if t.IsZero() {
		return wake, nil, func() {}, nil
	}
	left := time.Until(t)
	if left <= 0 {
		return nil, nil, nil, os.ErrDeadlineExceeded
	}
	timer := time.NewTimer(left)
	return wake, timer.C, func() { timer.Stop() }, nil
}

// wait waits for ready to be closed, until the deadline passes.
func (d *deadline) wait(ready <-chan struct{}) error {
	for {
		wake, passed, stop, err := d.timer()
		if err != nil {
			return err
		}
		select {
		case <-ready:
			stop()
			return nil
		case <-wake:
		case <-passed:
		}
		stop()
	}
}
