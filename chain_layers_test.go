package jumpway

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/bridge/config"
	"github.com/wzshiming/permuteproxy"
	_ "github.com/wzshiming/permuteproxy/protocols/all"
)

// A way's hop is any permuteproxy URI, its scheme a proxy over layers joined with '+', such as socks5+snappy+tls.
func TestNewChainDialerStackedLayers(t *testing.T) {
	echo := ttTCPEcho(t)
	for _, scheme := range []string{
		"socks5+snappy+tls",
		"socks4+lz4+tls",
		"https",
		"http+zstd+quic",
		"ssh+zstd",
	} {
		t.Run(scheme, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			uri := scheme + "://user:pass@" + ttReservePort(t) + "?tls_self_signed=true&tls_skip_verify=true"
			if scheme == "ssh+zstd" {
				uri = scheme + "://user:pass@" + ttReservePort(t)
			}
			server, err := permuteproxy.NewServer(uri)
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- server.Run(ctx) }()
			t.Cleanup(func() {
				server.Close()
				<-done
			})

			var wrapped []string
			dialer, err := NewChainDialer(ctx, chain.Local, []config.Node{{LB: []string{uri}}}, func(index int, url string, dialer bridge.Dialer) bridge.Dialer {
				wrapped = append(wrapped, url)
				return dialer
			})
			if err != nil {
				t.Fatal(err)
			}
			var conn net.Conn
			for conn == nil {
				conn, err = dialer.DialContext(ctx, "tcp", echo)
				if err != nil {
					select {
					case <-ctx.Done():
						t.Fatalf("dial %s through %s: %v", echo, scheme, err)
					case <-time.After(20 * time.Millisecond):
					}
				}
			}
			defer conn.Close()
			if _, err := conn.Write([]byte("ping")); err != nil {
				t.Fatal(err)
			}
			buf := make([]byte, 4)
			if _, err := io.ReadFull(conn, buf); err != nil || string(buf) != "ping" {
				t.Fatalf("read %q, %v; want ping", buf, err)
			}
			if len(wrapped) != 1 || wrapped[0] != uri {
				t.Fatalf("wrapped hops = %q, want [%q]", wrapped, uri)
			}
		})
	}
}

// ttTCPEcho serves a TCP echo on IPv4 loopback until the test ends and returns its address.
func ttTCPEcho(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				io.Copy(conn, conn)
			}()
		}
	}()
	return listener.Addr().String()
}

// ttReservePort returns a loopback address whose port was free over TCP and UDP a moment ago.
func ttReservePort(t *testing.T) string {
	t.Helper()
	for range 10 {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		address := listener.Addr().String()
		packet, err := net.ListenPacket("udp", address)
		listener.Close()
		if err == nil {
			packet.Close()
			return address
		}
	}
	t.Fatal("no port free over both TCP and UDP")
	return ""
}

// An SSH hop over layers binds as a plain one does: the remote entry of a rule may be ssh+tls://.
func TestNewListenConfigSSHOverLayers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	uri := "ssh+tls://user:pass@" + ttReservePort(t) + "?tls_self_signed=true&tls_skip_verify=true"
	server, err := permuteproxy.NewServer(uri)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- server.Run(ctx) }()
	t.Cleanup(func() {
		server.Close()
		<-done
	})
	listenConfig, err := NewListenConfig(ctx, chain.Local, []config.Node{{LB: []string{uri}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var listener net.Listener
	for listener == nil {
		listener, err = listenConfig.Listen(ctx, "tcp", "127.0.0.1:0")
		if err != nil {
			select {
			case <-ctx.Done():
				t.Fatalf("listen through %s: %v", uri, err)
			case <-time.After(20 * time.Millisecond):
			}
		}
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			accepted <- conn
		}
	}()
	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	select {
	case remote := <-accepted:
		remote.Close()
	case <-ctx.Done():
		t.Fatal("the remote listener accepted nothing")
	}
}
