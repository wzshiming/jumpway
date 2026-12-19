package metrics

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
)

func TestConnDirection(t *testing.T) {
	for _, test := range []struct {
		name     string
		accepted bool
		up       int64
		down     int64
	}{
		{name: "accepted", accepted: true, up: 3, down: 5},
		{name: "dialed", up: 5, down: 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			inner, peer := net.Pipe()
			closeOnCleanup(t, peer)
			count := &counter{}
			wrapped := newConn(inner, count, test.accepted)
			closeOnCleanup(t, wrapped)
			setDeadlines(t, inner, peer)
			done := make(chan error, 1)
			go func() {
				_, err := peer.Write([]byte("abc"))
				done <- err
			}()
			if _, err := io.ReadFull(wrapped, make([]byte, 3)); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			go func() {
				_, err := io.ReadFull(peer, make([]byte, 5))
				done <- err
			}()
			if _, err := wrapped.Write([]byte("hello")); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if up, down := count.up.Load(), count.down.Load(); up != test.up || down != test.down {
				t.Fatalf("bytes = (%d, %d), want (%d, %d)", up, down, test.up, test.down)
			}
			if count.active.Load() != 1 || count.total.Load() != 1 || count.lastActive.Load() == 0 {
				t.Fatal("connection event not recorded")
			}
			// The wrapper copies as io.Copy would, counting, so that a copy between two TCP sockets may splice.
			if _, ok := interface{}(wrapped).(io.ReaderFrom); !ok {
				t.Fatal("wrapper must implement io.ReaderFrom")
			}
			if _, ok := interface{}(wrapped).(io.WriterTo); !ok {
				t.Fatal("wrapper must implement io.WriterTo")
			}
			var closing sync.WaitGroup
			for range 8 {
				closing.Go(func() {
					if err := wrapped.Close(); err != nil {
						t.Error(err)
					}
				})
			}
			closing.Wait()
			if err := wrapped.Close(); err != nil {
				t.Fatal(err)
			}
			if count.active.Load() != 0 || count.total.Load() != 1 {
				t.Fatal("repeated Close changed connection counts")
			}
		})
	}
}

func TestConnLastTransfer(t *testing.T) {
	for _, test := range []struct {
		name     string
		accepted bool
		read     bool
	}{
		{name: "accepted read", accepted: true, read: true},
		{name: "accepted write", accepted: true},
		{name: "dialed write"},
		{name: "dialed read", read: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			inner, peer := net.Pipe()
			closeOnCleanup(t, peer)
			count, extra := &counter{}, &counter{}
			wrapped := newConn(inner, count, test.accepted)
			wrapped.extra = extra
			closeOnCleanup(t, wrapped)
			setDeadlines(t, wrapped, peer)
			rebaseTransferClock(time.Now())
			before := time.Now().UnixNano()
			if test.read {
				transferBytes(t, peer, wrapped, 3)
			} else {
				transferBytes(t, wrapped, peer, 3)
			}
			after := time.Now().UnixNano()
			for _, current := range []*counter{count, extra} {
				last, untouched := current.lastUp.Load(), current.lastDown.Load()
				key, absent := "last_up", "last_down"
				if test.read != test.accepted {
					last, untouched = untouched, last
					key, absent = absent, key
				}
				if last < before || last > after || untouched != 0 {
					t.Fatalf("%s timestamp = %d, want in [%d, %d]; %s = %d, want zero", key, last, before, after, absent, untouched)
				}
				// The activity is the transfer's time, or the conn's opening when that was within transferResolution of it.
				if active := current.lastActive.Load(); active > last || active < last-transferResolution {
					t.Fatalf("activity = %d, want within %v before transfer time %d", active, time.Duration(transferResolution), last)
				}
				data, err := json.Marshal(current.stats())
				if err != nil {
					t.Fatal(err)
				}
				var object map[string]interface{}
				if err := json.Unmarshal(data, &object); err != nil {
					t.Fatal(err)
				}
				if want := time.Unix(0, last).UTC().Format(time.RFC3339Nano); object[key] != want {
					t.Fatalf("JSON %s = %#v, want %q", key, object[key], want)
				}
				if _, exists := object[absent]; exists {
					t.Fatalf("JSON contains untouched direction %s: %s", absent, data)
				}
			}
			if count.lastUp.Load() != extra.lastUp.Load() || count.lastDown.Load() != extra.lastDown.Load() {
				t.Fatal("primary and live counters used different transfer times")
			}
		})
	}
}

func TestConnCloseWrite(t *testing.T) {
	t.Run("unsupported", func(t *testing.T) {
		inner, peer := net.Pipe()
		closeOnCleanup(t, peer)
		wrapped := newConn(inner, &counter{}, false)
		closeOnCleanup(t, wrapped)
		if err := wrapped.CloseWrite(); !errors.Is(err, errors.ErrUnsupported) {
			t.Fatalf("CloseWrite = %v, want ErrUnsupported", err)
		}
	})
	t.Run("tcp", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		closeOnCleanup(t, listener)
		inner, err := net.DialTimeout("tcp", listener.Addr().String(), 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		wrapped := newConn(inner, &counter{}, false)
		closeOnCleanup(t, wrapped)
		peer, err := listener.Accept()
		if err != nil {
			t.Fatal(err)
		}
		closeOnCleanup(t, peer)
		setDeadlines(t, wrapped, peer)
		if err := wrapped.CloseWrite(); err != nil {
			t.Fatal(err)
		}
		if _, err := peer.Read(make([]byte, 1)); err != io.EOF {
			t.Fatalf("peer Read = %v, want EOF", err)
		}
		if _, err := peer.Write([]byte("ok")); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(wrapped, make([]byte, 2)); err != nil {
			t.Fatalf("read after CloseWrite: %v", err)
		}
	})
}

func TestListener(t *testing.T) {
	inner, peer := net.Pipe()
	closeOnCleanup(t, peer)
	count := &counter{}
	base := &pipeListener{connection: inner}
	wrapped := &listener{Listener: base, count: count}
	if wrapped.Addr() != base.Addr() {
		t.Fatal("listener address was not forwarded")
	}
	accepted, err := wrapped.Accept()
	if err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, accepted)
	if count.active.Load() != 1 || count.total.Load() != 1 || count.lastActive.Load() == 0 {
		t.Fatal("accept not counted")
	}
	if measured, ok := accepted.(*conn); !ok || !measured.accepted {
		t.Fatal("accepted connection has wrong direction")
	}
	if err := accepted.Close(); err != nil {
		t.Fatal(err)
	}
	if count.active.Load() != 0 {
		t.Fatal("accepted connection remains active after close")
	}
	base.err = net.ErrClosed
	if accepted, err := wrapped.Accept(); accepted != nil || !errors.Is(err, net.ErrClosed) {
		t.Fatalf("failed Accept = (%v, %v)", accepted, err)
	}
	if count.total.Load() != 1 {
		t.Fatal("failed accept changed total")
	}
	if err := wrapped.Close(); err != nil || !base.closed {
		t.Fatal("listener close was not forwarded")
	}
}

func TestDialersKeepFullConePacketConn(t *testing.T) {
	for _, level := range []string{"hop", "rule"} {
		t.Run(level, func(t *testing.T) {
			registry := NewRegistry()
			registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
			rule := registry.Rule("rule")
			dialer := rule.WrapDialer(ttDialing(ttFullConeSocket(t)))
			if level == "hop" {
				dialer = rule.HopWrapper(Forward)(0, "socks5://hop:1080", ttDialing(ttFullConeSocket(t)))
			}
			echo := ttUDPEcho(t)
			connected, err := dialer.DialContext(context.Background(), "udp", echo.String())
			if err != nil {
				t.Fatal(err)
			}
			closeOnCleanup(t, connected)
			ttEchoThrough(t, connected, echo, "first", 3)
			snapshot := registry.Snapshot().Rules[0]
			if level == "hop" {
				if stats := snapshot.Forward[0].URLs[0].Stats; stats.Up != 6 || stats.Down != 6 || stats.Active != 1 {
					t.Fatalf("hop = %+v, want active with 6 bytes each way from WriteTo, ReadFrom and Read", stats)
				}
				return
			}
			if len(snapshot.Targets) != 1 || snapshot.Targets[0].Stats.Up != 6 || snapshot.Targets[0].Stats.Down != 6 || snapshot.Targets[0].Network != "udp" {
				t.Fatalf("targets = %+v, want one udp with 6 bytes each way from WriteTo, ReadFrom and Read", snapshot.Targets)
			}
			if len(snapshot.Connections) != 1 || snapshot.Connections[0].Stats.Up != 6 || snapshot.Connections[0].Stats.Down != 6 || snapshot.Connections[0].Network != "udp" {
				t.Fatalf("connections = %+v, want one udp with 6 bytes each way from WriteTo, ReadFrom and Read", snapshot.Connections)
			}
		})
	}
}

func TestDialedConnsWithoutFullConeAreNotPacketConns(t *testing.T) {
	plain, peer := net.Pipe()
	closeOnCleanup(t, peer)
	connected, err := net.Dial("udp", ttUDPEcho(t).String())
	if err != nil {
		t.Fatal(err)
	}
	for name, inner := range map[string]net.Conn{"plain": plain, "connected UDP": connected} {
		registry := NewRegistry()
		registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
		rule := registry.Rule("rule")
		for level, dialer := range map[string]bridge.Dialer{
			"hop":  rule.HopWrapper(Forward)(0, "socks5://hop:1080", ttDialing(inner)),
			"rule": rule.WrapDialer(ttDialing(inner)),
		} {
			wrapped, err := dialer.DialContext(context.Background(), "udp", "192.0.2.1:53")
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := wrapped.(net.PacketConn); ok {
				t.Errorf("%s conn wrapped at the %s level is a net.PacketConn, want not", name, level)
			}
		}
		inner.Close()
	}
}

// ttFullConeSocket is an unconnected UDP socket on IPv4 loopback that is not a *net.UDPConn.
func ttFullConeSocket(t *testing.T) net.Conn {
	t.Helper()
	socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, socket)
	return struct{ *net.UDPConn }{socket}
}

func ttDialing(conn net.Conn) bridge.Dialer {
	return bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) { return conn, nil })
}

// ttEchoThrough sends payload's first size bytes to echo twice by WriteTo and reads the echoes by ReadFrom and Read.
func ttEchoThrough(t *testing.T, connected net.Conn, echo *net.UDPAddr, payload string, size int) {
	t.Helper()
	packet, ok := connected.(net.PacketConn)
	if !ok {
		t.Fatalf("wrapped %T is not a net.PacketConn", connected)
	}
	connected.SetDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 64)
	if _, err := packet.WriteTo([]byte(payload[:size]), echo); err != nil {
		t.Fatal(err)
	}
	if n, source, err := packet.ReadFrom(buf); err != nil || n != size || source.String() != echo.String() {
		t.Fatalf("ReadFrom = %d, %v, %v; want %d bytes from %s", n, source, err, size, echo)
	}
	if _, err := packet.WriteTo([]byte(payload[:size]), echo); err != nil {
		t.Fatal(err)
	}
	if n, err := connected.Read(buf); err != nil || n != size {
		t.Fatalf("Read = %d, %v; want %d bytes", n, err, size)
	}
}

// ttUDPEcho serves a UDP echo on IPv4 loopback until the test ends and returns its address.
func ttUDPEcho(t *testing.T) *net.UDPAddr {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, conn)
	go func() {
		buf := make([]byte, 64)
		for {
			n, source, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			conn.WriteTo(buf[:n], source)
		}
	}()
	return conn.LocalAddr().(*net.UDPAddr)
}

func TestTransferTimesLagWithinTheResolution(t *testing.T) {
	count := &counter{}
	rebaseTransferClock(time.Now())
	first := transferNow()
	count.addBytes(true, 1, first)
	// A transfer within transferResolution leaves the times alone, one later moves them on.
	count.addBytes(true, 1, first+transferResolution-1)
	if got := count.lastUp.Load(); got != first || count.lastActive.Load() != first {
		t.Fatalf("after a transfer within the resolution: last up %d, active %d; want %d", got, count.lastActive.Load(), first)
	}
	count.addBytes(true, 1, first+transferResolution)
	if got := count.lastUp.Load(); got != first+transferResolution || count.lastActive.Load() != got {
		t.Fatalf("after a transfer past the resolution: last up %d, active %d; want %d", got, count.lastActive.Load(), first+transferResolution)
	}
	// An earlier time never moves them back.
	count.addBytes(true, 1, first)
	if got := count.lastUp.Load(); got != first+transferResolution || count.up.Load() != 4 {
		t.Fatalf("after an earlier transfer: last up %d, up %d", got, count.up.Load())
	}
}

func TestTransferClockReadsTheWallClock(t *testing.T) {
	rebaseTransferClock(time.Now())
	before := time.Now().UnixNano()
	now := transferNow()
	after := time.Now().UnixNano()
	if now < before-int64(time.Millisecond) || now > after+int64(time.Millisecond) {
		t.Fatalf("transferNow = %d, want about [%d, %d]", now, before, after)
	}
}
