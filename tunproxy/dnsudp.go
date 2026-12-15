package tunproxy

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/wzshiming/netflow"
)

// dialUDP opens the link of a dns.Handler to the DNS server at address, an IP and port, over UDP: from a socket of
// listen, or, if nil, a conn dial gives. retry asks a query again over TCP once the server truncated its reply.
func dialUDP(ctx context.Context, listen netflow.PacketListener, dial func(context.Context, string) (net.Conn, error), address string, retry func(context.Context, []byte) ([]byte, error)) (net.Conn, error) {
	server, err := netip.ParseAddrPort(address)
	if err != nil {
		return nil, fmt.Errorf("dns over udp to %s: %w", address, err)
	}
	server = netip.AddrPortFrom(server.Addr().Unmap(), server.Port())
	var packet net.PacketConn
	if listen != nil {
		network := "udp4"
		if server.Addr().Is6() {
			network = "udp6"
		}
		if packet, err = listen.ListenPacket(ctx, network, ":0"); err != nil {
			return nil, err
		}
	} else {
		conn, err := dial(ctx, address)
		if err != nil {
			return nil, err
		}
		packet = connPacket{conn}
	}
	return newUDPExchange(packet, server, retry), nil
}

// exchangeTCP asks query of the DNS server at address over a TCP conn of its own, dialled with dial, within idle.
func exchangeTCP(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error), address string, query []byte, idle time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, idle)
	defer cancel()
	conn, err := dial(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.SetDeadline(time.Now().Add(idle))
	if _, err := conn.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(query))), query...)); err != nil {
		return nil, err
	}
	var size [2]byte
	if _, err := io.ReadFull(conn, size[:]); err != nil {
		return nil, err
	}
	reply := make([]byte, binary.BigEndian.Uint16(size[:]))
	if _, err := io.ReadFull(conn, reply); err != nil {
		return nil, err
	}
	return reply, nil
}

// connPacket is a connected conn as the PacketConn of its one peer.
type connPacket struct{ net.Conn }

func (c connPacket) ReadFrom(p []byte) (int, net.Addr, error) {
	n, err := c.Read(p)
	return n, c.RemoteAddr(), err
}

func (c connPacket) WriteTo(p []byte, _ net.Addr) (int, error) { return c.Write(p) }

// udpExchange is the conn of a dns.Handler to a DNS server over UDP: the handler writes and reads DNS messages as over
// TCP, each after its length in two bytes, and each message it writes goes to the server as a datagram, while each
// datagram from the server comes back as a message. A reply the server truncated is asked again with retry, over TCP.
type udpExchange struct {
	packet net.PacketConn
	server netip.AddrPort
	retry  func(context.Context, []byte) ([]byte, error)
	ctx    context.Context
	cancel context.CancelFunc
	// replies carries the replies, framed, to Read; unread holds the rest of the one Read took last.
	replies chan []byte
	unread  []byte

	// mu guards written, the bytes written not yet making a whole message, and queries, the queries sent by ID, kept to ask again a truncated reply.
	mu      sync.Mutex
	written []byte
	queries map[uint16]sentQuery
}

// sentQuery is a query sent to the server and when; one unanswered for udpQueryLife is forgotten.
type sentQuery struct {
	message []byte
	at      time.Time
}

// udpQueryLife is how long a query sent over UDP awaits its reply, far longer than any dns.Handler waits for it.
const udpQueryLife = time.Minute

func newUDPExchange(packet net.PacketConn, server netip.AddrPort, retry func(context.Context, []byte) ([]byte, error)) *udpExchange {
	ctx, cancel := context.WithCancel(context.Background())
	e := &udpExchange{
		packet:  packet,
		server:  server,
		retry:   retry,
		ctx:     ctx,
		cancel:  cancel,
		replies: make(chan []byte),
		queries: make(map[uint16]sentQuery),
	}
	go e.receive()
	return e
}

// receive hands Read the reply of each datagram from the server, asking a truncated one again, until the socket fails.
func (e *udpExchange) receive() {
	defer e.cancel()
	buf := make([]byte, 65535)
	for {
		n, from, err := e.packet.ReadFrom(buf)
		if err != nil {
			return
		}
		if n < 12 || !e.from(from) {
			continue
		}
		id := binary.BigEndian.Uint16(buf)
		e.mu.Lock()
		sent, ok := e.queries[id]
		delete(e.queries, id)
		e.mu.Unlock()
		query := sent.message
		if !ok {
			// No query of this ID awaits a reply: a duplicate or a stray datagram.
			continue
		}
		reply := append([]byte(nil), buf[:n]...)
		if reply[2]&0x02 != 0 && e.retry != nil {
			go func() {
				if full, err := e.retry(e.ctx, query); err == nil && len(full) >= 12 {
					reply = full
				}
				e.deliver(reply)
			}()
			continue
		}
		e.deliver(reply)
	}
}

// from reports whether addr is the server, as the socket tells the source of a datagram.
func (e *udpExchange) from(addr net.Addr) bool {
	var source netip.AddrPort
	if udp, ok := addr.(*net.UDPAddr); ok {
		source = udp.AddrPort()
	} else if parsed, err := netip.ParseAddrPort(addr.String()); err == nil {
		source = parsed
	}
	return netip.AddrPortFrom(source.Addr().Unmap(), source.Port()) == e.server
}

// deliver hands Read reply, framed, unless the exchange ended.
func (e *udpExchange) deliver(reply []byte) {
	framed := append(binary.BigEndian.AppendUint16(nil, uint16(len(reply))), reply...)
	select {
	case e.replies <- framed:
	case <-e.ctx.Done():
	}
}

func (e *udpExchange) Read(p []byte) (int, error) {
	if len(e.unread) == 0 {
		select {
		case reply := <-e.replies:
			e.unread = reply
		case <-e.ctx.Done():
			return 0, net.ErrClosed
		}
	}
	n := copy(p, e.unread)
	e.unread = e.unread[n:]
	return n, nil
}

// Write sends each whole message of the bytes written so far to the server as a datagram.
func (e *udpExchange) Write(p []byte) (int, error) {
	if e.ctx.Err() != nil {
		return 0, net.ErrClosed
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.written = append(e.written, p...)
	now := time.Now()
	for id, sent := range e.queries {
		if now.Sub(sent.at) > udpQueryLife {
			delete(e.queries, id)
		}
	}
	for len(e.written) >= 2 {
		size := int(binary.BigEndian.Uint16(e.written))
		if len(e.written) < 2+size {
			break
		}
		message := e.written[2 : 2+size]
		if size < 12 {
			return 0, errors.New("dns over udp: message too short")
		}
		e.queries[binary.BigEndian.Uint16(message)] = sentQuery{message: append([]byte(nil), message...), at: now}
		if _, err := e.packet.WriteTo(message, net.UDPAddrFromAddrPort(e.server)); err != nil {
			return 0, err
		}
		e.written = e.written[2+size:]
	}
	return len(p), nil
}

func (e *udpExchange) Close() error {
	e.cancel()
	return e.packet.Close()
}

func (e *udpExchange) LocalAddr() net.Addr  { return e.packet.LocalAddr() }
func (e *udpExchange) RemoteAddr() net.Addr { return net.UDPAddrFromAddrPort(e.server) }

// SetDeadline and SetWriteDeadline bound the writes to the socket; a Read ends with Close, as the dns.Handler ends it.
func (e *udpExchange) SetDeadline(t time.Time) error      { return e.packet.SetWriteDeadline(t) }
func (e *udpExchange) SetReadDeadline(time.Time) error    { return nil }
func (e *udpExchange) SetWriteDeadline(t time.Time) error { return e.packet.SetWriteDeadline(t) }
