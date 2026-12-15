package metrics

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/wzshiming/bridge"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
)

var ttTUNPrefixes = []netip.Prefix{netip.MustParsePrefix("198.18.0.1/30"), netip.MustParsePrefix("fd00:6a77:7761::1/64")}

func collectorRegistry(t *testing.T) *Registry {
	t.Helper()
	const raw = "ssh://u:secret@h:22"
	registry := NewRegistry()
	registry.Sync([]config.Rule{
		{Name: "a", Forward: config.Forward{Way: []bridgeconfig.Node{{LB: []string{raw}}}}},
		{Name: "b"},
	}, "", nil)
	rule := registry.Rule("a")
	inner, target := net.Pipe()
	closeOnCleanup(t, inner)
	closeOnCleanup(t, target)
	var dialErr error
	base := bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
		if dialErr != nil {
			return nil, dialErr
		}
		return inner, nil
	})
	dialer := rule.WrapDialer(rule.HopWrapper(Forward)(0, raw, base))
	connected, err := dialer.DialContext(context.Background(), "tcp", "example.com:443")
	if err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, connected)
	incoming, client := net.Pipe()
	closeOnCleanup(t, incoming)
	closeOnCleanup(t, client)
	accepted, err := rule.WrapListener(&pipeListener{connection: incoming}).Accept()
	if err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, accepted)
	setDeadlines(t, accepted, client, connected, target)
	start := time.Unix(100, 0)
	registry.tick(start)
	done := make(chan error, 1)
	go func() {
		_, err := io.CopyN(connected, accepted, 3)
		if err == nil {
			_, err = io.CopyN(accepted, connected, 5)
		}
		done <- err
	}()
	if _, err := client.Write([]byte("abc")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(target, make([]byte, 3)); err != nil {
		t.Fatal(err)
	}
	if _, err := target.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(client, make([]byte, 5)); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	dialErr = net.ErrClosed
	for _, failing := range []bridge.Dialer{dialer, rule.WrapDialer(base)} {
		if connection, err := failing.DialContext(context.Background(), "tcp", "example.com:443"); connection != nil || !errors.Is(err, dialErr) {
			t.Fatalf("failed dial = (%v, %v)", connection, err)
		}
	}
	registry.tick(start.Add(time.Second))
	registry.mu.Lock()
	registry.since = start
	registry.eachCounter(func(count *counter) {
		if count.lastDial.Load() != 0 {
			count.lastLatency.Store(12345678)
			count.latencySum.Store(12345678)
			count.lastDial.Store(start.UnixNano())
		}
		if count.lastActive.Load() != 0 {
			count.lastActive.Store(start.UnixNano())
		}
		if count.lastUp.Load() != 0 {
			count.lastUp.Store(start.Add(250 * time.Millisecond).UnixNano())
		}
		if count.lastDown.Load() != 0 {
			count.lastDown.Store(start.Add(750 * time.Millisecond).UnixNano())
		}
	})
	registry.mu.Unlock()
	return registry
}

func closeOnCleanup(t *testing.T, closer io.Closer) {
	t.Helper()
	t.Cleanup(func() {
		if err := closer.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}
	})
}

func setDeadlines(t *testing.T, connections ...net.Conn) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for _, connection := range connections {
		if err := connection.SetDeadline(deadline); err != nil {
			t.Fatal(err)
		}
	}
}

func transferBytes(t *testing.T, writer, reader net.Conn, size int) {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, err := writer.Write(make([]byte, size))
		done <- err
	}()
	if _, err := io.ReadFull(reader, make([]byte, size)); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

type pipeListener struct {
	connection net.Conn
	err        error
	closed     bool
}

func (l *pipeListener) Accept() (net.Conn, error) { return l.connection, l.err }
func (l *pipeListener) Addr() net.Addr            { return l.connection.LocalAddr() }
func (l *pipeListener) Close() error {
	l.closed = true
	return nil
}

func dialRulePipe(t *testing.T, rule *Rule, address string) (net.Conn, net.Conn) {
	t.Helper()
	inner, peer := net.Pipe()
	closeOnCleanup(t, inner)
	closeOnCleanup(t, peer)
	wrapped := rule.WrapDialer(bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
		return inner, nil
	}))
	connected, err := wrapped.DialContext(context.Background(), "tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, connected)
	setDeadlines(t, connected, peer)
	return connected, peer
}

// ttPacket is one datagram of a ttPacketConn, with its peer.
type ttPacket struct {
	size int
	peer net.Addr
}

// ttPacketConn reads the datagrams queued in reads and discards every write.
type ttPacketConn struct {
	net.PacketConn
	reads  chan ttPacket
	closed bool
}

func (c *ttPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	packet, ok := <-c.reads
	if !ok {
		return 0, nil, net.ErrClosed
	}
	return packet.size, packet.peer, nil
}

func (c *ttPacketConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	return len(p), nil
}

func (c *ttPacketConn) Close() error {
	c.closed = true
	return nil
}

// ttAddressedConn is an accepted conn that also addresses datagrams: ReadFrom returns read from client, WriteTo takes any.
type ttAddressedConn struct {
	net.Conn
	client net.Addr
	read   string
}

func (c *ttAddressedConn) ReadFrom(b []byte) (int, net.Addr, error) {
	return copy(b, c.read), c.client, nil
}

func (c *ttAddressedConn) WriteTo(b []byte, _ net.Addr) (int, error) {
	return len(b), nil
}
