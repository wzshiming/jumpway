package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/shadowsocks"
	"github.com/wzshiming/socks4"
	"github.com/wzshiming/socks5"
)

// clientAddrString is the client address in ctx as a string, empty without one.
func clientAddrString(ctx context.Context) string {
	if addr := ClientAddr(ctx); addr != nil {
		return addr.String()
	}
	return ""
}

var testShadowsocksUser = url.UserPassword("aes-256-gcm", "s3cr3t")

// legacySchemes is the pre-protocols listener: the four defaults with user's credentials plus Shadowsocks.
func legacySchemes(user *url.Userinfo) []Scheme {
	return []Scheme{{Type: "http", User: user}, {Type: "socks5", User: user}, {Type: "socks4", User: user}, {Type: "ssh", User: user}, {Type: "ss", User: testShadowsocksUser}}
}

// startTCPServer serves every connection to a loopback TCP listener with serve until the test ends, then closes them,
// and returns the listener's address.
func startTCPServer(t *testing.T, serve func(net.Conn)) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		var connections sync.WaitGroup
		defer connections.Wait()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			go func() {
				defer connections.Done()
				defer conn.Close()
				stop := context.AfterFunc(ctx, func() { conn.Close() })
				defer stop()
				serve(conn)
			}()
		}
	}()
	t.Cleanup(func() {
		cancel()
		listener.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("target server did not stop")
		}
	})
	return listener.Addr().String()
}

// startTCPEcho serves a TCP echo on IPv4 loopback until the test ends and returns its address.
func startTCPEcho(t *testing.T) string {
	t.Helper()
	return startTCPServer(t, func(conn net.Conn) { io.Copy(conn, conn) })
}

// reservePort returns a loopback address whose port was free over TCP and UDP a moment ago.
func reservePort(t *testing.T) string {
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

const udpTestWait = 5 * time.Second

// startUDPEcho answers every datagram with "<payload>|<sender port>".
func startUDPEcho(test *testing.T) net.Addr {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			reply := fmt.Sprintf("%s|%d", buf[:n], from.(*net.UDPAddr).Port)
			conn.WriteTo([]byte(reply), from)
		}
	}()
	return conn.LocalAddr()
}

// recordingPacketConn records the destinations written to and signals its first Close.
type recordingPacketConn struct {
	net.PacketConn
	mu           sync.Mutex
	destinations []net.Addr
	closeOnce    sync.Once
	closed       chan struct{}
}

func newRecordingPacketConn(conn net.PacketConn) *recordingPacketConn {
	return &recordingPacketConn{PacketConn: conn, closed: make(chan struct{})}
}

func (c *recordingPacketConn) WriteTo(payload []byte, addr net.Addr) (int, error) {
	c.mu.Lock()
	c.destinations = append(c.destinations, addr)
	c.mu.Unlock()
	return c.PacketConn.WriteTo(payload, addr)
}

func (c *recordingPacketConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return c.PacketConn.Close()
}

func (c *recordingPacketConn) Destinations() []net.Addr {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]net.Addr(nil), c.destinations...)
}

type listenPacketCall struct {
	network, address, clientAddr string
	conn                         *recordingPacketConn
}

// recordingDialer opens real target sockets and reports every ListenPacket call.
func recordingDialer(calls *atomic.Int32, record chan<- listenPacketCall) PacketDialer {
	return PacketDialer{
		Dialer: chain.Local,
		ListenPacketConfig: bridge.ListenPacketConfigFunc(func(ctx context.Context, network, address string) (net.PacketConn, error) {
			calls.Add(1)
			conn, err := (&net.ListenConfig{}).ListenPacket(ctx, network, address)
			if err != nil {
				return nil, err
			}
			recorder := newRecordingPacketConn(conn)
			record <- listenPacketCall{network: network, address: address, clientAddr: clientAddrString(ctx), conn: recorder}
			return recorder, nil
		}),
	}
}

func receiveCall(test *testing.T, record <-chan listenPacketCall) listenPacketCall {
	test.Helper()
	select {
	case call := <-record:
		return call
	case <-time.After(udpTestWait):
		test.Fatal("the dialer's ListenPacket was not called")
		return listenPacketCall{}
	}
}

func startSOCKS5Proxy(test *testing.T, dialer bridge.Dialer) string {
	ctx, cancel := context.WithCancel(context.Background())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		cancel()
		test.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- RunProxy(ctx, listener, dialer, []Scheme{{Type: "socks5"}}) }()
	test.Cleanup(func() {
		cancel()
		listener.Close()
		select {
		case <-done:
		case <-time.After(udpTestWait):
			test.Error("RunProxy did not stop after closing its listener")
		}
	})
	return listener.Addr().String()
}

// startProxy serves schemes on a loopback listener and returns its address and a target answering "proxy-ok".
func startProxy(t *testing.T, schemes []Scheme) (address string, target *httptest.Server) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- RunProxy(ctx, listener, chain.Local, schemes) }()
	t.Cleanup(func() {
		cancel()
		listener.Close()
		select {
		case err := <-done:
			if err == nil || !IsClosedConnError(err) {
				t.Errorf("RunProxy() = %v, want closed connection error", err)
			}
		case <-time.After(time.Second):
			t.Error("RunProxy did not stop after closing its listener")
		}
	})
	target = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		io.WriteString(writer, "proxy-ok")
	}))
	t.Cleanup(target.Close)
	return listener.Addr().String(), target
}

// requestVia fetches target through the proxy URL; ok reports a 200 proxy-ok body, rejected a non-timeout failure.
func requestVia(t *testing.T, proxyURL *url.URL, target string) (ok, rejected bool) {
	t.Helper()
	transport := &http.Transport{Proxy: http.ProxyURL(proxyURL), DisableKeepAlives: true}
	dialClient := func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		t.Cleanup(func() { conn.Close() })
		return conn, conn.SetDeadline(time.Now().Add(2 * time.Second))
	}
	transport.DialContext = dialClient
	switch proxyURL.Scheme {
	case "socks5":
		proxy, err := socks5.NewDialer(proxyURL.String())
		if err != nil {
			t.Fatal(err)
		}
		proxy.ProxyDial = dialClient
		transport.Proxy, transport.DialContext = nil, proxy.DialContext
	case "socks4":
		proxy, err := socks4.NewDialer(proxyURL.String())
		if err != nil {
			t.Fatal(err)
		}
		proxy.ProxyDial = dialClient
		transport.Proxy, transport.DialContext = nil, proxy.DialContext
	case "ss":
		proxy, err := shadowsocks.NewDialer(proxyURL.String())
		if err != nil {
			t.Fatal(err)
		}
		proxy.ProxyDial = dialClient
		transport.Proxy, transport.DialContext = nil, proxy.DialContext
	}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	response, err := client.Get(target)
	if err != nil {
		var networkError net.Error
		if errors.As(err, &networkError) && networkError.Timeout() {
			t.Fatalf("request through %s timed out instead of being rejected: %v", proxyURL.Redacted(), err)
		}
		return false, true
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode == http.StatusOK && string(body) == "proxy-ok" {
		return true, false
	}
	return false, response.StatusCode == http.StatusProxyAuthRequired
}
