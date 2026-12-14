package tunproxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
	"github.com/wzshiming/tun"
	"golang.org/x/net/dns/dnsmessage"
	wgtun "golang.zx2c4.com/wireguard/tun"
)

// ttWait bounds every wait for something that must happen.
const ttWait = 5 * time.Second

// ttConfig is the device config every Serve test opens.
var ttConfig = tun.Config{Name: "tt", Addresses: []netip.Prefix{netip.MustParsePrefix("198.18.0.1/30")}, MTU: 1500}

func TestBypassPrefixes(test *testing.T) {
	got := BypassPrefixes([]string{"10.0.0.0/8", "192.0.2.7", "2001:db8::/32", "3fff::9", "example.invalid", "10.1.2.3/33", "*"})
	want := []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("192.0.2.7/32"),
		netip.MustParsePrefix("2001:db8::/32"),
		netip.MustParsePrefix("3fff::9/128"),
	}
	if !slices.Equal(got, want) {
		test.Fatalf("BypassPrefixes = %v, want %v", got, want)
	}
	if got := BypassPrefixes(nil); got != nil {
		test.Fatalf("BypassPrefixes(nil) = %v, want nil", got)
	}
}

func TestHandlerRoutesFlows(test *testing.T) {
	client := netip.MustParseAddrPort("198.18.0.2:50000")
	for _, scenario := range []struct {
		name, network, target, wantNetwork string
	}{
		{name: "tcp relayed", network: "tcp", target: "192.0.2.1:443", wantNetwork: "tcp"},
		{name: "dns over tcp", network: "udp", target: "192.0.2.1:53", wantNetwork: "tcp"},
		{name: "udp relayed", network: "udp", target: "192.0.2.1:443", wantNetwork: "udp"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			dials := make(chan ttDial, 1)
			flow := &ttFlow{network: scenario.network, target: netip.MustParseAddrPort(scenario.target), client: client}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				defer close(done)
				Handler(Options{Dialer: ttRecordingDialer(dials)}).ServeFlow(ctx, ttTyped(flow))
			}()
			defer func() {
				cancel()
				<-done
			}()
			want := ttDial{network: scenario.wantNetwork, address: scenario.target, client: client.String()}
			select {
			case got := <-dials:
				if got != want {
					test.Fatalf("dialed %+v, want %+v", got, want)
				}
			case <-time.After(ttWait):
				test.Fatalf("no dial, want %+v", want)
			}
		})
	}
}

func TestHandlerListensUDPThroughListenConfig(test *testing.T) {
	client := netip.MustParseAddrPort("198.18.0.2:50000")
	dials := make(chan ttDial, 1)
	listens := make(chan ttDial, 1)
	flow := &ttFlow{network: "udp", target: netip.MustParseAddrPort("192.0.2.1:443"), client: client}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		Handler(Options{Dialer: ttRecordingDialer(dials), ListenConfig: ttRecordingListenConfig(listens)}).ServeFlow(ctx, ttTyped(flow))
	}()
	defer func() {
		cancel()
		<-done
	}()
	want := ttDial{network: "udp4", address: ":0", client: client.String()}
	select {
	case got := <-listens:
		if got != want {
			test.Fatalf("listened %+v, want %+v", got, want)
		}
	case got := <-dials:
		test.Fatalf("dialed %+v, want a listen %+v", got, want)
	case <-time.After(ttWait):
		test.Fatalf("no listen, want %+v", want)
	}
}

func TestHandlerDNSOptions(test *testing.T) {
	client := netip.MustParseAddrPort("198.18.0.2:50000")
	for _, scenario := range []struct {
		name   string
		dns    DNS
		listen bool
		want   ttDial
	}{
		{name: "server", dns: DNS{Server: "192.0.2.53:5353"}, want: ttDial{network: "tcp", address: "192.0.2.53:5353", client: client.String()}},
		{name: "as udp per destination", dns: DNS{AsUDP: true}, want: ttDial{network: "udp", address: "192.0.2.1:53", client: client.String()}},
		{name: "as udp full cone", dns: DNS{AsUDP: true}, listen: true, want: ttDial{network: "udp4", address: ":0", client: client.String()}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			calls := make(chan ttDial, 1)
			opts := Options{Dialer: ttRecordingDialer(calls), DNS: scenario.dns}
			if scenario.listen {
				opts.ListenConfig = ttRecordingListenConfig(calls)
			}
			flow := &ttFlow{network: "udp", target: netip.MustParseAddrPort("192.0.2.1:53"), client: client}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				defer close(done)
				Handler(opts).ServeFlow(ctx, ttTyped(flow))
			}()
			defer func() {
				cancel()
				<-done
			}()
			select {
			case got := <-calls:
				if got != scenario.want {
					test.Fatalf("served %+v, want %+v", got, scenario.want)
				}
			case <-time.After(ttWait):
				test.Fatalf("nothing served, want %+v", scenario.want)
			}
		})
	}
}

func TestHandlerIdleOptionsEndSessions(test *testing.T) {
	client := netip.MustParseAddrPort("198.18.0.2:50000")
	for _, scenario := range []struct {
		name   string
		opts   Options
		target string
	}{
		{name: "udp", opts: Options{UDPIdle: 10 * time.Millisecond}, target: "192.0.2.1:443"},
		{name: "dns", opts: Options{DNS: DNS{Idle: 10 * time.Millisecond}}, target: "192.0.2.1:53"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			opts := scenario.opts
			opts.Dialer = ttRecordingDialer(make(chan ttDial, 1))
			flow := &ttFlow{network: "udp", target: netip.MustParseAddrPort(scenario.target), client: client}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan struct{})
			go func() {
				defer close(done)
				Handler(opts).ServeFlow(ctx, ttTyped(flow))
			}()
			select {
			case <-done:
			case <-time.After(ttWait):
				cancel()
				<-done
				test.Fatalf("session still served %v after it idled, want it ended by the 10ms idle", ttWait)
			}
		})
	}
}

func TestHandlerWrapsEachAcceptedConnOnce(test *testing.T) {
	client := netip.MustParseAddrPort("198.18.0.2:50000")
	for _, scenario := range []struct{ name, network, target string }{
		{name: "tcp", network: "tcp", target: "192.0.2.1:443"},
		{name: "dns", network: "udp", target: "192.0.2.1:53"},
		{name: "udp", network: "udp", target: "192.0.2.1:443"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			flow := ttNewAnsweredFlow(scenario.network, netip.MustParseAddrPort(scenario.target), client)
			wraps := &ttWraps{}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan struct{})
			go func() {
				defer close(done)
				Handler(Options{Dialer: ttPipeDialer{}, WrapConn: wraps.wrap}).ServeFlow(ctx, ttTyped(flow))
			}()
			var accepted net.Conn
			select {
			case accepted = <-flow.accepted:
			case <-time.After(ttWait):
				test.Fatal("the flow was never accepted")
			}
			cancel()
			select {
			case <-done:
			case <-time.After(ttWait):
				test.Fatal("ServeFlow did not return once ctx ended")
			}
			wrapped := wraps.all()
			if len(wrapped) != 1 {
				test.Fatalf("WrapConn called %d times, want once", len(wrapped))
			}
			if ttUntyped(wrapped[0].Conn) != accepted || !wrapped[0].closed.Load() {
				test.Fatalf("wrapped %v, closed by the handler: %v; want the accepted %v, closed", wrapped[0].Conn, wrapped[0].closed.Load(), accepted)
			}
		})
	}
}

func TestHandlerDoesNotWrapRejectedFlows(test *testing.T) {
	flow := ttNewAnsweredFlow("tcp", netip.MustParseAddrPort("192.0.2.1:443"), netip.MustParseAddrPort("198.18.0.2:50000"))
	wraps := &ttWraps{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		Handler(Options{Dialer: ttRecordingDialer(make(chan ttDial, 1)), WrapConn: wraps.wrap}).ServeFlow(ctx, ttTyped(flow))
	}()
	select {
	case <-done:
	case <-time.After(ttWait):
		test.Fatal("ServeFlow of a flow whose dial failed did not return")
	}
	if !flow.rejected.Load() || len(flow.accepted) != 0 {
		test.Fatalf("rejected: %v, accepted %d times; want the failed dial to reject the flow", flow.rejected.Load(), len(flow.accepted))
	}
	if wrapped := wraps.all(); len(wrapped) != 0 {
		test.Fatalf("WrapConn called %d times for a rejected flow, want never", len(wrapped))
	}
}

func TestHandlerAnswersRepeatedDNSQueryFromCache(test *testing.T) {
	question := dnsmessage.Question{Name: dnsmessage.MustNewName("example.com."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}
	query, err := (&dnsmessage.Message{Header: dnsmessage.Header{ID: 0x1234, RecursionDesired: true}, Questions: []dnsmessage.Question{question}}).Pack()
	if err != nil {
		test.Fatal(err)
	}
	reply, err := (&dnsmessage.Message{
		Header:    dnsmessage.Header{ID: 0x1234, Response: true, RecursionDesired: true, RecursionAvailable: true},
		Questions: []dnsmessage.Question{question},
		Answers: []dnsmessage.Resource{{
			Header: dnsmessage.ResourceHeader{Name: question.Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 300},
			Body:   &dnsmessage.AResource{A: [4]byte{192, 0, 2, 80}},
		}},
	}).Pack()
	if err != nil {
		test.Fatal(err)
	}
	server := &ttDNSServer{reply: reply}
	var seen sync.Mutex
	var replies [][]byte
	handler := Handler(Options{Dialer: server, WrapConn: (&ttWraps{}).wrap, DNSReply: func(reply []byte) {
		seen.Lock()
		replies = append(replies, bytes.Clone(reply))
		seen.Unlock()
	}})
	ask := func(port uint16) []byte {
		test.Helper()
		client := netip.AddrPortFrom(netip.MustParseAddr("198.18.0.2"), port)
		flow := &ttQueryFlow{ttFlow: ttFlow{network: "udp", target: netip.MustParseAddrPort("192.0.2.1:53"), client: client}, query: query, replies: make(chan []byte, 1)}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			handler.ServeFlow(ctx, ttTyped(flow))
		}()
		test.Cleanup(func() {
			cancel()
			select {
			case <-done:
			case <-time.After(ttWait):
				test.Errorf("the DNS session of %v still served %v after its ctx ended", client, ttWait)
			}
		})
		select {
		case got := <-flow.replies:
			return got
		case <-time.After(ttWait):
			test.Fatalf("no reply within %v to the DNS query of %v; the upstream was dialed %d times and read %d frames", ttWait, client, server.dials.Load(), server.frames.Load())
			return nil
		}
	}
	if got := ask(50000); !bytes.Equal(got, reply) {
		test.Fatalf("first reply %x, want the upstream's %x", got, reply)
	}
	// The cache packs the answer anew, each TTL less the whole seconds it was kept.
	if got, want := ttTimeless(ask(50001)), ttTimeless(reply); got != want {
		test.Fatalf("reply to the same query from another port:\n%s\nwant the upstream's answer:\n%s", got, want)
	}
	if dials, frames := server.dials.Load(), server.frames.Load(); dials != 1 || frames != 1 {
		test.Fatalf("the upstream was dialed %d times and read %d frames, want once each: the cache answers the query repeated from another port", dials, frames)
	}
	seen.Lock()
	defer seen.Unlock()
	if len(replies) != 2 || !bytes.Equal(replies[0], reply) || ttTimeless(replies[1]) != ttTimeless(reply) {
		test.Fatalf("DNSReply saw %d replies, want the upstream's and the cached one", len(replies))
	}
}

func TestServeReturnsOpenError(test *testing.T) {
	openErr := fmt.Errorf("tt open: %w", tun.ErrNotElevated)
	var requested []tun.Config
	var ups atomic.Int32
	err := Serve(context.Background(), Options{
		Config: ttConfig,
		Open: func(ctx context.Context, cfg tun.Config) (*tun.Device, error) {
			requested = append(requested, cfg)
			return nil, openErr
		},
		Up: func(*tun.Device) { ups.Add(1) },
	})
	if !errors.Is(err, tun.ErrNotElevated) || err.Error() != openErr.Error() {
		test.Fatalf("Serve = %v, want the open error %v", err, openErr)
	}
	if len(requested) != 1 || requested[0].Name != ttConfig.Name {
		test.Fatalf("opened with %+v, want once with %+v", requested, ttConfig)
	}
	if n := ups.Load(); n != 0 {
		test.Fatalf("Up called %d times after a failed open, want none", n)
	}
}

func TestServeCallsUpBeforeServing(test *testing.T) {
	device := ttNewDevice()
	opened := &tun.Device{Device: device, Interface: "tt9"}
	var ups []*tun.Device
	var early bool
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, Options{
			Config: ttConfig,
			Open:   func(context.Context, tun.Config) (*tun.Device, error) { return opened, nil },
			Up: func(dev *tun.Device) {
				ups = append(ups, dev)
				select {
				case <-device.read:
					early = true
				default:
				}
			},
		})
	}()
	select {
	case <-device.read:
	case <-time.After(ttWait):
		test.Fatal("the device was never read")
	}
	cancel()
	ttServed(test, done)
	if len(ups) != 1 || ups[0] != opened || early {
		test.Fatalf("Up got %v, read before Up = %v; want the opened device once, before the first read", ups, early)
	}
}

func TestServeWithoutUpServesDevice(test *testing.T) {
	client := netip.MustParseAddrPort("198.18.0.2:50000")
	device := ttNewDevice()
	dials := make(chan ttDial, 1)
	opts := ttOptions(device, ttRecordingDialer(dials), nil)
	opts.Up = nil
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, opts) }()
	device.inbound <- ttUDPPacket(client, netip.MustParseAddrPort("192.0.2.1:53"), ttDNSQuery())
	select {
	case <-dials:
	case err := <-done:
		test.Fatalf("Serve without Up = %v, want it serving", err)
	case <-time.After(ttWait):
		test.Fatal("nothing served without Up")
	}
	cancel()
	ttServed(test, done)
}

func TestServeEndsWithContext(test *testing.T) {
	device := ttNewDevice()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, ttOptions(device, nil, nil)) }()
	<-device.read
	cancel()
	ttServed(test, done)
	if !device.isClosed() {
		test.Fatal("the device is open after Serve returned, want it closed")
	}
}

func TestServeEndsWhenDeviceFails(test *testing.T) {
	device := ttNewDevice()
	device.readErr = errors.New("tt device gone")
	done := make(chan error, 1)
	go func() { done <- Serve(context.Background(), ttOptions(device, nil, nil)) }()
	if err := ttServed(test, done); err == nil {
		test.Fatal("Serve = nil after the device failed, want an error")
	}
}

func TestServeRelaysFlowsThroughHandler(test *testing.T) {
	client := netip.MustParseAddrPort("198.18.0.2:50000")
	for _, scenario := range []struct {
		name, target string
		cone         bool
		want         ttDial
	}{
		{name: "dns over tcp", target: "192.0.2.1:53", want: ttDial{network: "tcp", address: "192.0.2.1:53", client: client.String()}},
		{name: "udp per destination", target: "192.0.2.1:443", want: ttDial{network: "udp", address: "192.0.2.1:443", client: client.String()}},
		{name: "udp full cone", target: "192.0.2.1:443", cone: true, want: ttDial{network: "udp4", address: ":0", client: client.String()}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			calls := make(chan ttDial, 1)
			var listen netflow.PacketListener
			if scenario.cone {
				listen = ttRecordingListenConfig(calls)
			}
			device := ttNewDevice()
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() { done <- Serve(ctx, ttOptions(device, ttRecordingDialer(calls), listen)) }()
			defer func() {
				cancel()
				ttServed(test, done)
			}()
			device.inbound <- ttUDPPacket(client, netip.MustParseAddrPort(scenario.target), ttDNSQuery())
			select {
			case got := <-calls:
				if got != scenario.want {
					test.Fatalf("served %+v, want %+v", got, scenario.want)
				}
			case <-time.After(ttWait):
				test.Fatalf("nothing served, want %+v", scenario.want)
			}
		})
	}
}

// ttOptions serves device with dialer and listen.
func ttOptions(device *ttDevice, dialer netflow.Dialer, listen netflow.PacketListener) Options {
	return Options{
		Config:       ttConfig,
		Open:         func(context.Context, tun.Config) (*tun.Device, error) { return &tun.Device{Device: device}, nil },
		Dialer:       dialer,
		ListenConfig: listen,
	}
}

// ttServed waits for Serve to return and returns its error.
func ttServed(test *testing.T, done <-chan error) error {
	test.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(ttWait):
		test.Fatal("Serve did not return")
		return nil
	}
}

// ttUDPPacket is an IPv4 UDP datagram from source to target, without a UDP checksum.
func ttUDPPacket(source, target netip.AddrPort, payload []byte) []byte {
	packet := make([]byte, 28+len(payload))
	packet[0] = 0x45
	binary.BigEndian.PutUint16(packet[2:], uint16(len(packet)))
	packet[8] = 64
	packet[9] = 17
	from, to := source.Addr().As4(), target.Addr().As4()
	copy(packet[12:16], from[:])
	copy(packet[16:20], to[:])
	var sum uint32
	for index := 0; index < 20; index += 2 {
		sum += uint32(binary.BigEndian.Uint16(packet[index:]))
	}
	for sum>>16 != 0 {
		sum = sum&0xffff + sum>>16
	}
	binary.BigEndian.PutUint16(packet[10:], ^uint16(sum))
	binary.BigEndian.PutUint16(packet[20:], source.Port())
	binary.BigEndian.PutUint16(packet[22:], target.Port())
	binary.BigEndian.PutUint16(packet[24:], uint16(8+len(payload)))
	copy(packet[28:], payload)
	return packet
}

// ttTimeless renders message, a DNS message, with the TTLs of its answers zeroed, or the error it fails to unpack with.
func ttTimeless(message []byte) string {
	var parsed dnsmessage.Message
	if err := parsed.Unpack(message); err != nil {
		return err.Error()
	}
	for index := range parsed.Answers {
		parsed.Answers[index].Header.TTL = 0
	}
	return parsed.GoString()
}

// ttDevice is a TUN that reads the packets sent on inbound, or fails with readErr, and drops every packet written.
type ttDevice struct {
	inbound  chan []byte
	readErr  error
	events   chan wgtun.Event
	read     chan struct{}
	readOnce sync.Once
	done     chan struct{}
	once     sync.Once
}

func ttNewDevice() *ttDevice {
	return &ttDevice{inbound: make(chan []byte), events: make(chan wgtun.Event), read: make(chan struct{}), done: make(chan struct{})}
}

func (device *ttDevice) File() *os.File                               { return nil }
func (device *ttDevice) Write(bufs [][]byte, offset int) (int, error) { return len(bufs), nil }
func (device *ttDevice) MTU() (int, error)                            { return 1500, nil }
func (device *ttDevice) Name() (string, error)                        { return "tt9", nil }
func (device *ttDevice) Events() <-chan wgtun.Event                   { return device.events }
func (device *ttDevice) BatchSize() int                               { return 1 }

func (device *ttDevice) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	device.readOnce.Do(func() { close(device.read) })
	if device.readErr != nil {
		return 0, device.readErr
	}
	select {
	case packet := <-device.inbound:
		sizes[0] = copy(bufs[0][offset:], packet)
		return 1, nil
	case <-device.done:
		return 0, os.ErrClosed
	}
}

func (device *ttDevice) Close() error {
	device.once.Do(func() {
		close(device.done)
		close(device.events)
	})
	return nil
}

func (device *ttDevice) isClosed() bool {
	select {
	case <-device.done:
		return true
	default:
		return false
	}
}

type ttDial struct{ network, address, client string }

// ttRecordingDialer sends each dial, with the captured flow's client, to its channel and fails it.
type ttRecordingDialer chan ttDial

func (dials ttRecordingDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	select {
	case dials <- ttDial{network: network, address: address, client: ttClient(ctx)}:
	default:
	}
	return nil, errors.New("refused")
}

// ttRecordingListenConfig sends each packet listen, with the captured session's client, to its channel and fails it.
type ttRecordingListenConfig chan ttDial

func (listens ttRecordingListenConfig) Listen(ctx context.Context, network, address string) (net.Listener, error) {
	return nil, errors.ErrUnsupported
}

func (listens ttRecordingListenConfig) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	select {
	case listens <- ttDial{network: network, address: address, client: ttClient(ctx)}:
	default:
	}
	return nil, errors.New("refused")
}

// ttClient is the captured flow's client in ctx, or empty.
func ttClient(ctx context.Context) string {
	if client := netflow.ClientAddr(ctx); client != nil {
		return client.String()
	}
	return ""
}

// ttFlow is a captured flow whose session sends one datagram to its target.
type ttFlow struct {
	network        string
	target, client netip.AddrPort
}

func (flow *ttFlow) Network() string        { return flow.network }
func (flow *ttFlow) Target() netip.AddrPort { return flow.target }
func (flow *ttFlow) Client() netip.AddrPort { return flow.client }
func (flow *ttFlow) Reject()                {}

func (flow *ttFlow) Accept() (net.Conn, error) {
	return &ttSessionConn{target: flow.target, closed: make(chan struct{})}, nil
}

// ttSessionConn is a UDP session that reads one datagram, then blocks until closed.
type ttSessionConn struct {
	net.Conn
	target    netip.AddrPort
	sent      atomic.Bool
	closed    chan struct{}
	closeOnce sync.Once
}

func (conn *ttSessionConn) ReadFrom(b []byte) (int, net.Addr, error) {
	if !conn.sent.Swap(true) {
		return copy(b, ttDNSQuery()), net.UDPAddrFromAddrPort(conn.target), nil
	}
	<-conn.closed
	return 0, nil, net.ErrClosed
}

func (conn *ttSessionConn) WriteTo(b []byte, _ net.Addr) (int, error) { return len(b), nil }

func (conn *ttSessionConn) Close() error {
	conn.closeOnce.Do(func() { close(conn.closed) })
	return nil
}

// ttAnsweredFlow is a ttFlow recording its answer; Accept sends the conn it returns, a pipe for tcp, to accepted.
type ttAnsweredFlow struct {
	ttFlow
	accepted chan net.Conn
	rejected atomic.Bool
}

func ttNewAnsweredFlow(network string, target, client netip.AddrPort) *ttAnsweredFlow {
	return &ttAnsweredFlow{ttFlow: ttFlow{network: network, target: target, client: client}, accepted: make(chan net.Conn, 1)}
}

func (flow *ttAnsweredFlow) Accept() (net.Conn, error) {
	var conn net.Conn = &ttSessionConn{target: flow.target, closed: make(chan struct{})}
	if flow.network == "tcp" {
		conn, _ = net.Pipe()
	}
	select {
	case flow.accepted <- conn:
	default:
	}
	return conn, nil
}

func (flow *ttAnsweredFlow) Reject() { flow.rejected.Store(true) }

// ttQueryFlow is a ttFlow whose session sends query to its target once and hands each datagram sent back to replies.
type ttQueryFlow struct {
	ttFlow
	query   []byte
	replies chan []byte
}

func (flow *ttQueryFlow) Accept() (net.Conn, error) {
	return &ttQuerySession{ttSessionConn: ttSessionConn{target: flow.target, closed: make(chan struct{})}, flow: flow}, nil
}

// ttQuerySession is the session of a ttQueryFlow.
type ttQuerySession struct {
	ttSessionConn
	flow *ttQueryFlow
}

func (conn *ttQuerySession) ReadFrom(b []byte) (int, net.Addr, error) {
	if !conn.sent.Swap(true) {
		return copy(b, conn.flow.query), net.UDPAddrFromAddrPort(conn.target), nil
	}
	<-conn.closed
	return 0, nil, net.ErrClosed
}

func (conn *ttQuerySession) WriteTo(b []byte, _ net.Addr) (int, error) {
	select {
	case conn.flow.replies <- bytes.Clone(b):
		return len(b), nil
	case <-conn.closed:
		return 0, net.ErrClosed
	}
}

// ttPipeDialer connects every dial to a pipe whose far end reads and drops what is sent, answering nothing.
type ttPipeDialer struct{}

func (ttPipeDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	conn, far := net.Pipe()
	go func() {
		defer far.Close()
		io.Copy(io.Discard, far)
	}()
	return conn, nil
}

// ttDNSServer connects every dial to a pipe whose far end answers each length-framed message with reply under the message's ID, counting dials and frames.
type ttDNSServer struct {
	reply         []byte
	dials, frames atomic.Int32
}

func (server *ttDNSServer) DialContext(context.Context, string, string) (net.Conn, error) {
	server.dials.Add(1)
	conn, far := net.Pipe()
	go server.serve(far)
	return conn, nil
}

// serve answers each frame read from conn until conn fails.
func (server *ttDNSServer) serve(conn net.Conn) {
	defer conn.Close()
	var size [2]byte
	for {
		if _, err := io.ReadFull(conn, size[:]); err != nil {
			return
		}
		message := make([]byte, binary.BigEndian.Uint16(size[:]))
		if _, err := io.ReadFull(conn, message); err != nil || len(message) < 2 {
			return
		}
		server.frames.Add(1)
		answer := append(binary.BigEndian.AppendUint16(nil, uint16(len(server.reply))), server.reply...)
		copy(answer[2:4], message[:2])
		if _, err := conn.Write(answer); err != nil {
			return
		}
	}
}

// ttWraps is a WrapConn recording each conn it wraps.
type ttWraps struct {
	mu      sync.Mutex
	wrapped []*ttWrappedConn
}

func (wraps *ttWraps) wrap(inner net.Conn) net.Conn {
	wraps.mu.Lock()
	defer wraps.mu.Unlock()
	wrapped := &ttWrappedConn{Conn: inner}
	wraps.wrapped = append(wraps.wrapped, wrapped)
	return wrapped
}

func (wraps *ttWraps) all() []*ttWrappedConn {
	wraps.mu.Lock()
	defer wraps.mu.Unlock()
	return slices.Clone(wraps.wrapped)
}

// ttWrappedConn is the conn ttWraps returns: the accepted conn with its datagram methods, recording Close.
type ttWrappedConn struct {
	net.Conn
	closed atomic.Bool
}

func (conn *ttWrappedConn) ReadFrom(b []byte) (int, net.Addr, error) {
	return conn.Conn.(net.PacketConn).ReadFrom(b)
}

func (conn *ttWrappedConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	return conn.Conn.(net.PacketConn).WriteTo(b, addr)
}

func (conn *ttWrappedConn) Close() error {
	conn.closed.Store(true)
	return conn.Conn.Close()
}

// ttDNSQuery is a well-formed DNS query for example.com A, which the DNS handler asks upstream; one that does not parse it answers itself.
func ttDNSQuery() []byte {
	question := dnsmessage.Question{Name: dnsmessage.MustNewName("example.com."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}
	query, err := (&dnsmessage.Message{Header: dnsmessage.Header{ID: 0x4242, RecursionDesired: true}, Questions: []dnsmessage.Question{question}}).Pack()
	if err != nil {
		panic(err)
	}
	return query
}

func TestHandlerDNSKeepsBackTheDisabledFamily(test *testing.T) {
	for _, scenario := range []struct {
		name     string
		opts     Options
		ask      dnsmessage.Type
		upstream bool
	}{
		{name: "A without IPv4", opts: Options{NoIPv4: true}, ask: dnsmessage.TypeA},
		{name: "AAAA without IPv6", opts: Options{NoIPv6: true}, ask: dnsmessage.TypeAAAA},
		{name: "A without IPv6", opts: Options{NoIPv6: true}, ask: dnsmessage.TypeA, upstream: true},
		{name: "AAAA without IPv4", opts: Options{NoIPv4: true}, ask: dnsmessage.TypeAAAA, upstream: true},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			question := dnsmessage.Question{Name: dnsmessage.MustNewName("example.com."), Type: scenario.ask, Class: dnsmessage.ClassINET}
			query, err := (&dnsmessage.Message{Header: dnsmessage.Header{ID: 0x5151, RecursionDesired: true}, Questions: []dnsmessage.Question{question}}).Pack()
			if err != nil {
				test.Fatal(err)
			}
			answer := dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: question.Name, Type: scenario.ask, Class: dnsmessage.ClassINET, TTL: 300}}
			if scenario.ask == dnsmessage.TypeA {
				answer.Body = &dnsmessage.AResource{A: [4]byte{192, 0, 2, 80}}
			} else {
				answer.Body = &dnsmessage.AAAAResource{AAAA: netip.MustParseAddr("2001:db8::80").As16()}
			}
			reply, err := (&dnsmessage.Message{
				Header:    dnsmessage.Header{ID: 0x5151, Response: true, RecursionDesired: true, RecursionAvailable: true},
				Questions: []dnsmessage.Question{question},
				Answers:   []dnsmessage.Resource{answer},
			}).Pack()
			if err != nil {
				test.Fatal(err)
			}
			server := &ttDNSServer{reply: reply}
			opts := scenario.opts
			opts.Dialer = server
			handler := Handler(opts)
			flow := &ttQueryFlow{ttFlow: ttFlow{network: "udp", target: netip.MustParseAddrPort("192.0.2.1:53"), client: netip.MustParseAddrPort("198.18.0.2:50000")}, query: query, replies: make(chan []byte, 1)}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				defer close(done)
				handler.ServeFlow(ctx, ttTyped(flow))
			}()
			defer func() {
				cancel()
				<-done
			}()
			var got []byte
			select {
			case got = <-flow.replies:
			case <-time.After(ttWait):
				test.Fatalf("no reply within %v; the upstream was dialed %d times", ttWait, server.dials.Load())
			}
			var parsed dnsmessage.Message
			if err := parsed.Unpack(got); err != nil {
				test.Fatalf("reply %x does not parse: %v", got, err)
			}
			if parsed.ID != 0x5151 || parsed.RCode != dnsmessage.RCodeSuccess {
				test.Fatalf("reply header %+v, want ID 0x5151 and NOERROR", parsed.Header)
			}
			if scenario.upstream {
				if len(parsed.Answers) != 1 || server.dials.Load() != 1 {
					test.Fatalf("got %d answers after %d dials, want the upstream's one answer", len(parsed.Answers), server.dials.Load())
				}
				return
			}
			if len(parsed.Answers) != 0 || server.dials.Load() != 0 {
				test.Fatalf("got %d answers after %d dials, want none without asking the upstream", len(parsed.Answers), server.dials.Load())
			}
		})
	}
}

func TestDNSDialSendsTheDirectServersThroughTheDirectDialer(test *testing.T) {
	var through, direct []string
	dial := func(_ context.Context, _, address string) (net.Conn, error) {
		through = append(through, address)
		return nil, errors.ErrUnsupported
	}
	options := DNS{
		Direct: func(server netip.AddrPort) bool { return server.Addr().IsPrivate() },
		DirectDialer: netflow.DialFunc(func(_ context.Context, _, address string) (net.Conn, error) {
			direct = append(direct, address)
			return nil, errors.ErrUnsupported
		}),
	}
	got := dnsDial(dial, options)
	for _, address := range []string{"192.168.1.1:53", "8.8.8.8:53", "dns.example:53"} {
		got(context.Background(), "tcp", address)
	}
	if !reflect.DeepEqual(direct, []string{"192.168.1.1:53"}) || !reflect.DeepEqual(through, []string{"8.8.8.8:53", "dns.example:53"}) {
		test.Fatalf("direct %q, through the way %q", direct, through)
	}
	if dnsDial(dial, DNS{}) == nil {
		test.Fatal("dnsDial without Direct is nil")
	}
}

func TestDirectFallbackAsksTheAddressedDirectServerAfterTheGlobalOne(test *testing.T) {
	query, err := (&dnsmessage.Message{
		Header:    dnsmessage.Header{ID: 7, RecursionDesired: true},
		Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName("host.tailnet.ts.net."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}},
	}).Pack()
	if err != nil {
		test.Fatal(err)
	}
	reply := func(rcode dnsmessage.RCode) []byte {
		b, err := (&dnsmessage.Message{Header: dnsmessage.Header{ID: 7, Response: true, RCode: rcode}}).Pack()
		if err != nil {
			test.Fatal(err)
		}
		return b
	}
	direct := func(server netip.AddrPort) bool {
		return server.Addr().Is4() && server.Addr().IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(server.Addr())
	}
	const global = "1.1.1.1:53"
	for _, scenario := range []struct {
		name     string
		server   string
		global   func() ([]byte, error)
		wantAsks []string
		want     dnsmessage.RCode
	}{
		{"a direct server after NXDOMAIN", "100.100.100.100:53", func() ([]byte, error) { return reply(dnsmessage.RCodeNameError), nil }, []string{global, "100.100.100.100:53"}, dnsmessage.RCodeSuccess},
		{"a direct server after a failure", "192.168.1.1:53", func() ([]byte, error) { return nil, errors.ErrUnsupported }, []string{global, "192.168.1.1:53"}, dnsmessage.RCodeSuccess},
		{"a direct server after no reply", "192.168.1.1:53", func() ([]byte, error) { return nil, nil }, []string{global, "192.168.1.1:53"}, dnsmessage.RCodeSuccess},
		{"the global answer of a direct server", "100.100.100.100:53", func() ([]byte, error) { return reply(dnsmessage.RCodeSuccess), nil }, []string{global}, dnsmessage.RCodeSuccess},
		{"NXDOMAIN of another server", "8.8.8.8:53", func() ([]byte, error) { return reply(dnsmessage.RCodeNameError), nil }, []string{global}, dnsmessage.RCodeNameError},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			var asks []string
			next := dns.ResolverFunc(func(_ context.Context, q *dns.Query) ([]byte, error) {
				asks = append(asks, q.Upstreams...)
				if q.Upstreams[0] == global {
					return scenario.global()
				}
				return reply(dnsmessage.RCodeSuccess), nil
			})
			got, err := directFallback(direct)(next).Resolve(context.Background(), &dns.Query{Message: query, Server: scenario.server, Upstreams: []string{global}})
			if err != nil {
				test.Fatal(err)
			}
			if !reflect.DeepEqual(asks, scenario.wantAsks) {
				test.Fatalf("asked %q, want %q", asks, scenario.wantAsks)
			}
			var p dnsmessage.Parser
			header, err := p.Start(got)
			if err != nil || header.RCode != scenario.want {
				test.Fatalf("got rcode %v (%v), want %v", header.RCode, err, scenario.want)
			}
		})
	}
}

// ttConnFlow is a flow whose Accept returns conn.
type ttConnFlow struct {
	ttFlow
	conn net.Conn
}

func (flow *ttConnFlow) Accept() (net.Conn, error) { return flow.conn, nil }

func TestHandlerAnswersDNSOverTCPWithTheDisabledFamilyKeptBack(test *testing.T) {
	question := dnsmessage.Question{Name: dnsmessage.MustNewName("example.com."), Type: dnsmessage.TypeAAAA, Class: dnsmessage.ClassINET}
	query, err := (&dnsmessage.Message{Header: dnsmessage.Header{ID: 0x5252, RecursionDesired: true}, Questions: []dnsmessage.Question{question}}).Pack()
	if err != nil {
		test.Fatal(err)
	}
	server := &ttDNSServer{}
	handler := Handler(Options{Dialer: server, NoIPv6: true})
	client, conn := net.Pipe()
	defer client.Close()
	flow := &ttConnFlow{ttFlow: ttFlow{network: "tcp", target: netip.MustParseAddrPort("100.100.100.100:53"), client: netip.MustParseAddrPort("198.18.0.2:50000")}, conn: conn}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		handler.ServeFlow(ctx, ttTyped(flow))
	}()
	defer func() {
		cancel()
		client.Close()
		<-done
	}()
	client.SetDeadline(time.Now().Add(ttWait))
	framed := binary.BigEndian.AppendUint16(nil, uint16(len(query)))
	if _, err := client.Write(append(framed, query...)); err != nil {
		test.Fatal(err)
	}
	var size [2]byte
	if _, err := io.ReadFull(client, size[:]); err != nil {
		test.Fatalf("no reply over TCP: %v", err)
	}
	reply := make([]byte, binary.BigEndian.Uint16(size[:]))
	if _, err := io.ReadFull(client, reply); err != nil {
		test.Fatal(err)
	}
	var parsed dnsmessage.Message
	if err := parsed.Unpack(reply); err != nil {
		test.Fatalf("reply %x does not parse: %v", reply, err)
	}
	if parsed.ID != 0x5252 || parsed.RCode != dnsmessage.RCodeSuccess || len(parsed.Answers) != 0 || server.dials.Load() != 0 {
		test.Fatalf("reply %+v with %d answers after %d dials, want an empty NOERROR without asking the upstream", parsed.Header, len(parsed.Answers), server.dials.Load())
	}
}

// ttRejectedFlow records whether it was rejected; its Accept fails.
type ttRejectedFlow struct {
	ttFlow
	rejected atomic.Bool
}

func (flow *ttRejectedFlow) Accept() (net.Conn, error) { return nil, errors.ErrUnsupported }
func (flow *ttRejectedFlow) Reject()                   { flow.rejected.Store(true) }

func TestHandlerRefusesTheFlowsOfTheDisabledFamilyAtOnce(test *testing.T) {
	for _, scenario := range []struct {
		name    string
		opts    Options
		network string
		target  string
		refused bool
	}{
		{"IPv6 TCP without IPv6", Options{NoIPv6: true}, "tcp", "[2001::1]:443", true},
		{"IPv6 UDP without IPv6", Options{NoIPv6: true}, "udp", "[2001::1]:443", true},
		{"IPv4 TCP without IPv6", Options{NoIPv6: true}, "tcp", "192.0.2.1:443", false},
		{"IPv4-mapped TCP without IPv4", Options{NoIPv4: true}, "tcp", "[::ffff:192.0.2.1]:443", true},
		{"IPv6 TCP without IPv4", Options{NoIPv4: true}, "tcp", "[2001::1]:443", false},
		{"IPv6 TCP with both", Options{}, "tcp", "[2001::1]:443", false},
		// The family is refused whatever the DNS mode, but the flows to port 53, which DNS in udp mode serves as any other port.
		{"IPv6 TCP without IPv6, DNS as UDP", Options{NoIPv6: true, DNS: DNS{AsUDP: true}}, "tcp", "[2001::1]:443", true},
		{"IPv6 TCP to port 53 without IPv6, DNS as UDP", Options{NoIPv6: true, DNS: DNS{AsUDP: true}}, "tcp", "[2001::1]:53", false},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			var dials atomic.Int32
			dialer := netflow.DialFunc(func(context.Context, string, string) (net.Conn, error) {
				dials.Add(1)
				return nil, errors.ErrUnsupported
			})
			flow := &ttRejectedFlow{ttFlow: ttFlow{network: scenario.network, target: netip.MustParseAddrPort(scenario.target), client: netip.MustParseAddrPort("198.18.0.2:50000")}}
			opts := scenario.opts
			opts.Dialer = dialer
			Handler(opts).ServeFlow(context.Background(), ttTyped(flow))
			if !flow.rejected.Load() {
				test.Fatal("the flow was neither served nor rejected")
			}
			if refused := dials.Load() == 0; refused != scenario.refused && scenario.network == "tcp" {
				test.Fatalf("dialed %d times, want refused = %v", dials.Load(), scenario.refused)
			}
		})
	}
}
