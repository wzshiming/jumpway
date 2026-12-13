package tunproxy

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/wzshiming/netflow"
)

func TestIsTunnelDatagram(test *testing.T) {
	wireGuard := func(kind byte, size int) []byte {
		b := make([]byte, size)
		b[0] = kind
		for i := 4; i < size; i++ {
			b[i] = 0xa5
		}
		return b
	}
	for _, scenario := range []struct {
		name string
		b    []byte
		want bool
	}{
		{"handshake initiation", wireGuard(1, 148), true},
		{"handshake response", wireGuard(2, 92), true},
		{"cookie reply", wireGuard(3, 64), true},
		{"keepalive", wireGuard(4, 32), true},
		{"transport data", wireGuard(4, 16+1280+16), true},
		{"disco", append([]byte("TS\xf0\x9f\x92\xac"), make([]byte, 40)...), true},
		{"initiation of another length", wireGuard(1, 149), false},
		{"transport data not padded", wireGuard(4, 33), false},
		{"type 5", wireGuard(5, 32), false},
		{"reserved bytes set", append([]byte{4, 0, 1, 0}, make([]byte, 28)...), false},
		{"QUIC initial", append([]byte{0xc0, 0, 0, 0, 1}, make([]byte, 1195)...), false},
		{"STUN binding request", append([]byte{0, 1, 0, 0, 0x21, 0x12, 0xa4, 0x42}, make([]byte, 12)...), false},
		{"empty", nil, false},
	} {
		if got := isTunnelDatagram(scenario.b); got != scenario.want {
			test.Errorf("%s: isTunnelDatagram = %v, want %v", scenario.name, got, scenario.want)
		}
	}
}

// ttListener opens loopback UDP sockets, or fails with err, and keeps them.
type ttListener struct {
	err error

	mu      sync.Mutex
	sockets []net.PacketConn
}

func (l *ttListener) ListenPacket(ctx context.Context, network, _ string) (net.PacketConn, error) {
	if l.err != nil {
		return nil, l.err
	}
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	l.sockets = append(l.sockets, pc)
	l.mu.Unlock()
	return pc, nil
}

func (l *ttListener) opened() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.sockets)
}

var _ netflow.PacketListener = (*ttListener)(nil)

// ttEcho is a UDP server that answers every datagram with its own address, so the reply tells the socket it went to.
func ttEcho(test *testing.T) *net.UDPConn {
	server, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { server.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			_, addr, err := server.ReadFrom(buf)
			if err != nil {
				return
			}
			server.WriteTo([]byte(addr.String()), addr)
		}
	}()
	return server
}

func TestSplitTunnelsMovesASessionToDirectAtItsFirstTunnelDatagram(test *testing.T) {
	server := ttEcho(test)
	inner, direct := &ttListener{}, &ttListener{}
	pc, err := splitTunnels(inner, direct).ListenPacket(context.Background(), "udp4", ":0")
	if err != nil {
		test.Fatal(err)
	}
	defer pc.Close()
	if inner.opened() != 0 || direct.opened() != 0 {
		test.Fatal("a socket was opened before the first datagram")
	}
	replies := make(chan string, 8)
	go func() {
		buf := make([]byte, 2048)
		for {
			n, _, err := pc.ReadFrom(buf)
			if err != nil {
				close(replies)
				return
			}
			replies <- string(buf[:n])
		}
	}()
	reply := func() string {
		select {
		case r := <-replies:
			return r
		case <-time.After(5 * time.Second):
			test.Fatal("no reply")
			return ""
		}
	}
	keepalive := make([]byte, 32)
	keepalive[0] = 4

	if _, err := pc.WriteTo([]byte("hello"), server.LocalAddr()); err != nil {
		test.Fatal(err)
	}
	if got := reply(); inner.opened() != 1 || got != inner.sockets[0].LocalAddr().String() {
		test.Fatalf("the first datagram went from %s, want inner's socket", got)
	}
	if _, err := pc.WriteTo(keepalive, server.LocalAddr()); err != nil {
		test.Fatal(err)
	}
	if got := reply(); direct.opened() != 1 || got != direct.sockets[0].LocalAddr().String() {
		test.Fatalf("the WireGuard datagram went from %s, want direct's socket", got)
	}
	// The session stays with direct, the socket of inner is closed.
	if _, err := pc.WriteTo([]byte("again"), server.LocalAddr()); err != nil {
		test.Fatal(err)
	}
	if got := reply(); got != direct.sockets[0].LocalAddr().String() || inner.opened() != 1 || direct.opened() != 1 {
		test.Fatalf("the next datagram went from %s, want direct's socket", got)
	}
	if _, err := inner.sockets[0].WriteTo([]byte("x"), server.LocalAddr()); !errors.Is(err, net.ErrClosed) {
		test.Fatalf("inner's socket still open: %v", err)
	}
	pc.Close()
	if _, ok := <-replies; ok {
		test.Fatal("a reply after Close")
	}
}

func TestSplitTunnelsCarriesTunnelsThatInnerRefuses(test *testing.T) {
	server := ttEcho(test)
	refused := errors.New("udp blocked")
	inner, direct := &ttListener{err: refused}, &ttListener{}
	pc, _ := splitTunnels(inner, direct).ListenPacket(context.Background(), "udp4", ":0")
	defer pc.Close()
	disco := append([]byte("TS\xf0\x9f\x92\xac"), make([]byte, 40)...)
	if _, err := pc.WriteTo(disco, server.LocalAddr()); err != nil {
		test.Fatal(err)
	}
	pc.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 2048)
	n, _, err := pc.ReadFrom(buf)
	if err != nil || string(buf[:n]) != direct.sockets[0].LocalAddr().String() {
		test.Fatalf("read %q, %v, want the reply to direct's socket", buf[:n], err)
	}
	if _, err := pc.WriteTo([]byte("plain"), server.LocalAddr()); err != nil {
		test.Fatalf("a plain datagram after the tunnel's: %v", err)
	}

	other, _ := splitTunnels(inner, direct).ListenPacket(context.Background(), "udp4", ":0")
	defer other.Close()
	if _, err := other.WriteTo([]byte("plain"), server.LocalAddr()); !errors.Is(err, refused) {
		test.Fatalf("a plain first datagram: %v, want inner's error", err)
	}
}

func TestSplitTunnelsCloseEndsAReadBeforeTheFirstDatagram(test *testing.T) {
	pc, _ := splitTunnels(&ttListener{}, &ttListener{}).ListenPacket(context.Background(), "udp4", ":0")
	done := make(chan error)
	go func() {
		_, _, err := pc.ReadFrom(make([]byte, 16))
		done <- err
	}()
	time.Sleep(10 * time.Millisecond)
	pc.Close()
	select {
	case err := <-done:
		if !errors.Is(err, net.ErrClosed) {
			test.Fatalf("read ended with %v, want net.ErrClosed", err)
		}
	case <-time.After(5 * time.Second):
		test.Fatal("the read did not end")
	}
	if _, err := pc.WriteTo([]byte("x"), &net.UDPAddr{}); !errors.Is(err, net.ErrClosed) {
		test.Fatalf("write after Close: %v", err)
	}
}
