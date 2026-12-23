package engine

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"testing"
	"time"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/permuteproxy"
	_ "github.com/wzshiming/permuteproxy/protocols/quic"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/internal/testutil"
)

// ttUDPPath is the path of the datagrams of JumpWay to a server: cut loses those of the sockets seen so far, as a
// capture that comes up takes the sockets that were open before it.
type ttUDPPath struct {
	front *net.UDPConn
	to    netip.AddrPort
	mu    sync.Mutex
	backs map[netip.AddrPort]*net.UDPConn
	lost  map[netip.AddrPort]bool
}

func ttNewUDPPath(test *testing.T, to netip.AddrPort) *ttUDPPath {
	test.Helper()
	front, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		test.Fatal(err)
	}
	path := &ttUDPPath{front: front, to: to, backs: map[netip.AddrPort]*net.UDPConn{}, lost: map[netip.AddrPort]bool{}}
	test.Cleanup(func() {
		front.Close()
		path.mu.Lock()
		defer path.mu.Unlock()
		for _, back := range path.backs {
			back.Close()
		}
	})
	go func() {
		buf := make([]byte, 65535)
		for {
			n, source, err := front.ReadFromUDPAddrPort(buf)
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				// Windows reports the ICMP error of a datagram sent to a socket since closed.
				continue
			}
			if back := path.back(source); back != nil {
				back.Write(buf[:n])
			}
		}
	}()
	return path
}

// back is the socket that carries the datagrams of source to the server, nil once they are lost.
func (path *ttUDPPath) back(source netip.AddrPort) *net.UDPConn {
	path.mu.Lock()
	defer path.mu.Unlock()
	if path.lost[source] {
		return nil
	}
	if back := path.backs[source]; back != nil {
		return back
	}
	back, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(path.to))
	if err != nil {
		return nil
	}
	path.backs[source] = back
	go func() {
		buf := make([]byte, 65535)
		for {
			n, err := back.Read(buf)
			if err != nil {
				return
			}
			path.mu.Lock()
			lost := path.lost[source]
			path.mu.Unlock()
			if !lost {
				path.front.WriteToUDPAddrPort(buf[:n], source)
			}
		}
	}()
	return back
}

func (path *ttUDPPath) cut() {
	path.mu.Lock()
	defer path.mu.Unlock()
	for source := range path.backs {
		path.lost[source] = true
	}
}

// ttEchoThrough has the HTTP listener at address tunnel to target, an echo, within a time that a dial which waits for
// a dead connection to time out exceeds.
func ttEchoThrough(test *testing.T, address, target string) {
	test.Helper()
	conn, err := net.Dial("tcp", address)
	if err != nil {
		test.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	io.WriteString(conn, "CONNECT "+target+" HTTP/1.1\r\nHost: "+target+"\r\n\r\n")
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, nil)
	if err != nil {
		test.Fatalf("CONNECT %s: %v", target, err)
	}
	if response.StatusCode != http.StatusOK {
		test.Fatalf("CONNECT %s: %s", target, response.Status)
	}
	io.WriteString(conn, "ping")
	got := make([]byte, 4)
	if _, err := io.ReadFull(reader, got); err != nil || string(got) != "ping" {
		test.Fatalf("echo of %s = %q, %v", target, got, err)
	}
}

// TestTransparentProxySwitchKeepsEveryExit switches the transparent proxy between its presets while a rule with several
// exits serves, and dials through each before the capture is up, as clients of its listener do, and after it: an exit
// that keeps one connection for all, over QUIC here, must not go on with the one the capture took.
func TestTransparentProxySwitchKeepsEveryExit(test *testing.T) {
	echo := testutil.TCPEcho(test)
	upstream := permuteproxy.NetworkFuncs{DialContextFunc: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, echo.String())
	}}
	serve := func(uri string) {
		parsed, err := permuteproxy.ParseURI(uri)
		if err != nil {
			test.Fatal(err)
		}
		server, err := permuteproxy.ServerEngine{Upstream: upstream}.Server(parsed)
		if err != nil {
			test.Fatal(err)
		}
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			server.Run(ctx)
		}()
		test.Cleanup(func() {
			stop()
			server.Close()
			<-done
		})
	}
	quicAddress, socksAddress := testutil.ReservePort(test), testutil.ReservePort(test)
	serve("socks5+quic://" + quicAddress + "?tls_self_signed=1")
	serve("socks5://" + socksAddress)
	path := ttNewUDPPath(test, netip.MustParseAddrPort(quicAddress))

	_, address := ttFreePort(test)
	rule := ttTUNRule("alpha", uint32(netip.MustParseAddrPort(address).Port()))
	exits := map[string]string{
		"192.0.2.1": "socks5+quic://" + path.front.LocalAddr().String() + "?tls_skip_verify=1",
		"192.0.2.2": "socks5://" + socksAddress,
	}
	for host, uri := range exits {
		rule.Forward.Routes = append(rule.Forward.Routes, config.Route{
			Match: config.Match{Kinds: map[string]config.Values{"ip": {host}}},
			Way:   []bridgeconfig.Node{{LB: []string{uri}}},
		})
	}
	fake := &ttTPROXY{}
	app := ttNewTransparentApp(test, &config.Config{Rules: []config.Rule{rule}}, &ttTUNOpener{}, fake)
	open := make(chan struct{})
	app.runTPROXY = func(ctx context.Context, args []string, out io.Writer, run tproxyelevated.RunFunc) error {
		select {
		case <-open:
		case <-ctx.Done():
			return ctx.Err()
		}
		return fake.run(ctx, args, out, run)
	}
	ttStart(test, app)
	for _, mode := range []string{config.CaptureTPROXY, config.CaptureAuto, config.CaptureTUN, config.CaptureTPROXY} {
		if err := app.selectCapture(mode, "alpha"); err != nil {
			test.Fatal(err)
		}
		if mode != config.CaptureTUN {
			for host := range exits {
				ttEchoThrough(test, address, host+":443")
			}
			path.cut()
			open <- struct{}{}
		}
		ttWaitStatus(test, app, func(status api.Status) bool {
			rule := status.Rules[0]
			return rule.Running && (rule.Tun != "") == (mode != config.CaptureTPROXY) && (rule.TProxy != "") == (mode != config.CaptureTUN)
		})
		for host := range exits {
			ttEchoThrough(test, address, host+":443")
		}
	}
}
