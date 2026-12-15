package jumpway

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/socks5"
)

const udpTestWait = 5 * time.Second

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

// associate opens a UDP association through the proxy and reports the control connection's local address.
func associate(test *testing.T, proxyAddress string, target net.Addr) (net.PacketConn, string, error) {
	client, err := socks5.NewDialer("socks5://" + proxyAddress)
	if err != nil {
		test.Fatal(err)
	}
	var controlAddr string
	client.ProxyDial = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		controlAddr = conn.LocalAddr().String()
		return conn, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), udpTestWait)
	defer cancel()
	conn, err := client.DialContext(ctx, "udp", target.String())
	if err != nil {
		return nil, controlAddr, err
	}
	test.Cleanup(func() { conn.Close() })
	packetConn, ok := conn.(net.PacketConn)
	if !ok {
		test.Fatalf("socks5 UDP conn %T is not a net.PacketConn", conn)
	}
	return packetConn, controlAddr, nil
}

// exchange sends payload to target through the association and returns the reply and its source.
func exchange(test *testing.T, conn net.PacketConn, target net.Addr, payload string) (string, net.Addr) {
	test.Helper()
	if err := conn.SetDeadline(time.Now().Add(udpTestWait)); err != nil {
		test.Fatal(err)
	}
	if _, err := conn.WriteTo([]byte(payload), target); err != nil {
		test.Fatal(err)
	}
	buf := make([]byte, 2048)
	n, from, err := conn.ReadFrom(buf)
	if err != nil {
		test.Fatalf("reading reply to %q: %v", payload, err)
	}
	return string(buf[:n]), from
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

func replyPort(test *testing.T, reply string) int {
	test.Helper()
	_, port, ok := strings.Cut(reply, "|")
	if !ok {
		test.Fatalf("echo reply %q has no sender port", reply)
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		test.Fatal(err)
	}
	return n
}

func TestRunProxySOCKS5AssociateRelaysThroughOneDialerSocket(test *testing.T) {
	var calls atomic.Int32
	record := make(chan listenPacketCall, 4)
	proxy := startSOCKS5Proxy(test, recordingDialer(&calls, record))
	echoes := []net.Addr{startUDPEcho(test), startUDPEcho(test)}

	conn, controlAddr, err := associate(test, proxy, echoes[0])
	if err != nil {
		test.Fatal(err)
	}
	if got := calls.Load(); got != 1 {
		test.Fatalf("ListenPacket calls before the ASSOCIATE reply = %d, want 1", got)
	}
	call := receiveCall(test, record)
	if call.network != "udp" || call.address != ":0" {
		test.Errorf("ListenPacket(%q, %q), want (\"udp\", \":0\")", call.network, call.address)
	}
	if call.clientAddr != controlAddr {
		test.Errorf("ClientAddr(ctx) in ListenPacket = %q, want the control connection's %q", call.clientAddr, controlAddr)
	}
	socketPort := call.conn.LocalAddr().(*net.UDPAddr).Port
	for i, echo := range echoes {
		payload := fmt.Sprintf("datagram-%d", i)
		reply, from := exchange(test, conn, echo, payload)
		if from.String() != echo.String() || !strings.HasPrefix(reply, payload+"|") {
			test.Errorf("reply %q from %s, want echo of %q from %s", reply, from, payload, echo)
		}
		if port := replyPort(test, reply); port != socketPort {
			test.Errorf("echo %s saw sender port %d, want the dialer socket's %d", echo, port, socketPort)
		}
	}
	destinations := call.conn.Destinations()
	if len(destinations) != len(echoes) {
		test.Fatalf("dialer socket WriteTo destinations = %v, want %v", destinations, echoes)
	}
	for i, destination := range destinations {
		if udpAddr, ok := destination.(*net.UDPAddr); !ok || udpAddr.String() != echoes[i].String() {
			test.Errorf("WriteTo destination %d = %#v, want *net.UDPAddr %s", i, destination, echoes[i])
		}
	}
	if got := calls.Load(); got != 1 {
		test.Errorf("ListenPacket calls for two destinations = %d, want 1", got)
	}
	conn.Close()
	select {
	case <-call.conn.closed:
	case <-time.After(udpTestWait):
		test.Fatal("the dialer socket stayed open after the client closed its association")
	}
}

func TestRunProxySOCKS5AssociateFails(test *testing.T) {
	for _, testCase := range []struct {
		name   string
		refuse bool
		relay  net.IP
	}{
		{name: "listen_packet_refused", refuse: true, relay: net.IPv4zero},
		// 192.0.2.1 (TEST-NET-1) is never local, so the relay socket cannot bind to it.
		{name: "relay_unbindable", relay: net.IPv4(192, 0, 2, 1)},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			var calls atomic.Int32
			record := make(chan listenPacketCall, 4)
			dialer := recordingDialer(&calls, record)
			if testCase.refuse {
				dialer.ListenPacketConfig = bridge.ListenPacketConfigFunc(func(ctx context.Context, network, address string) (net.PacketConn, error) {
					calls.Add(1)
					return nil, errors.New("udp refused by rule")
				})
			}
			proxy := startSOCKS5Proxy(test, dialer)
			if _, ok := rawAssociate(test, proxy, testCase.relay); ok {
				test.Fatal("ASSOCIATE succeeded")
			}
			if got := calls.Load(); got != 1 {
				test.Errorf("ListenPacket calls = %d, want 1", got)
			}
			if testCase.refuse {
				return
			}
			select {
			case <-receiveCall(test, record).conn.closed:
			case <-time.After(udpTestWait):
				test.Fatal("the dialer socket stayed open after the ASSOCIATE failed")
			}
		})
	}
}

func TestRunProxySOCKS5AssociateWithoutListenPacketRelaysLocally(test *testing.T) {
	dialer := bridge.DialFunc(chain.Local.DialContext)
	if _, ok := any(dialer).(bridge.ListenPacketConfig); ok {
		test.Fatal("test dialer must not implement bridge.ListenPacketConfig")
	}
	relay, ok := rawAssociate(test, startSOCKS5Proxy(test, dialer), net.IPv4zero)
	if !ok {
		test.Fatal("ASSOCIATE failed")
	}
	reply := rawExchange(test, relay, startUDPEcho(test).(*net.UDPAddr), "raw")
	if !strings.HasPrefix(reply, "raw|") {
		test.Errorf("reply = %q, want echo of raw", reply)
	}
	if port := replyPort(test, reply); port != relay.Port {
		test.Errorf("echo saw sender port %d, want BND.PORT %d of the relay socket the client was told", port, relay.Port)
	}
}

// rawAssociate opens a UDP association by hand asking for a relay on relayIP, and returns the relay address of
// its reply on loopback, or false if the reply is a failure.
func rawAssociate(test *testing.T, proxy string, relayIP net.IP) (*net.UDPAddr, bool) {
	test.Helper()
	control, err := net.DialTimeout("tcp", proxy, udpTestWait)
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { control.Close() })
	if err := control.SetDeadline(time.Now().Add(udpTestWait)); err != nil {
		test.Fatal(err)
	}
	request := append([]byte{5, 1, 0, 5, 3, 0, 1}, relayIP.To4()...)
	if _, err := control.Write(append(request, 0, 0)); err != nil {
		test.Fatal(err)
	}
	reply := make([]byte, 2+3)
	if _, err := io.ReadFull(control, reply); err != nil {
		test.Fatal(err)
	}
	if reply[3] != 0 {
		return nil, false
	}
	var atyp [1]byte
	if _, err := io.ReadFull(control, atyp[:]); err != nil {
		test.Fatal(err)
	}
	size := map[byte]int{1: net.IPv4len, 4: net.IPv6len}[atyp[0]]
	if size == 0 {
		test.Fatalf("ASSOCIATE reply address type %d, want an IP", atyp[0])
	}
	bound := make([]byte, size+2)
	if _, err := io.ReadFull(control, bound); err != nil {
		test.Fatal(err)
	}
	return &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(bound[size])<<8 | int(bound[size+1])}, true
}

// rawExchange sends payload to target through relay with a SOCKS5 UDP header and returns the reply's payload.
func rawExchange(test *testing.T, relay, target *net.UDPAddr, payload string) string {
	test.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(udpTestWait)); err != nil {
		test.Fatal(err)
	}
	datagram := append([]byte{0, 0, 0, 1}, target.IP.To4()...)
	datagram = append(datagram, byte(target.Port>>8), byte(target.Port))
	if _, err := conn.WriteTo(append(datagram, payload...), relay); err != nil {
		test.Fatal(err)
	}
	buf := make([]byte, 2048)
	n, _, err := conn.ReadFrom(buf)
	if err != nil {
		test.Fatalf("reading the relayed reply to %q: %v", payload, err)
	}
	if n < len(datagram) {
		test.Fatalf("relayed reply %v is shorter than its header", buf[:n])
	}
	return string(buf[len(datagram):n])
}
