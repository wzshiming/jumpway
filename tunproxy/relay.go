package tunproxy

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"
)

// The relay between JumpWay and the capture side of ServeTProxy, which runs with administrator privileges, often in a child of its own:
// both ends listen on loopback, which the capture leaves alone, and every connection starts with the secret the capture side made,
// which JumpWay learns over the connection the child was launched with, so no other local process can use either end.
//
// A connection starts with a header: the secret, an op, then strings of a byte of length each.
//   - opFlow, from the capture side to JumpWay: a captured flow, with its network, target and client; JumpWay answers it with a status byte, statusOK to accept.
//   - opDial and opListen, from JumpWay to the capture side: a socket out of the capture, with its network and address;
//     the capture side answers with a status byte, then the local and remote address of the socket, or the error.
// After an accepted answer a TCP connection carries the bytes of the flow or socket, and a UDP one carries frames: a uint16 length, then a string of the address and the datagram.

const (
	opFlow   byte = 'f'
	opDial   byte = 'd'
	opListen byte = 'l'

	statusOK     byte = 0
	statusFailed byte = 1

	// secretLen is the length of the secret, in bytes.
	secretLen = 32
	// headerTimeout is how long a connection may take to say or answer its header.
	headerTimeout = 10 * time.Second
)

// newSecret returns a fresh random secret.
func newSecret() []byte {
	secret := make([]byte, secretLen)
	rand.Read(secret)
	return secret
}

// parseSecret decodes a secret in hex.
func parseSecret(s string) ([]byte, error) {
	secret, err := hex.DecodeString(s)
	if err != nil || len(secret) != secretLen {
		return nil, errors.New("tunproxy: malformed relay secret")
	}
	return secret, nil
}

// writeHeader writes secret, op and fields to w in one write.
func writeHeader(w io.Writer, secret []byte, op byte, fields ...string) error {
	buf := make([]byte, 0, secretLen+1+64)
	buf = append(buf, secret...)
	buf = append(buf, op)
	for _, field := range fields {
		if len(field) > 255 {
			return fmt.Errorf("tunproxy: %q is too long to relay", field)
		}
		buf = append(buf, byte(len(field)))
		buf = append(buf, field...)
	}
	_, err := w.Write(buf)
	return err
}

// readHeader reads a header of n fields from r, failing unless its secret is secret.
func readHeader(r io.Reader, secret []byte, n int) (op byte, fields []string, err error) {
	got := make([]byte, secretLen+1)
	if _, err := io.ReadFull(r, got); err != nil {
		return 0, nil, err
	}
	if subtle.ConstantTimeCompare(got[:secretLen], secret) != 1 {
		return 0, nil, errors.New("tunproxy: relay connection without the secret")
	}
	fields = make([]string, n)
	for i := range fields {
		if fields[i], err = readString(r); err != nil {
			return 0, nil, err
		}
	}
	return got[secretLen], fields, nil
}

// readString reads a string of a byte of length from r.
func readString(r io.Reader) (string, error) {
	var size [1]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return "", err
	}
	buf := make([]byte, size[0])
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	return string(buf), nil
}

// writeAnswer writes the status of a socket the capture side opened: its addresses, or why it failed.
func writeAnswer(w io.Writer, local, remote net.Addr, err error) error {
	if err != nil {
		message := err.Error()
		if len(message) > 255 {
			message = message[:255]
		}
		_, werr := w.Write(append([]byte{statusFailed, byte(len(message))}, message...))
		return werr
	}
	buf := []byte{statusOK}
	for _, addr := range []net.Addr{local, remote} {
		s := ""
		if addr != nil {
			s = addr.String()
		}
		buf = append(buf, byte(len(s)))
		buf = append(buf, s...)
	}
	_, werr := w.Write(buf)
	return werr
}

// readAnswer reads what writeAnswer wrote.
func readAnswer(r io.Reader) (local, remote string, err error) {
	var status [1]byte
	if _, err := io.ReadFull(r, status[:]); err != nil {
		return "", "", err
	}
	if status[0] != statusOK {
		message, err := readString(r)
		if err != nil {
			return "", "", err
		}
		return "", "", errors.New(message)
	}
	if local, err = readString(r); err != nil {
		return "", "", err
	}
	if remote, err = readString(r); err != nil {
		return "", "", err
	}
	return local, remote, nil
}

// relayAddr is an address the relay carried, as its string says.
type relayAddr struct {
	network string
	address string
}

func (a relayAddr) Network() string { return a.network }
func (a relayAddr) String() string  { return a.address }

// toAddr returns s, an address of network, as a *net.UDPAddr or *net.TCPAddr when it is an IP and port, and as a relayAddr otherwise; nil when s is empty.
func toAddr(network, s string) net.Addr {
	if s == "" {
		return nil
	}
	if addrPort, err := netip.ParseAddrPort(s); err == nil {
		if isUDP(network) {
			return net.UDPAddrFromAddrPort(addrPort)
		}
		return net.TCPAddrFromAddrPort(addrPort)
	}
	return relayAddr{network: network, address: s}
}

func isUDP(network string) bool {
	return network == "udp" || network == "udp4" || network == "udp6"
}

// maxFrame is the most a frame holds: its address string and datagram.
const maxFrame = 1<<16 - 1

// frameConn carries datagrams over a stream as frames; it is both a net.Conn, whose Read and Write are with remote, and a net.PacketConn.
type frameConn struct {
	stream net.Conn
	local  net.Addr
	remote net.Addr

	readMu  sync.Mutex
	readBuf [2 + maxFrame]byte
	writeMu sync.Mutex
}

func newFrameConn(stream net.Conn, local, remote net.Addr) *frameConn {
	return &frameConn{stream: stream, local: local, remote: remote}
}

// ReadFrom returns the next datagram and its address, truncated to p.
func (c *frameConn) ReadFrom(p []byte) (int, net.Addr, error) {
	c.readMu.Lock()
	defer c.readMu.Unlock()
	if _, err := io.ReadFull(c.stream, c.readBuf[:2]); err != nil {
		return 0, nil, err
	}
	size := int(binary.BigEndian.Uint16(c.readBuf[:2]))
	frame := c.readBuf[2 : 2+size]
	if _, err := io.ReadFull(c.stream, frame); err != nil {
		return 0, nil, err
	}
	if size < 1 || 1+int(frame[0]) > size {
		return 0, nil, errors.New("tunproxy: malformed relay frame")
	}
	address := string(frame[1 : 1+frame[0]])
	addr := toAddr("udp", address)
	if addr == nil {
		addr = c.remote
	}
	return copy(p, frame[1+frame[0]:]), addr, nil
}

// WriteTo sends p as a datagram with addr, or none when addr is nil.
func (c *frameConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	address := ""
	if addr != nil {
		address = addr.String()
	}
	if len(address) > 255 || 1+len(address)+len(p) > maxFrame {
		return 0, fmt.Errorf("tunproxy: datagram of %d bytes to %s is too long to relay", len(p), address)
	}
	frame := make([]byte, 0, 3+len(address)+len(p))
	frame = binary.BigEndian.AppendUint16(frame, uint16(1+len(address)+len(p)))
	frame = append(frame, byte(len(address)))
	frame = append(frame, address...)
	frame = append(frame, p...)
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if _, err := c.stream.Write(frame); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *frameConn) Read(p []byte) (int, error) {
	n, _, err := c.ReadFrom(p)
	return n, err
}

func (c *frameConn) Write(p []byte) (int, error) { return c.WriteTo(p, c.remote) }

func (c *frameConn) Close() error                       { return c.stream.Close() }
func (c *frameConn) LocalAddr() net.Addr                { return c.local }
func (c *frameConn) RemoteAddr() net.Addr               { return c.remote }
func (c *frameConn) SetDeadline(t time.Time) error      { return c.stream.SetDeadline(t) }
func (c *frameConn) SetReadDeadline(t time.Time) error  { return c.stream.SetReadDeadline(t) }
func (c *frameConn) SetWriteDeadline(t time.Time) error { return c.stream.SetWriteDeadline(t) }

// streamConn is a relayed TCP connection that reports the addresses of the socket at the far end.
type streamConn struct {
	net.Conn
	local, remote net.Addr
}

func (c *streamConn) LocalAddr() net.Addr  { return c.local }
func (c *streamConn) RemoteAddr() net.Addr { return c.remote }

func (c *streamConn) CloseWrite() error {
	if closer, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return closer.CloseWrite()
	}
	return c.Conn.Close()
}

// pipe copies a and b both ways, passing a half-close on, until both are done or either fails, then closes both.
func pipe(a, b net.Conn) {
	var once sync.Once
	closeBoth := func() {
		once.Do(func() {
			a.Close()
			b.Close()
		})
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		copyHalf(b, a, closeBoth)
	}()
	copyHalf(a, b, closeBoth)
	<-done
	closeBoth()
}

// copyHalf copies src to dst and half-closes dst at the end of src, or closes both on a failure.
func copyHalf(dst, src net.Conn, closeBoth func()) {
	if _, err := io.Copy(dst, src); err != nil {
		closeBoth()
		return
	}
	if closer, ok := dst.(interface{ CloseWrite() error }); ok && closer.CloseWrite() == nil {
		return
	}
	closeBoth()
}

// relayPackets copies datagrams from src to dst, as to returns the address for each, until either fails.
func relayPackets(dst, src net.PacketConn, to func(net.Addr) net.Addr) {
	buf := make([]byte, maxFrame)
	for {
		n, addr, err := src.ReadFrom(buf)
		if err != nil {
			return
		}
		if _, err := dst.WriteTo(buf[:n], to(addr)); err != nil && errors.Is(err, net.ErrClosed) {
			return
		}
	}
}

// pumpPackets relays datagrams both ways between a and b until either fails, then closes both.
func pumpPackets(a, b net.PacketConn, toB, toA func(net.Addr) net.Addr) {
	var wg sync.WaitGroup
	wg.Go(func() {
		relayPackets(b, a, toB)
		a.Close()
		b.Close()
	})
	relayPackets(a, b, toA)
	a.Close()
	b.Close()
	wg.Wait()
}

func sameAddr(addr net.Addr) net.Addr { return addr }

// Escape opens JumpWay's own sockets while a TPROXY capture runs: through the capture side, whose sockets the capture leaves alone, once it is up, and directly otherwise, when nothing is captured.
// Its zero value dials directly. It is safe for concurrent use.
type Escape struct {
	mu     sync.Mutex
	gen    uint64
	addr   string
	secret []byte
}

// set routes the sockets through the capture side at addr, and returns what to clear with.
func (e *Escape) set(addr string, secret []byte) uint64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.gen++
	e.addr, e.secret = addr, secret
	return e.gen
}

// clear opens the sockets directly again unless a later set replaced the one of gen.
func (e *Escape) clear(gen uint64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.gen == gen {
		e.addr, e.secret = "", nil
	}
}

func (e *Escape) current() (string, []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.addr, e.secret
}

// Relayed reports whether the sockets go through a capture side.
func (e *Escape) Relayed() bool {
	addr, _ := e.current()
	return addr != ""
}

// DialContext dials address out of the capture.
func (e *Escape) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	addr, secret := e.current()
	if addr == "" {
		var d net.Dialer
		return d.DialContext(ctx, network, address)
	}
	stream, local, remote, err := e.open(ctx, addr, secret, opDial, network, address)
	if err != nil {
		return nil, err
	}
	if isUDP(network) {
		return newFrameConn(stream, toAddr(network, local), toAddr(network, remote)), nil
	}
	return &streamConn{Conn: stream, local: toAddr(network, local), remote: toAddr(network, remote)}, nil
}

// ListenPacket opens a UDP socket out of the capture.
func (e *Escape) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	addr, secret := e.current()
	if addr == "" {
		var lc net.ListenConfig
		return lc.ListenPacket(ctx, network, address)
	}
	stream, local, _, err := e.open(ctx, addr, secret, opListen, network, address)
	if err != nil {
		return nil, err
	}
	return newFrameConn(stream, toAddr(network, local), nil), nil
}

// open asks the capture side at addr for a socket.
func (e *Escape) open(ctx context.Context, addr string, secret []byte, op byte, network, address string) (net.Conn, string, string, error) {
	var d net.Dialer
	stream, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, "", "", fmt.Errorf("tunproxy: reach the TPROXY capture side: %w", err)
	}
	stop := context.AfterFunc(ctx, func() { stream.SetDeadline(time.Unix(1, 0)) })
	defer stop()
	stream.SetDeadline(time.Now().Add(headerTimeout + 30*time.Second))
	local, remote := "", ""
	err = writeHeader(stream, secret, op, network, address)
	if err == nil {
		local, remote, err = readAnswer(stream)
	}
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		stream.Close()
		if ctx.Err() != nil {
			return nil, "", "", ctx.Err()
		}
		return nil, "", "", fmt.Errorf("%s %s: %w", network, address, err)
	}
	stream.SetDeadline(time.Time{})
	return stream, local, remote, nil
}
