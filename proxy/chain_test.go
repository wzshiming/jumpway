package proxy

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/bridge/config"
	"github.com/wzshiming/httpproxy"
	"github.com/wzshiming/jumpway/internal/testutil"
	"github.com/wzshiming/permuteproxy"
	_ "github.com/wzshiming/permuteproxy/protocols/all"
	_ "github.com/wzshiming/permuteproxy/protocols/httpproxy"
	"github.com/wzshiming/sshproxy"
	"golang.org/x/crypto/ssh"
)

// testHop builds the client of a testhop:// URL over the previous hop; the test dialing one sets it.
var testHop func(previous permuteproxy.Network, address string) (permuteproxy.Network, error)

func init() {
	permuteproxy.RegisterNetwork("testhop", permuteproxy.NetworkSpec{
		Plane:       permuteproxy.Stream,
		AddressKind: permuteproxy.AddressHost,
		NewClient: func(previous permuteproxy.Network, address string) (permuteproxy.Network, error) {
			return testHop(previous, address)
		},
	})
}

// useTestHop makes the testhop:// URLs build with build until the test ends.
func useTestHop(t *testing.T, build func(previous permuteproxy.Network, address string) (permuteproxy.Network, error)) {
	testHop = build
	t.Cleanup(func() { testHop = nil })
}

func TestNewChainDialerHopOrder(t *testing.T) {
	type hop struct {
		index int
		url   string
	}
	var mu sync.Mutex
	var calls []string
	var built []string
	var wrapped []hop
	type key struct{}
	ctx := context.WithValue(context.Background(), key{}, "forwarded")
	target := "target.example:443"
	base := bridge.DialFunc(func(callCtx context.Context, network, address string) (net.Conn, error) {
		if callCtx.Value(key{}) != "forwarded" || network != "tcp" || address != target {
			t.Error("dial arguments were not forwarded to the base dialer")
		}
		mu.Lock()
		calls = append(calls, "base")
		mu.Unlock()
		client, server := net.Pipe()
		server.Close()
		return client, nil
	})
	useTestHop(t, func(previous permuteproxy.Network, address string) (permuteproxy.Network, error) {
		url := "testhop://" + address
		mu.Lock()
		built = append(built, url)
		mu.Unlock()
		return permuteproxy.NetworkFuncs{DialContextFunc: func(ctx context.Context, network, target string) (net.Conn, error) {
			mu.Lock()
			calls = append(calls, url)
			mu.Unlock()
			if address == "down" {
				return nil, errors.New("hop down")
			}
			return previous.DialContext(ctx, network, target)
		}}, nil
	})
	for _, testCase := range []struct {
		name      string
		way       []config.Node
		wrap      bool
		dials     int
		wantCalls []string
	}{
		{
			name: "two_hops",
			way: []config.Node{
				{LB: []string{"testhop://exit"}},
				{LB: []string{"testhop://entry"}},
			},
			wrap:      true,
			dials:     2,
			wantCalls: slices.Repeat([]string{"testhop://exit", "testhop://entry", "base"}, 2),
		},
		{
			name: "nil_wrapper",
			way: []config.Node{
				{LB: []string{"testhop://exit"}},
				{LB: []string{"testhop://entry"}},
			},
			dials:     2,
			wantCalls: slices.Repeat([]string{"testhop://exit", "testhop://entry", "base"}, 2),
		},
		{
			name:      "load_balancing",
			way:       []config.Node{{LB: []string{"testhop://a", "testhop://b"}}},
			wrap:      true,
			dials:     4,
			wantCalls: slices.Repeat([]string{"testhop://a", "base", "testhop://b", "base"}, 2),
		},
		{
			// The failed URL counts as nine uses, so the dials after the failover stay on the other.
			name:      "failover_to_the_least_used_url",
			way:       []config.Node{{LB: []string{"testhop://down", "testhop://up"}}},
			wrap:      true,
			dials:     3,
			wantCalls: append([]string{"testhop://down"}, slices.Repeat([]string{"testhop://up", "base"}, 3)...),
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			mu.Lock()
			calls, built, wrapped = nil, nil, nil
			mu.Unlock()
			var wrap HopWrapper
			if testCase.wrap {
				wrap = func(index int, url string, dialer bridge.Dialer) bridge.Dialer {
					mu.Lock()
					wrapped = append(wrapped, hop{index: index, url: url})
					mu.Unlock()
					return dialer
				}
			}
			dialer, err := NewChainDialer(ctx, base, testCase.way, wrap)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := dialer.(bridge.ListenConfig); !ok {
				t.Fatalf("non-empty chain %T does not implement bridge.ListenConfig", dialer)
			}
			mu.Lock()
			if len(wrapped) != 0 || len(calls) != 0 || len(built) != 0 {
				t.Errorf("chain construction built %v, wrapped %v and dialed %v, want lazy construction", built, wrapped, calls)
			}
			mu.Unlock()
			for range testCase.dials {
				conn, err := dialer.DialContext(ctx, "tcp", target)
				if err != nil {
					t.Fatal(err)
				}
				conn.Close()
			}
			var wantBuilt []string
			var wantWrapped []hop
			for index, node := range testCase.way {
				for _, url := range node.LB {
					wantBuilt = append(wantBuilt, url)
					if testCase.wrap {
						wantWrapped = append(wantWrapped, hop{index: index, url: url})
					}
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(built, wantBuilt) {
				t.Errorf("built hops = %v, want %v", built, wantBuilt)
			}
			if !slices.Equal(wrapped, wantWrapped) {
				t.Errorf("wrapped hops = %v, want %v", wrapped, wantWrapped)
			}
			if !slices.Equal(calls, testCase.wantCalls) {
				t.Errorf("dial order = %v, want %v", calls, testCase.wantCalls)
			}
		})
	}
}

func TestNewChainDialerEmpty(t *testing.T) {
	base := &net.Dialer{}
	for _, way := range [][]config.Node{nil, {}} {
		dialer, err := NewChainDialer(context.Background(), base, way, func(index int, url string, dialer bridge.Dialer) bridge.Dialer {
			t.Error("empty way invoked the hop wrapper")
			return dialer
		})
		if err != nil {
			t.Fatal(err)
		}
		if dialer != base {
			t.Fatalf("empty way returned %v, want the base dialer %v", dialer, base)
		}
	}
}

func TestNewChainDialerUnsupportedScheme(t *testing.T) {
	ctx := context.Background()
	way := []config.Node{{LB: []string{"testunsupported://proxy"}}}
	dialer, err := NewChainDialer(ctx, &net.Dialer{}, way, nil)
	if err != nil {
		t.Fatalf("unsupported scheme failed at build time: %v", err)
	}
	conn, err := dialer.DialContext(ctx, "tcp", "target.example:443")
	if conn != nil {
		conn.Close()
		t.Error("unsupported scheme returned a connection")
	}
	if err == nil || !strings.Contains(err.Error(), "testunsupported") {
		t.Fatalf("dial error = %v, want an error mentioning the unsupported scheme", err)
	}
}

func TestNewChainDialerFailsOverToTheLeastUsedURL(t *testing.T) {
	ctx := context.Background()
	var mu sync.Mutex
	var calls []string
	useTestHop(t, func(previous permuteproxy.Network, address string) (permuteproxy.Network, error) {
		return permuteproxy.NetworkFuncs{DialContextFunc: func(ctx context.Context, network, target string) (net.Conn, error) {
			mu.Lock()
			calls = append(calls, address)
			mu.Unlock()
			if address == "down" {
				return nil, errors.New("hop down")
			}
			client, server := net.Pipe()
			server.Close()
			return client, nil
		}}, nil
	})
	dialer, err := NewChainDialer(ctx, &net.Dialer{}, []config.Node{{LB: []string{"testhop://down", "testhop://up"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		conn, err := dialer.DialContext(ctx, "tcp", "target.example:443")
		if err != nil {
			t.Fatal(err)
		}
		conn.Close()
	}
	// The failed URL counts as nine uses, so the dials after the failover stay on the other.
	if want := []string{"down", "up", "up", "up"}; !slices.Equal(calls, want) {
		t.Fatalf("hop dials = %v, want %v", calls, want)
	}
}

// TestNewChainDialerSSHHopSurvivesRejectedDial and TestSSHHopSurvivesRejectedDial are near duplicates, both kept: an
// open SSH tunnel must survive a dial the server rejects, whether the hop is built by NewChainDialer or by
// chain.Default without its NO_PROXY shunt.
func TestNewChainDialerSSHHopSurvivesRejectedDial(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	echo := startTCPEcho(t)
	server, err := sshproxy.NewSimpleServer("ssh://u:p@127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server.Context = ctx
	if err := server.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	proxyURL := server.ProxyURL()
	dialer, err := NewChainDialer(ctx, chain.Local, []config.Node{{LB: []string{proxyURL}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	first, err := dialer.DialContext(ctx, "tcp", echo)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	roundTrip := func(message string) {
		t.Helper()
		if err := first.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
			guard := time.AfterFunc(2*time.Second, func() { first.Close() })
			defer guard.Stop()
		}
		if _, err := io.WriteString(first, message); err != nil {
			t.Fatalf("first SSH tunnel write %q: %v", message, err)
		}
		reply := make([]byte, len(message))
		if _, err := io.ReadFull(first, reply); err != nil {
			t.Fatalf("first SSH tunnel read %q: %v", message, err)
		}
		if string(reply) != message {
			t.Fatalf("first SSH tunnel echoed %q, want %q", reply, message)
		}
	}
	roundTrip("before rejected dial\n")
	rejected, err := dialer.DialContext(ctx, "tcp", "127.0.0.1:1")
	if rejected != nil {
		rejected.Close()
		t.Fatal("rejected dial returned a connection")
	}
	var channelError *ssh.OpenChannelError
	if !errors.As(err, &channelError) {
		t.Fatalf("rejected dial error = %v, want *ssh.OpenChannelError", err)
	}
	roundTrip("after rejected dial\n")
}

func TestSSHHopSurvivesRejectedDial(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	echo := startTCPEcho(t)
	server, err := sshproxy.NewSimpleServer("ssh://u:p@127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server.Context = ctx
	if err := server.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	// Mirrors a port-forward rule: one chain per hop URL, no NO_PROXY shunt.
	forwardChain := *chain.Default
	forwardChain.DialerFunc = nil
	dialer, err := forwardChain.BridgeChainWithConfig(ctx, chain.Local, config.Node{LB: []string{server.ProxyURL()}})
	if err != nil {
		t.Fatal(err)
	}
	first, err := dialer.DialContext(ctx, "tcp", echo)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	roundTrip := func(message string) {
		t.Helper()
		if err := first.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
			guard := time.AfterFunc(2*time.Second, func() { first.Close() })
			defer guard.Stop()
		}
		if _, err := io.WriteString(first, message); err != nil {
			t.Fatalf("first SSH tunnel write %q: %v", message, err)
		}
		reply := make([]byte, len(message))
		if _, err := io.ReadFull(first, reply); err != nil {
			t.Fatalf("first SSH tunnel read %q: %v", message, err)
		}
		if string(reply) != message {
			t.Fatalf("first SSH tunnel echoed %q, want %q", reply, message)
		}
	}
	roundTrip("before rejected dial\n")
	rejected, err := dialer.DialContext(ctx, "tcp", "127.0.0.1:1")
	if rejected != nil {
		rejected.Close()
		t.Fatal("rejected dial returned a connection")
	}
	var channelError *ssh.OpenChannelError
	if !errors.As(err, &channelError) {
		t.Fatalf("rejected dial error = %v, want *ssh.OpenChannelError", err)
	}
	roundTrip("after rejected dial\n")
}

func TestNewChainDialerSOCKS5HopRelaysThroughBaseListenPacket(t *testing.T) {
	ctx := context.Background()
	hop, err := httpproxy.NewSimpleServer("http://127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err := hop.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hop.Close() })
	socksNode := config.Node{LB: []string{"socks5://" + startSOCKS5Proxy(t, chain.Local)}}
	hopNode := config.Node{LB: []string{hop.ProxyURL()}}
	for _, testCase := range []struct {
		name string
		way  []config.Node
	}{
		{name: "behind_http_hop", way: []config.Node{socksNode, hopNode}},
		{name: "behind_two_http_hops", way: []config.Node{socksNode, hopNode, hopNode}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			var listens atomic.Int32
			record := make(chan listenPacketCall, 4)
			// Hiding each hop's methods, as metrics does, must not matter.
			dialer, err := NewChainDialer(ctx, recordingDialer(&listens, record), testCase.way, func(index int, url string, dialer bridge.Dialer) bridge.Dialer {
				return bridge.DialFunc(dialer.DialContext)
			})
			if err != nil {
				t.Fatal(err)
			}
			conn, err := dialer.DialContext(ctx, "udp", startUDPEcho(t).String())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if _, err := conn.Write([]byte("datagram")); err != nil {
				t.Fatal(err)
			}
			conn.SetReadDeadline(time.Now().Add(udpTestWait))
			buf := make([]byte, 64)
			n, err := conn.Read(buf)
			if err != nil || !strings.HasPrefix(string(buf[:n]), "datagram|") {
				t.Fatalf("read %q, %v; want the echoed datagram", buf[:n], err)
			}
			if call := receiveCall(t, record); listens.Load() != 1 || call.conn.LocalAddr().String() != conn.LocalAddr().String() {
				t.Fatalf("base listened %d times, first at %v, want only the relay socket at %v", listens.Load(), call.conn.LocalAddr(), conn.LocalAddr())
			}
		})
	}
}

// A way's hop is any permuteproxy URI, its scheme a proxy over layers joined with '+', such as socks5+snappy+tls.
func TestNewChainDialerStackedLayers(t *testing.T) {
	echo := startTCPEcho(t)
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
			uri := scheme + "://user:pass@" + testutil.ReservePort(t) + "?tls_self_signed=true&tls_skip_verify=true"
			if scheme == "ssh+zstd" {
				uri = scheme + "://user:pass@" + testutil.ReservePort(t)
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

// closableHop is a hop whose conns are pipes, and which records that it was closed.
type closableHop struct {
	permuteproxy.NetworkFuncs
	closed chan struct{}
}

func (h *closableHop) Close() error {
	close(h.closed)
	return nil
}

func (h *closableHop) isClosed() bool {
	select {
	case <-h.closed:
		return true
	case <-time.After(50 * time.Millisecond):
		return false
	}
}

// TestExtendChainDialerReplacesItsHops builds the hop of a way again once the epoch changed or its context ended, and
// closes the one before as soon as what it carries is closed, not earlier.
func TestExtendChainDialerReplacesItsHops(t *testing.T) {
	var built []*closableHop
	useTestHop(t, func(permuteproxy.Network, string) (permuteproxy.Network, error) {
		hop := &closableHop{closed: make(chan struct{})}
		hop.DialContextFunc = func(context.Context, string, string) (net.Conn, error) {
			client, server := net.Pipe()
			t.Cleanup(func() { server.Close() })
			return client, nil
		}
		built = append(built, hop)
		return hop, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var epoch Epoch
	dialer, err := ExtendChainDialer(ctx, &net.Dialer{}, &net.Dialer{}, []config.Node{{LB: []string{"testhop://exit"}}}, &epoch, nil)
	if err != nil {
		t.Fatal(err)
	}
	dial := func(hops int) net.Conn {
		t.Helper()
		conn, err := dialer.DialContext(context.Background(), "tcp", "target.example:443")
		if err != nil {
			t.Fatal(err)
		}
		if len(built) != hops {
			t.Fatalf("%d hops built, want %d", len(built), hops)
		}
		return conn
	}

	first, second := dial(1), dial(1)
	epoch.Next()
	third := dial(2)
	first.Close()
	first.Close()
	if built[0].isClosed() {
		t.Fatal("the replaced hop closed under a conn it still carries")
	}
	second.Close()
	if !built[0].isClosed() {
		t.Fatal("the replaced hop stayed open with nothing to carry")
	}

	cancel()
	if built[1].isClosed() {
		t.Fatal("the hop closed under a conn when the context ended")
	}
	third.Close()
	if !built[1].isClosed() {
		t.Fatal("the hop stayed open after the context ended")
	}
	// A client that stayed connected still gets through.
	dial(3).Close()
	if !built[2].isClosed() {
		t.Fatal("the hop built after the context ended stayed open")
	}
}

// stuckHops has the first hop of testhop keep its dials waiting whatever their ctx says, as one does whose shared
// connection never comes up, and those after it dial pipes. The hops built are sent to the channel it returns.
func stuckHops(t *testing.T) <-chan struct{} {
	built := make(chan struct{}, 10)
	stuck := make(chan struct{})
	t.Cleanup(func() { close(stuck) })
	first := true
	useTestHop(t, func(permuteproxy.Network, string) (permuteproxy.Network, error) {
		waits := first
		first = false
		built <- struct{}{}
		return permuteproxy.NetworkFuncs{DialContextFunc: func(context.Context, string, string) (net.Conn, error) {
			if waits {
				<-stuck
				return nil, errors.New("stuck")
			}
			client, server := net.Pipe()
			t.Cleanup(func() { server.Close() })
			return client, nil
		}}, nil
	})
	return built
}

// TestExtendChainDialerLeavesAStaleHop has a dial that waits for a hop go on through a new one as the epoch ends, and
// one whose ctx ends return, whatever the hop does.
func TestExtendChainDialerLeavesAStaleHop(t *testing.T) {
	built := stuckHops(t)
	var epoch Epoch
	dialer, err := ExtendChainDialer(t.Context(), &net.Dialer{}, &net.Dialer{}, []config.Node{{LB: []string{"testhop://exit"}}}, &epoch, nil)
	if err != nil {
		t.Fatal(err)
	}
	dialed := make(chan error, 1)
	go func() {
		conn, err := dialer.DialContext(t.Context(), "tcp", "target.example:443")
		if err == nil {
			conn.Close()
		}
		dialed <- err
	}()
	<-built
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := dialer.DialContext(ctx, "tcp", "target.example:443"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the dial through the stuck hop = %v, want the end of its ctx", err)
	}
	epoch.Next()
	select {
	case err := <-dialed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the dial still waits for the stale hop")
	}
}

// TestBalancerReplacesAStalledHop has a new hop take the place of one that completes no dial.
func TestBalancerReplacesAStalledHop(t *testing.T) {
	built := stuckHops(t)
	dialer, err := ExtendChainDialer(t.Context(), &net.Dialer{}, &net.Dialer{}, []config.Node{{LB: []string{"testhop://exit"}}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dialer.(*balancer).stall = 20 * time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go dialer.DialContext(ctx, "tcp", "target.example:443")
	<-built
	deadline := time.Now().Add(5 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Millisecond)
		conn, err := dialer.DialContext(ctx, "tcp", "target.example:443")
		cancel()
		if err == nil {
			conn.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the stalled hop still takes the dials: %v", err)
		}
	}
}

// TestExtendChainDialerLeavesAStuckSSHConnection has the dials that wait for the one connection of an ssh hop go on
// through a new one as the epoch ends. A capture that comes up as the connection is made may take it, and send it
// through that very hop: it then never hears from the server, and every dial through the hop waits for it.
func TestExtendChainDialerLeavesAStuckSSHConnection(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	server, err := sshproxy.NewSimpleServer("ssh://u:p@" + listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	go server.Server.Serve(listener)
	target, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { target.Close() })

	taken := make(chan struct{})
	var once sync.Once
	base := bridge.DialFunc(func(ctx context.Context, network, address string) (net.Conn, error) {
		var conn net.Conn
		once.Do(func() {
			var silent net.Conn
			conn, silent = net.Pipe()
			t.Cleanup(func() { silent.Close() })
			go io.Copy(io.Discard, silent)
			close(taken)
		})
		if conn != nil {
			return conn, nil
		}
		return (&net.Dialer{}).DialContext(ctx, network, address)
	})
	var epoch Epoch
	dialer, err := ExtendChainDialer(t.Context(), base, base, []config.Node{{LB: []string{"ssh://u:p@" + listener.Addr().String()}}}, &epoch, nil)
	if err != nil {
		t.Fatal(err)
	}
	const dials = 5
	results := make(chan error, dials)
	for range dials {
		go func() {
			conn, err := dialer.DialContext(t.Context(), "tcp", target.Addr().String())
			if err == nil {
				conn.Close()
			}
			results <- err
		}()
	}
	<-taken
	epoch.Next()
	timeout := time.After(5 * time.Second)
	for range dials {
		select {
		case err := <-results:
			if err != nil {
				t.Fatal(err)
			}
		case <-timeout:
			t.Fatal("the dials still wait for the connection that was taken")
		}
	}
}
