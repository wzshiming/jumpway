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
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tproxy/elevated"
)

// ttCapture stands in for the packet filter on the capture side: it records what it opens and hands the handler to the test.
type ttCapture struct {
	mu       sync.Mutex
	err      func(tproxy.Config) error
	requests []tproxy.Config
	handler  chan netflow.Handler
}

func ttNewCapture() *ttCapture {
	return &ttCapture{handler: make(chan netflow.Handler, 1)}
}

func (c *ttCapture) relayer() elevated.Relayer {
	return elevated.Relayer{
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
		Serve: func(ctx context.Context, _ *tproxy.Capture, handler netflow.Handler, _ tproxy.Options) error {
			c.handler <- handler
			<-ctx.Done()
			return ctx.Err()
		},
	}
}

// run runs the capture side in this process, as elevated.Run does with administrator privileges.
func (c *ttCapture) run(ctx context.Context, args []string, out io.Writer, _ elevated.RunFunc) error {
	return c.relayer().Run(ctx, args, out)
}

func (c *ttCapture) recorded() []tproxy.Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]tproxy.Config(nil), c.requests...)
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

// ttServeTProxy runs ServeTProxy with capture in this process until the test ends, and returns once the capture is up.
func ttServeTProxy(test *testing.T, capture *ttCapture, cfg tproxy.Config) (netflow.Handler, *[]string) {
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
		ttWithin(test, done, "the return of ServeTProxy")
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
	return <-capture.handler, logged
}

func TestServeTProxyServesFlowsThroughTheHandler(test *testing.T) {
	handler, _ := ttServeTProxy(test, ttNewCapture(), tproxy.DefaultConfig())
	client := netip.MustParseAddrPort("192.0.2.1:40000")
	test.Run("tcp relayed", func(test *testing.T) {
		local, far := net.Pipe()
		defer far.Close()
		flow := flowtest.NewFlow("tcp", ttTCPEcho(test), client, local)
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
		if _, err := io.ReadFull(far, got); err != nil || string(got) != "ping" || !flow.Accepted() {
			test.Fatalf("echo through the relayed flow = %q, %v, accepted %v; want ping accepted", got, err, flow.Accepted())
		}
		far.Close()
		ttWithin(test, served, "the end of the relayed flow after its client closed")
	})
	test.Run("tcp rejected", func(test *testing.T) {
		// Nothing listens there, so the dial of the TCP handler fails and it rejects the flow.
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			test.Fatal(err)
		}
		ln.Close()
		local, far := net.Pipe()
		defer far.Close()
		flow := flowtest.NewFlow("tcp", ln.Addr().(*net.TCPAddr).AddrPort(), client, local)
		handler.ServeFlow(context.Background(), flow)
		if !flow.Rejected() || flow.Accepted() {
			test.Fatalf("flow to a closed port accepted %v, rejected %v; want rejected", flow.Accepted(), flow.Rejected())
		}
	})
	test.Run("udp relayed", func(test *testing.T) {
		target := ttUDPEcho(test).AddrPort()
		session := flowtest.NewSession(client, target)
		defer session.Close()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go handler.ServeFlow(ctx, flowtest.NewFlow("udp", target, client, session))
		for _, payload := range []string{"first", "second"} {
			session.Send([]byte(payload), target)
			got, from, ok := session.NextReply(10 * time.Second)
			if !ok || string(got) != payload || from != target {
				test.Fatalf("reply = %q from %s (%v), want %q from %s", got, from, ok, payload, target)
			}
		}
	})
}

func TestServeTProxyFallsBackToTCPAndSinglePortUDPWithoutUDPRelay(test *testing.T) {
	capture := ttNewCapture()
	capture.err = func(cfg tproxy.Config) error {
		for _, r := range cfg.Rules {
			if r.Action == rule.Capture && r.Network != rule.TCP && !(len(r.Ports) == 1 && r.Ports[0].First == r.Ports[0].Last) {
				return fmt.Errorf("tt: no conntrack: %w", errors.ErrUnsupported)
			}
		}
		return nil
	}
	cfg := tproxy.Config{Rules: ttRules(test, "udp->53", "pass->@reserved", "capture:udp->3478,3479", "tcp->192.0.2.0/24:443", "capture->198.51.100.0/24", "udp")}
	_, logged := ttServeTProxy(test, capture, cfg)
	requests := capture.recorded()
	want := ttRules(test, "udp->53", "pass->@reserved", "tcp->192.0.2.0/24:443", "tcp->198.51.100.0/24")
	if len(requests) != 2 || !reflect.DeepEqual(requests[0], cfg) || !reflect.DeepEqual(requests[1].Rules, want) {
		test.Fatalf("opened %+v, want with every rule, then with %v", requests, want)
	}
	if len(*logged) != 1 || !strings.Contains((*logged)[0], "TCP and the UDP of single ports only") {
		test.Fatalf("logged %q, want the fallback", *logged)
	}
}

func ttRules(test *testing.T, texts ...string) []rule.Rule {
	test.Helper()
	rules := make([]rule.Rule, len(texts))
	for i, text := range texts {
		r, err := rule.Parse(text)
		if err != nil {
			test.Fatal(err)
		}
		rules[i] = r
	}
	return rules
}

// ttUDPEcho serves a UDP echo on IPv4 loopback until the test ends and returns its address.
func ttUDPEcho(test *testing.T) *net.UDPAddr {
	test.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 2048)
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
