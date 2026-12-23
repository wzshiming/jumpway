package engine

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/tproxy"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
)

// ttListenerTo is the PacketListenerTo of a fake TPROXY helper: it says the destination each socket was opened for.
type ttListenerTo struct {
	mu         sync.Mutex
	listened   int
	listenedTo []string
}

func (l *ttListenerTo) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	l.mu.Lock()
	l.listened++
	l.mu.Unlock()
	var lc net.ListenConfig
	return lc.ListenPacket(ctx, network, address)
}

func (l *ttListenerTo) ListenPacketTo(ctx context.Context, network, address, destination string) (net.PacketConn, error) {
	l.mu.Lock()
	l.listenedTo = append(l.listenedTo, network+" to "+destination)
	l.mu.Unlock()
	var lc net.ListenConfig
	return lc.ListenPacket(ctx, network, "127.0.0.1:0")
}

// ttDirectListener counts the sockets of direct UDP.
type ttDirectListener struct {
	mu       sync.Mutex
	listened int
}

func (l *ttDirectListener) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	l.mu.Lock()
	l.listened++
	l.mu.Unlock()
	var lc net.ListenConfig
	return lc.ListenPacket(ctx, "udp4", "127.0.0.1:0")
}

func ttUDPEchoAddr(t *testing.T) *net.UDPAddr {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			conn.WriteTo(buf[:n], from)
		}
	}()
	return conn.LocalAddr().(*net.UDPAddr)
}

func ttEcho(t *testing.T, conn net.PacketConn, to net.Addr) {
	t.Helper()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.WriteTo([]byte("udp"), to); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 16)
	n, from, err := conn.ReadFrom(buf)
	if err != nil || string(buf[:n]) != "udp" || from.String() != to.String() {
		t.Fatalf("echo = %q from %v, %v; want udp from %s", buf[:n], from, err, to)
	}
}

func TestSplitEscapeOpensEachUDPSessionForItsFirstDestination(t *testing.T) {
	echo := ttUDPEchoAddr(t)
	var escape tproxyelevated.Escape
	helper, direct := &ttListenerTo{}, &ttDirectListener{}
	split := splitEscape{escape: &escape, dialer: &net.Dialer{}, packet: direct}
	relayer := tproxyelevated.Relayer{
		Open: func(context.Context, tproxy.Config) (*tproxy.Capture, error) {
			return &tproxy.Capture{Backend: "fake"}, nil
		},
		Serve: func(ctx context.Context, _ *tproxy.Capture, _ netflow.Handler, _ tproxy.Options) error {
			<-ctx.Done()
			return ctx.Err()
		},
		PacketListener: helper,
	}
	ctx, cancel := context.WithCancel(context.Background())
	up := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- tproxyelevated.Serve(ctx, tproxy.Config{}, netflow.HandlerFunc(func(context.Context, netflow.Flow) {}), tproxyelevated.Options{
			Escape: &escape,
			// The process opens the sockets itself on Windows.
			PacketListener: helper,
			Up:             func(string) { close(up) },
			Run: func(ctx context.Context, args []string, out io.Writer, _ tproxyelevated.RunFunc) error {
				return relayer.Run(ctx, args, out)
			},
		})
	}()
	select {
	case <-up:
	case err := <-done:
		cancel()
		t.Fatalf("the fake helper stopped: %v", err)
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("the fake helper did not come up")
	}
	stopped := false
	defer func() {
		cancel()
		if !stopped {
			<-done
		}
	}()

	session, err := split.ListenPacket(context.Background(), "udp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if local := session.LocalAddr().String(); local != (&net.UDPAddr{}).String() {
		t.Errorf("LocalAddr before the first datagram = %s, want the zero address", local)
	}
	// A read before the first datagram keeps its deadline.
	session.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	if _, _, err := session.ReadFrom(make([]byte, 16)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("ReadFrom before the first datagram = %v, want the deadline exceeded", err)
	}
	ttEcho(t, session, echo)
	ttEcho(t, session, echo)
	helper.mu.Lock()
	listenedTo, listened := slices.Clone(helper.listenedTo), helper.listened
	helper.mu.Unlock()
	if want := []string{"udp to " + echo.String()}; !slices.Equal(listenedTo, want) || listened != 0 {
		t.Fatalf("the helper listened %d times and for %q, want once for %q", listened, listenedTo, want)
	}

	// Once the helper stopped, a session opens direct.
	cancel()
	<-done
	stopped = true
	later, err := split.ListenPacket(context.Background(), "udp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer later.Close()
	ttEcho(t, later, echo)
	direct.mu.Lock()
	defer direct.mu.Unlock()
	if direct.listened != 1 {
		t.Fatalf("direct UDP listened %d times once the helper stopped, want 1", direct.listened)
	}
}
