package tunproxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/flowtest"
	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tproxy/elevated"
)

// ttCapture stands in for the packet filter on the capture side: it records what it opens and the sockets it opens out of the capture, and hands the handler to the test.
type ttCapture struct {
	mu       sync.Mutex
	err      func(tproxy.Config) error
	requests []tproxy.Config
	dialed   []string
	listened []string
	handler  chan netflow.Handler
}

func ttNewCapture() *ttCapture {
	return &ttCapture{handler: make(chan netflow.Handler, 1)}
}

func (c *ttCapture) capturer() TProxyCapturer {
	return TProxyCapturer{
		Open: func(ctx context.Context, cfg tproxy.Config) (*tproxy.Capture, error) {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.requests = append(c.requests, cfg)
			if c.err != nil {
				if err := c.err(cfg); err != nil {
					return nil, err
				}
			}
			return &tproxy.Capture{Backend: "tt-pf"}, nil
		},
		Serve: func(ctx context.Context, _ *tproxy.Capture, handler netflow.Handler) error {
			c.handler <- handler
			<-ctx.Done()
			return ctx.Err()
		},
		Dialer: netflow.DialFunc(func(ctx context.Context, network, address string) (net.Conn, error) {
			c.mu.Lock()
			c.dialed = append(c.dialed, network+" "+address)
			c.mu.Unlock()
			var d net.Dialer
			return d.DialContext(ctx, network, address)
		}),
		PacketListener: netflow.ListenPacketFunc(func(ctx context.Context, network, address string) (net.PacketConn, error) {
			c.mu.Lock()
			c.listened = append(c.listened, network+" "+address)
			c.mu.Unlock()
			var lc net.ListenConfig
			return lc.ListenPacket(ctx, network, address)
		}),
	}
}

// run runs the capture side in this process, as elevated.Run does with administrator privileges.
func (c *ttCapture) run(ctx context.Context, args []string, out io.Writer, _ elevated.RunFunc) error {
	return c.capturer().Run(ctx, args, out)
}

func (c *ttCapture) recorded() (requests []tproxy.Config, dialed, listened []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]tproxy.Config(nil), c.requests...), append([]string(nil), c.dialed...), append([]string(nil), c.listened...)
}

// ttTCPEcho is a loopback TCP echo server.
func ttTCPEcho(test *testing.T) netip.AddrPort {
	test.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				io.Copy(conn, conn)
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).AddrPort()
}

// ttLoopbackUDPEcho is a loopback UDP echo server.
func ttLoopbackUDPEcho(test *testing.T) netip.AddrPort {
	test.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 1500)
		for {
			n, addr, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			conn.WriteTo(buf[:n], addr)
		}
	}()
	return conn.LocalAddr().(*net.UDPAddr).AddrPort()
}

// ttServeTProxy runs ServeTProxy with capture in this process until the test ends, and returns once the capture is up.
func ttServeTProxy(test *testing.T, capture *ttCapture, escape *Escape, cfg tproxy.Config) (netflow.Handler, <-chan error, *[]string) {
	test.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	up := make(chan string, 1)
	done := make(chan error, 1)
	logged := &[]string{}
	var logMu sync.Mutex
	go func() {
		done <- ServeTProxy(ctx, TProxyOptions{
			Config: cfg,
			Run:    capture.run,
			Escape: escape,
			Up:     func(backend string) { up <- backend },
			Log: func(line string) {
				logMu.Lock()
				*logged = append(*logged, line)
				logMu.Unlock()
			},
			Flows: Options{Dialer: &net.Dialer{}, ListenConfig: &net.ListenConfig{}},
		})
	}()
	test.Cleanup(func() {
		cancel()
		ttServed(test, done)
	})
	select {
	case backend := <-up:
		if backend != "tt-pf" {
			test.Fatalf("Up(%q), want tt-pf", backend)
		}
	case err := <-done:
		test.Fatalf("ServeTProxy = %v before the capture was up", err)
	case <-time.After(10 * time.Second):
		test.Fatal("the capture was not up within 10s")
	}
	return <-capture.handler, done, logged
}

func TestTProxyArgsRoundTrip(test *testing.T) {
	for _, cfg := range []tproxy.Config{
		{},
		tproxy.DefaultConfig(),
		{
			Backend: "nftables", Listen: "127.0.0.1:7000",
			Rules: ttRules(test, "udp->53", "pass->@reserved,@local,@no_proxy", "pass:udp->67..68,137..138,1900,5353", "web=tcp->192.0.2.0/24:443,192.0.2.0/24:8000..8999,[2001:db8::1]:443,[2001:db8::1]:8000..8999", "reject:quic", "pass:tls->example.com,*.example.com<-@lan", "tcp", "udp"),
			Sets:  tproxy.Sets{"no_proxy": {netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("2001:db8::/32")}, "lan": {netip.MustParsePrefix("192.168.0.0/16")}},
		},
	} {
		args := tproxyArgs("127.0.0.1:9", cfg)
		for _, arg := range args {
			if strings.ContainsFunc(arg, func(r rune) bool { return r < ' ' }) {
				test.Fatalf("argument %q holds a control character", arg)
			}
		}
		flows, got, err := parseTProxyArgs(args)
		if err != nil || flows != "127.0.0.1:9" || !reflect.DeepEqual(got, cfg) {
			test.Fatalf("parseTProxyArgs(%q) = %q, %+v, %v; want %+v", args, flows, got, err, cfg)
		}
	}
}

func TestServeTProxyRelaysTCPFlows(test *testing.T) {
	capture := ttNewCapture()
	handler, _, _ := ttServeTProxy(test, capture, nil, tproxy.DefaultConfig())
	target := ttTCPEcho(test)
	client := netip.MustParseAddrPort("192.0.2.1:40000")

	local, far := net.Pipe()
	defer far.Close()
	flow := flowtest.NewFlow("tcp", target, client, local)
	served := make(chan struct{})
	go func() {
		defer close(served)
		handler.ServeFlow(context.Background(), flow)
	}()
	far.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(far, "ping"); err != nil {
		test.Fatal(err)
	}
	got := make([]byte, 4)
	if _, err := io.ReadFull(far, got); err != nil || string(got) != "ping" {
		test.Fatalf("echo through the relayed flow = %q, %v; want ping", got, err)
	}
	if !flow.Accepted() {
		test.Fatal("the relayed flow was not accepted")
	}
	far.Close()
	select {
	case <-served:
	case <-time.After(10 * time.Second):
		test.Fatal("the relayed flow was still served 10s after its client closed")
	}
}

func TestServeTProxyRejectsFlowsJumpWayRejects(test *testing.T) {
	capture := ttNewCapture()
	handler, _, _ := ttServeTProxy(test, capture, nil, tproxy.DefaultConfig())
	// Nothing listens there, so the dial of the TCP handler fails and it rejects the flow.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	target := ln.Addr().(*net.TCPAddr).AddrPort()
	ln.Close()
	local, far := net.Pipe()
	defer far.Close()
	flow := flowtest.NewFlow("tcp", target, netip.MustParseAddrPort("192.0.2.1:40000"), local)
	handler.ServeFlow(context.Background(), flow)
	if !flow.Rejected() || flow.Accepted() {
		test.Fatalf("flow to a closed port accepted %v, rejected %v; want rejected", flow.Accepted(), flow.Rejected())
	}
}

func TestServeTProxyRelaysUDPSessions(test *testing.T) {
	capture := ttNewCapture()
	handler, _, _ := ttServeTProxy(test, capture, nil, tproxy.DefaultConfig())
	target := ttLoopbackUDPEcho(test)
	client := netip.MustParseAddrPort("192.0.2.1:40000")
	session := flowtest.NewSession(client, target)
	defer session.Close()
	session.Send([]byte("first"), target)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go handler.ServeFlow(ctx, flowtest.NewFlow("udp", target, client, session))
	for _, payload := range []string{"first", "second"} {
		if payload != "first" {
			session.Send([]byte(payload), target)
		}
		got, from, ok := session.NextReply(10 * time.Second)
		if !ok || string(got) != payload || from != target {
			test.Fatalf("reply = %q from %s (%v), want %q from %s", got, from, ok, payload, target)
		}
	}
}

func TestEscapeOpensSocketsThroughTheCaptureSideWhileItIsUp(test *testing.T) {
	escape := &Escape{}
	tcpEcho, udpEcho := ttTCPEcho(test), ttLoopbackUDPEcho(test)
	if escape.Relayed() {
		test.Fatal("a fresh Escape relays, want direct")
	}
	capture := ttNewCapture()
	ctx, cancel := context.WithCancel(context.Background())
	up := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- ServeTProxy(ctx, TProxyOptions{Config: tproxy.DefaultConfig(), Run: capture.run, Escape: escape, Up: func(string) { close(up) }})
	}()
	stopped := false
	defer func() {
		if !stopped {
			cancel()
			ttServed(test, done)
		}
	}()
	<-up
	if !escape.Relayed() {
		test.Fatal("Escape does not relay while the capture is up")
	}

	conn, err := escape.DialContext(context.Background(), "tcp", tcpEcho.String())
	if err != nil {
		test.Fatal(err)
	}
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	io.WriteString(conn, "tcp")
	got := make([]byte, 3)
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != "tcp" {
		test.Fatalf("echo over the escaped TCP = %q, %v", got, err)
	}
	if remote := conn.RemoteAddr().String(); remote != tcpEcho.String() {
		test.Fatalf("escaped TCP RemoteAddr = %s, want %s", remote, tcpEcho)
	}
	conn.Close()

	packet, err := escape.ListenPacket(context.Background(), "udp4", ":0")
	if err != nil {
		test.Fatal(err)
	}
	defer packet.Close()
	packet.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := packet.WriteTo([]byte("udp"), net.UDPAddrFromAddrPort(udpEcho)); err != nil {
		test.Fatal(err)
	}
	buf := make([]byte, 16)
	n, from, err := packet.ReadFrom(buf)
	if err != nil || string(buf[:n]) != "udp" || from.String() != udpEcho.String() {
		test.Fatalf("echo over the escaped UDP = %q from %v, %v; want udp from %s", buf[:n], from, err, udpEcho)
	}

	connected, err := escape.DialContext(context.Background(), "udp4", udpEcho.String())
	if err != nil {
		test.Fatal(err)
	}
	defer connected.Close()
	connected.SetDeadline(time.Now().Add(10 * time.Second))
	connected.Write([]byte("dialed"))
	n, err = connected.Read(buf)
	if err != nil || string(buf[:n]) != "dialed" {
		test.Fatalf("echo over the escaped connected UDP = %q, %v", buf[:n], err)
	}

	if _, err := escape.DialContext(context.Background(), "tcp", "127.0.0.1:1"); err == nil {
		test.Fatal("escaped dial to a closed port succeeded")
	}

	_, dialed, listened := capture.recorded()
	want := []string{"tcp " + tcpEcho.String(), "udp4 " + udpEcho.String(), "tcp 127.0.0.1:1"}
	if !reflect.DeepEqual(dialed, want) || !reflect.DeepEqual(listened, []string{"udp4 :0"}) {
		test.Fatalf("capture side dialed %q and listened %q, want %q and [udp4 :0]", dialed, listened, want)
	}

	stopped = true
	cancel()
	ttServed(test, done)
	if escape.Relayed() {
		test.Fatal("Escape still relays after the capture stopped, want direct")
	}
}

func TestEscapeRefusesAWrongSecret(test *testing.T) {
	escape := &Escape{}
	capture := ttNewCapture()
	ttServeTProxy(test, capture, escape, tproxy.DefaultConfig())
	addr, _ := escape.current()
	forged := &Escape{}
	forged.set(addr, newSecret())
	if conn, err := forged.DialContext(context.Background(), "tcp", ttTCPEcho(test).String()); err == nil {
		conn.Close()
		test.Fatal("the capture side opened a socket for a wrong secret")
	}
	if _, dialed, _ := capture.recorded(); len(dialed) != 0 {
		test.Fatalf("the capture side dialed %q for a wrong secret", dialed)
	}
}

func TestServeTProxyReturnsOpenError(test *testing.T) {
	openErr := errors.New("tt: needs root")
	capture := ttNewCapture()
	capture.err = func(tproxy.Config) error { return openErr }
	ups := 0
	cfg := tproxy.Config{Rules: ttRules(test, "udp->53", "tcp", "udp")}
	escape := &Escape{}
	err := ServeTProxy(context.Background(), TProxyOptions{Config: cfg, Run: capture.run, Escape: escape, Up: func(string) { ups++ }})
	if !errors.Is(err, openErr) {
		test.Fatalf("ServeTProxy = %v, want the open error %v", err, openErr)
	}
	requests, _, _ := capture.recorded()
	if len(requests) != 1 || !reflect.DeepEqual(requests[0], cfg) {
		test.Fatalf("opened with %+v, want once with %+v", requests, cfg)
	}
	if ups != 0 || escape.Relayed() {
		test.Fatalf("Up called %d times and Escape relays %v after a failed open, want neither", ups, escape.Relayed())
	}
}

func TestServeTProxyFallsBackToTCPAndSinglePortUDPWithoutUDPRelay(test *testing.T) {
	capture := ttNewCapture()
	capture.err = func(cfg tproxy.Config) error {
		for _, rule := range cfg.Rules {
			if rule.Action == tproxy.ActionCapture && rule.Network != tproxy.TCP && rule.Single() == 0 {
				return fmt.Errorf("tt: no conntrack: %w", errors.ErrUnsupported)
			}
		}
		return nil
	}
	cfg := tproxy.Config{Rules: ttRules(test, "udp->53", "pass->@reserved", "capture:udp->3478,3479", "tcp->192.0.2.0/24:443", "capture->198.51.100.0/24", "udp")}
	_, _, logged := ttServeTProxy(test, capture, nil, cfg)
	requests, _, _ := capture.recorded()
	want := ttRules(test, "udp->53", "pass->@reserved", "tcp->192.0.2.0/24:443", "tcp->198.51.100.0/24")
	if len(requests) != 2 || !reflect.DeepEqual(requests[0], cfg) || !reflect.DeepEqual(requests[1].Rules, want) {
		test.Fatalf("opened %+v, want with every rule, then with %v", requests, want)
	}
	if len(*logged) != 1 || !strings.Contains((*logged)[0], "TCP and the UDP of single ports only") {
		test.Fatalf("logged %q, want the fallback", *logged)
	}
}

func TestServeTProxyDoesNotRetryWhatNeedsNoUDPRelay(test *testing.T) {
	capture := ttNewCapture()
	unsupported := fmt.Errorf("tt: no nft: %w", errors.ErrUnsupported)
	capture.err = func(tproxy.Config) error { return unsupported }
	cfg := tproxy.Config{Rules: ttRules(test, "udp->53", "tcp")}
	err := ServeTProxy(context.Background(), TProxyOptions{Config: cfg, Run: capture.run, Escape: &Escape{}})
	requests, _, _ := capture.recorded()
	if !errors.Is(err, errors.ErrUnsupported) || len(requests) != 1 {
		test.Fatalf("ServeTProxy = %v after %d opens, want the error after one", err, len(requests))
	}
}

func ttRules(test *testing.T, texts ...string) []tproxy.Rule {
	test.Helper()
	rules := make([]tproxy.Rule, len(texts))
	for i, text := range texts {
		rule, err := tproxy.ParseRule(text)
		if err != nil {
			test.Fatal(err)
		}
		rules[i] = rule
	}
	return rules
}

func TestServeTProxyPassesTheDeniedPromptOn(test *testing.T) {
	err := ServeTProxy(context.Background(), TProxyOptions{
		Run: func(context.Context, []string, io.Writer, elevated.RunFunc) error { return elevated.ErrDenied },
	})
	if !errors.Is(err, elevated.ErrDenied) {
		test.Fatalf("ServeTProxy = %v, want elevated.ErrDenied", err)
	}
}

func TestServeTProxyExplainsAChildFailureWithWhatItSaid(test *testing.T) {
	err := ServeTProxy(context.Background(), TProxyOptions{
		Run: func(_ context.Context, _ []string, out io.Writer, _ elevated.RunFunc) error {
			io.WriteString(out, "tproxy: no packet filter\n")
			return &elevated.ExitError{Code: 1}
		},
	})
	if err == nil || !strings.HasPrefix(err.Error(), "tproxy: no packet filter") {
		test.Fatalf("ServeTProxy = %v, want what the child said", err)
	}
}

func TestLineWriterSplitsLines(test *testing.T) {
	var lines []string
	w := &lineWriter{line: func(line string) { lines = append(lines, line) }}
	io.WriteString(w, "one\r\ntw")
	io.WriteString(w, "o\n\nthree")
	w.Flush()
	if want := []string{"one", "two", "three"}; !reflect.DeepEqual(lines, want) {
		test.Fatalf("lines = %q, want %q", lines, want)
	}
}
