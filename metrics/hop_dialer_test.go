package metrics

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/wzshiming/bridge"
)

func TestHopDialer(t *testing.T) {
	inner, peer := net.Pipe()
	closeOnCleanup(t, peer)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	failure := errors.New("dial failed")
	var dialErr error
	count := &counter{}
	wrapped := &hopDialer{count: count, inner: bridge.DialFunc(func(callCtx context.Context, network, address string) (net.Conn, error) {
		if callCtx != ctx || network != "tcp" || address != "example.com:443" {
			t.Fatal("dial arguments were not forwarded")
		}
		if dialErr != nil {
			return nil, dialErr
		}
		// Outlasts the 15.6 ms Windows clock tick so the dial never measures 0.
		time.Sleep(20 * time.Millisecond)
		return inner, nil
	})}
	connected, err := wrapped.DialContext(ctx, "tcp", "example.com:443")
	if err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, connected)
	if count.dials.Load() != 1 || count.dialFailures.Load() != 0 || count.lastLatency.Load() <= 0 {
		t.Fatal("successful dial not measured")
	}
	if count.latencySum.Load() != count.lastLatency.Load() {
		t.Fatal("successful latency not included in sum")
	}
	if measured, ok := connected.(*conn); !ok || measured.accepted {
		t.Fatal("dialed connection has wrong direction")
	}
	if err := connected.Close(); err != nil {
		t.Fatal(err)
	}
	latency := count.lastLatency.Load()
	dialErr = failure
	connected, err = wrapped.DialContext(ctx, "tcp", "example.com:443")
	if connected != nil || !errors.Is(err, failure) {
		t.Fatalf("failed dial = (%v, %v)", connected, err)
	}
	if count.dials.Load() != 2 || count.dialFailures.Load() != 1 {
		t.Fatal("failed attempt not counted")
	}
	if count.lastLatency.Load() != latency || count.latencySum.Load() != latency {
		t.Fatal("failed attempt changed successful dial latency")
	}
	if count.active.Load() != 0 || count.total.Load() != 1 {
		t.Fatal("failed attempt changed connection counts")
	}
}

type listenDialer struct {
	bridge.Dialer
	bridge.ListenConfig
}

func TestHopDialerListen(t *testing.T) {
	for _, test := range []struct {
		name      string
		supported bool
		listenErr error
	}{
		{name: "success", supported: true},
		{name: "failure", supported: true, listenErr: net.ErrClosed},
		{name: "unsupported"},
	} {
		t.Run(test.name, func(t *testing.T) {
			inner, peer := net.Pipe()
			closeOnCleanup(t, inner)
			closeOnCleanup(t, peer)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var base bridge.Dialer = bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
				t.Fatal("Listen called DialContext")
				return nil, errors.ErrUnsupported
			})
			if test.supported {
				base = &listenDialer{Dialer: base, ListenConfig: bridge.ListenConfigFunc(func(callCtx context.Context, network, address string) (net.Listener, error) {
					if callCtx != ctx || network != "tcp" || address != "127.0.0.1:0" {
						t.Fatal("listen arguments were not forwarded")
					}
					if test.listenErr != nil {
						return nil, test.listenErr
					}
					return &pipeListener{connection: inner}, nil
				})}
			}
			count := &counter{}
			var wrapped bridge.Dialer = &hopDialer{inner: base, count: count}
			config, ok := wrapped.(bridge.ListenConfig)
			if !ok {
				t.Fatal("hop dialer lost ListenConfig")
			}
			listening, err := config.Listen(ctx, "tcp", "127.0.0.1:0")
			if !test.supported {
				if listening != nil || err == nil || !errors.Is(err, errors.ErrUnsupported) {
					t.Fatalf("unsupported Listen = (%v, %v)", listening, err)
				}
				return
			}
			if test.listenErr != nil {
				if listening != nil || !errors.Is(err, test.listenErr) {
					t.Fatalf("failed Listen = (%v, %v)", listening, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			closeOnCleanup(t, listening)
			accepted, err := listening.Accept()
			if err != nil {
				t.Fatal(err)
			}
			closeOnCleanup(t, accepted)
			if count.active.Load() != 1 || count.total.Load() != 1 || count.dials.Load() != 0 {
				t.Fatal("remote accept not counted independently of dials")
			}
			setDeadlines(t, accepted, peer)
			done := make(chan error, 1)
			go func() {
				_, err := peer.Write([]byte("up"))
				done <- err
			}()
			if size, err := accepted.Read(make([]byte, 2)); err != nil || size != 2 {
				t.Fatalf("accepted Read = (%d, %v)", size, err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if count.up.Load() != 2 || count.down.Load() != 0 {
				t.Fatal("remote accept has wrong byte direction")
			}
		})
	}
}
