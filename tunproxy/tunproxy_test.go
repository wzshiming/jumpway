package tunproxy

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/big"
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
	"github.com/wzshiming/netflow/capture"
	"github.com/wzshiming/netflow/handler/dns"
	"github.com/wzshiming/tun"
	"golang.org/x/net/dns/dnsmessage"
	wgtun "golang.zx2c4.com/wireguard/tun"
)

// ttWait bounds every wait for something that must happen.
const ttWait = 5 * time.Second

// ttConfig is the device config every Serve test opens.
var ttConfig = tun.Config{Name: "tt", Addresses: []netip.Prefix{netip.MustParsePrefix("198.18.0.1/30")}, MTU: 1500}

// ttClientAddr is the client of the flows and sessions the tests make.
var ttClientAddr = netip.MustParseAddrPort("198.18.0.2:50000")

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

func TestHandlerServesEachFlowItsWay(test *testing.T) {
	for _, scenario := range []struct {
		name, network, target string
		opts                  Options
		listen                bool
		want                  ttDial
		// idles is whether the session ends by itself once idle.
		idles bool
	}{
		{name: "tcp relayed", network: "tcp", target: "192.0.2.1:443", want: ttDial{network: "tcp", address: "192.0.2.1:443"}},
		{name: "dns over tcp", network: "udp", target: "192.0.2.1:53", want: ttDial{network: "tcp", address: "192.0.2.1:53"}},
		{name: "udp per destination", network: "udp", target: "192.0.2.1:443", want: ttDial{network: "udp", address: "192.0.2.1:443"}},
		{name: "udp full cone", network: "udp", target: "192.0.2.1:443", listen: true, want: ttDial{network: "udp4", address: ":0"}},
		{name: "dns server", network: "udp", target: "192.0.2.1:53", opts: Options{DNS: DNS{Servers: []DNSServer{{Address: "192.0.2.53:5353"}}}}, want: ttDial{network: "tcp", address: "192.0.2.53:5353"}},
		{name: "dns as udp per destination", network: "udp", target: "192.0.2.1:53", opts: Options{DNS: DNS{AsUDP: true}}, want: ttDial{network: "udp", address: "192.0.2.1:53"}},
		{name: "dns as udp full cone", network: "udp", target: "192.0.2.1:53", opts: Options{DNS: DNS{AsUDP: true}}, listen: true, want: ttDial{network: "udp4", address: ":0"}},
		{name: "udp idle", network: "udp", target: "192.0.2.1:443", opts: Options{UDPIdle: 10 * time.Millisecond}, want: ttDial{network: "udp", address: "192.0.2.1:443"}, idles: true},
		{name: "dns idle", network: "udp", target: "192.0.2.1:53", opts: Options{DNS: DNS{Idle: 10 * time.Millisecond}}, want: ttDial{network: "tcp", address: "192.0.2.1:53"}, idles: true},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			calls := make(chan ttDial, 1)
			opts := scenario.opts
			opts.Dialer = ttRecordingDialer(calls)
			if scenario.listen {
				opts.ListenConfig = ttRecordingListenConfig(calls)
			}
			_, done := ttServeFlow(test, Handler(opts), ttNewFlow(scenario.network, scenario.target))
			want := scenario.want
			want.client = ttClientAddr.String()
			if got := ttWithin(test, calls, "a dial or listen"); got != want {
				test.Fatalf("served %+v, want %+v", got, want)
			}
			if scenario.idles {
				ttWithin(test, done, "the end of the idle session")
			}
		})
	}
}

func TestHandlerWrapsEachAcceptedConnOnce(test *testing.T) {
	for _, scenario := range []struct {
		name, network, target string
		// refused is whether the dial fails, so the flow is rejected and nothing is wrapped.
		refused bool
	}{
		{name: "tcp", network: "tcp", target: "192.0.2.1:443"},
		{name: "dns", network: "udp", target: "192.0.2.1:53"},
		{name: "udp", network: "udp", target: "192.0.2.1:443"},
		{name: "rejected tcp", network: "tcp", target: "192.0.2.1:443", refused: true},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			flow := ttNewFlow(scenario.network, scenario.target)
			flow.accepted = make(chan net.Conn, 1)
			wraps := &ttWraps{}
			var dialer netflow.Dialer = ttPipeDialer{}
			if scenario.refused {
				dialer = ttRecordingDialer(nil)
			}
			cancel, done := ttServeFlow(test, Handler(Options{Dialer: dialer, WrapConn: wraps.wrap}), flow)
			if scenario.refused {
				ttWithin(test, done, "the end of ServeFlow of a flow whose dial failed")
				if !flow.rejected.Load() || len(flow.accepted) != 0 || len(wraps.all()) != 0 {
					test.Fatalf("rejected: %v, accepted %d times, wrapped %d times; want the failed dial to reject the flow unwrapped", flow.rejected.Load(), len(flow.accepted), len(wraps.all()))
				}
				return
			}
			accepted := ttWithin(test, flow.accepted, "the accept of the flow")
			cancel()
			ttWithin(test, done, "the end of ServeFlow once ctx ended")
			wrapped := wraps.all()
			if len(wrapped) != 1 {
				test.Fatalf("WrapConn called %d times, want once", len(wrapped))
			}
			if !wrapped[0].closed.Load() {
				test.Fatalf("wrapped %v not closed by the handler, want the accepted %v closed", wrapped[0].Conn, accepted)
			}
		})
	}
}

func TestHandlerAnswersRepeatedDNSQueryFromCache(test *testing.T) {
	query, reply := ttDNSMessages(0x1234, dnsmessage.TypeA)
	server := &ttDNSServer{reply: reply}
	var seen sync.Mutex
	var replies [][]byte
	handler := Handler(Options{Dialer: server, WrapConn: (&ttWraps{}).wrap, DNSReply: func(reply []byte) {
		seen.Lock()
		replies = append(replies, bytes.Clone(reply))
		seen.Unlock()
	}})
	if got := ttAsk(test, handler, "udp", ttClientAddr, query); !bytes.Equal(got, reply) {
		test.Fatalf("first reply %x, want the upstream's %x", got, reply)
	}
	// The cache packs the answer anew, each TTL less the whole seconds it was kept.
	other := netip.AddrPortFrom(ttClientAddr.Addr(), ttClientAddr.Port()+1)
	if got, want := ttTimeless(ttAsk(test, handler, "udp", other, query)), ttTimeless(reply); got != want {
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

func TestHandlerDNSKeepsBackTheDisabledFamily(test *testing.T) {
	for _, scenario := range []struct {
		name     string
		opts     Options
		network  string
		ask      dnsmessage.Type
		upstream bool
	}{
		{name: "A without IPv4", opts: Options{NoIPv4: true}, network: "udp", ask: dnsmessage.TypeA},
		{name: "AAAA without IPv6", opts: Options{NoIPv6: true}, network: "udp", ask: dnsmessage.TypeAAAA},
		{name: "AAAA without IPv6 over TCP", opts: Options{NoIPv6: true}, network: "tcp", ask: dnsmessage.TypeAAAA},
		{name: "A without IPv6", opts: Options{NoIPv6: true}, network: "udp", ask: dnsmessage.TypeA, upstream: true},
		{name: "AAAA without IPv4", opts: Options{NoIPv4: true}, network: "udp", ask: dnsmessage.TypeAAAA, upstream: true},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			query, reply := ttDNSMessages(0x5151, scenario.ask)
			server := &ttDNSServer{reply: reply}
			opts := scenario.opts
			opts.Dialer = server
			got := ttAsk(test, Handler(opts), scenario.network, ttClientAddr, query)
			var parsed dnsmessage.Message
			if err := parsed.Unpack(got); err != nil {
				test.Fatalf("reply %x does not parse: %v", got, err)
			}
			if parsed.ID != 0x5151 || parsed.RCode != dnsmessage.RCodeSuccess {
				test.Fatalf("reply header %+v, want ID 0x5151 and NOERROR", parsed.Header)
			}
			want := 0
			if scenario.upstream {
				want = 1
			}
			if len(parsed.Answers) != want || server.dials.Load() != int32(want) {
				test.Fatalf("got %d answers after %d dials, want %d of each: the upstream is asked for the enabled family only", len(parsed.Answers), server.dials.Load(), want)
			}
		})
	}
}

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
			opts := scenario.opts
			opts.Dialer = netflow.DialFunc(func(context.Context, string, string) (net.Conn, error) {
				dials.Add(1)
				return nil, errors.ErrUnsupported
			})
			flow := ttNewFlow(scenario.network, scenario.target)
			flow.refuse = true
			Handler(opts).ServeFlow(context.Background(), flow.typed())
			if !flow.rejected.Load() {
				test.Fatal("the flow was neither served nor rejected")
			}
			if refused := dials.Load() == 0; refused != scenario.refused && scenario.network == "tcp" {
				test.Fatalf("dialed %d times, want refused = %v", dials.Load(), scenario.refused)
			}
		})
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

func TestServeCallsUpThenRelaysFlowsThroughHandlerUntilCtxEnds(test *testing.T) {
	device := ttNewDevice()
	opened := &tun.Device{Device: device, Interface: "tt9"}
	var ups []*tun.Device
	var early bool
	calls := make(chan ttDial, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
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
			Dialer:       ttRecordingDialer(calls),
			ListenConfig: ttRecordingListenConfig(calls),
		})
	}()
	ttWithin(test, device.read, "the first read of the device")
	device.inbound <- ttUDPPacket(ttClientAddr, netip.MustParseAddrPort("192.0.2.1:443"), ttDNSQuery())
	if got, want := ttWithin(test, calls, "the listen of the flow"), (ttDial{network: "udp4", address: ":0", client: ttClientAddr.String()}); got != want {
		test.Fatalf("served %+v, want %+v", got, want)
	}
	cancel()
	ttWithin(test, done, "the return of Serve")
	if len(ups) != 1 || ups[0] != opened || early {
		test.Fatalf("Up got %v, read before Up = %v; want the opened device once, before the first read", ups, early)
	}
	if !device.isClosed() {
		test.Fatal("the device is open after Serve returned, want it closed")
	}
}

func TestServeEndsWhenDeviceFails(test *testing.T) {
	device := ttNewDevice()
	device.readErr = errors.New("tt device gone")
	done := make(chan error, 1)
	go func() {
		done <- Serve(context.Background(), Options{Config: ttConfig, Open: func(context.Context, tun.Config) (*tun.Device, error) { return &tun.Device{Device: device}, nil }})
	}()
	if err := ttWithin(test, done, "the return of Serve"); err == nil {
		test.Fatal("Serve = nil after the device failed, want an error")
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
	got := dnsDial(Options{Dialer: netflow.DialFunc(dial), DNS: options})
	for _, address := range []string{"192.168.1.1:53", "8.8.8.8:53", "dns.example:53"} {
		got(context.Background(), "tcp", address)
	}
	if !reflect.DeepEqual(direct, []string{"192.168.1.1:53"}) || !reflect.DeepEqual(through, []string{"8.8.8.8:53", "dns.example:53"}) {
		test.Fatalf("direct %q, through the way %q", direct, through)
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

// ttWithin receives from ch, failing the test when nothing comes within ttWait.
func ttWithin[T any](test *testing.T, ch <-chan T, what string) T {
	test.Helper()
	select {
	case got := <-ch:
		return got
	case <-time.After(ttWait):
		test.Fatalf("%s did not come within %v", what, ttWait)
		var zero T
		return zero
	}
}

// ttServeFlow serves flow with handler until cancel or the end of the test; done is closed once ServeFlow returns.
func ttServeFlow(test *testing.T, handler netflow.Handler, flow *ttFlow) (cancel context.CancelFunc, done <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan struct{})
	go func() {
		defer close(served)
		handler.ServeFlow(ctx, flow.typed())
	}()
	test.Cleanup(func() {
		cancel()
		select {
		case <-served:
		case <-time.After(ttWait):
			test.Errorf("the flow of %v still served %v after its ctx ended", flow.client, ttWait)
		}
	})
	return cancel, served
}

// ttAsk sends query in a DNS flow over network from client through handler, and returns the reply.
func ttAsk(test *testing.T, handler netflow.Handler, network string, client netip.AddrPort, query []byte) []byte {
	test.Helper()
	flow := ttNewFlow(network, "192.0.2.1:53")
	flow.client = client
	if network == "udp" {
		flow.query, flow.replies = query, make(chan []byte, 1)
		ttServeFlow(test, handler, flow)
		return ttWithin(test, flow.replies, "the DNS reply")
	}
	far, conn := net.Pipe()
	flow.conn = conn
	ttServeFlow(test, handler, flow)
	test.Cleanup(func() { far.Close() })
	far.SetDeadline(time.Now().Add(ttWait))
	if _, err := far.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(query))), query...)); err != nil {
		test.Fatal(err)
	}
	var size [2]byte
	if _, err := io.ReadFull(far, size[:]); err != nil {
		test.Fatalf("no reply over TCP: %v", err)
	}
	reply := make([]byte, binary.BigEndian.Uint16(size[:]))
	if _, err := io.ReadFull(far, reply); err != nil {
		test.Fatal(err)
	}
	return reply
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

// ttDNSMessages are a query for example.com of qtype under id, and the reply answering it with one record of TTL 300.
func ttDNSMessages(id uint16, qtype dnsmessage.Type) (query, reply []byte) {
	question := dnsmessage.Question{Name: dnsmessage.MustNewName("example.com."), Type: qtype, Class: dnsmessage.ClassINET}
	answer := dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: question.Name, Type: qtype, Class: dnsmessage.ClassINET, TTL: 300}}
	if qtype == dnsmessage.TypeAAAA {
		answer.Body = &dnsmessage.AAAAResource{AAAA: netip.MustParseAddr("2001:db8::80").As16()}
	} else {
		answer.Body = &dnsmessage.AResource{A: [4]byte{192, 0, 2, 80}}
	}
	query, err := (&dnsmessage.Message{Header: dnsmessage.Header{ID: id, RecursionDesired: true}, Questions: []dnsmessage.Question{question}}).Pack()
	if err != nil {
		panic(err)
	}
	reply, err = (&dnsmessage.Message{
		Header:    dnsmessage.Header{ID: id, Response: true, RecursionDesired: true, RecursionAvailable: true},
		Questions: []dnsmessage.Question{question},
		Answers:   []dnsmessage.Resource{answer},
	}).Pack()
	if err != nil {
		panic(err)
	}
	return query, reply
}

// ttDNSQuery is a well-formed DNS query for example.com A, which the DNS handler asks upstream; one that does not parse it answers itself.
func ttDNSQuery() []byte {
	query, _ := ttDNSMessages(0x4242, dnsmessage.TypeA)
	return query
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

// ttRecordingDialer sends each dial, with the captured flow's client, to its channel unless full, and fails it.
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
	_, err := ttRecordingDialer(listens).DialContext(ctx, network, address)
	return nil, err
}

// ttClient is the captured flow's client in ctx, or empty.
func ttClient(ctx context.Context) string {
	if client := netflow.ClientAddr(ctx); client != nil {
		return client.String()
	}
	return ""
}

// ttFlow is a captured flow recording its answer. Accept fails when refuse; else it sends to accepted, if any, and returns conn,
// or without conn a pipe for tcp, and for udp a session sending query to the target once and handing each datagram sent back to replies.
type ttFlow struct {
	network        string
	target, client netip.AddrPort
	refuse         bool
	conn           net.Conn
	query          []byte
	replies        chan []byte
	accepted       chan net.Conn
	rejected       atomic.Bool
}

func ttNewFlow(network, target string) *ttFlow {
	return &ttFlow{network: network, target: netip.MustParseAddrPort(target), client: ttClientAddr, query: ttDNSQuery()}
}

func (flow *ttFlow) accept() (net.Conn, error) {
	if flow.refuse {
		return nil, errors.ErrUnsupported
	}
	conn := flow.conn
	switch {
	case conn != nil:
	case flow.network == "tcp":
		conn, _ = net.Pipe()
	default:
		conn = &ttSessionConn{flow: flow, closed: make(chan struct{})}
	}
	select {
	case flow.accepted <- conn:
	default:
	}
	return conn, nil
}

// typed is the flow as the TCPFlow or UDPFlow of its network, which the handlers take a flow as.
func (flow *ttFlow) typed() netflow.Flow {
	return capture.NewFlow(flow.network, flow.target, flow.client, flow.accept, capture.Refuse{Reject: func() { flow.rejected.Store(true) }}).Served()
}

// ttSessionConn is the UDP session of a ttFlow: it reads the flow's query once, then blocks until closed.
type ttSessionConn struct {
	net.Conn
	flow      *ttFlow
	sent      atomic.Bool
	closed    chan struct{}
	closeOnce sync.Once
}

func (conn *ttSessionConn) ReadFrom(b []byte) (int, net.Addr, error) {
	if !conn.sent.Swap(true) {
		return copy(b, conn.flow.query), net.UDPAddrFromAddrPort(conn.flow.target), nil
	}
	<-conn.closed
	return 0, nil, net.ErrClosed
}

func (conn *ttSessionConn) WriteTo(b []byte, _ net.Addr) (int, error) {
	if conn.flow.replies == nil {
		return len(b), nil
	}
	select {
	case conn.flow.replies <- bytes.Clone(b):
		return len(b), nil
	case <-conn.closed:
		return 0, net.ErrClosed
	}
}

func (conn *ttSessionConn) Close() error {
	conn.closeOnce.Do(func() { close(conn.closed) })
	return nil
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

func TestCaptureUpdateReconfiguresTheDeviceThenDecidesTheNextFlowsByTheNewRules(test *testing.T) {
	device := ttNewDevice()
	opened := &tun.Device{Device: device, Interface: "tt9"}
	captured, passed := make(ttRecordingListenConfig, 1), make(ttRecordingListenConfig, 1)
	var reconfigured []tun.Config
	reconfigureErr := errors.New("tt: the helper refused")
	fail := false
	started := make(chan *Capture, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, Options{
			Config: ttConfig,
			Rules:  ttRules(test, "pass->192.0.2.0/24", "udp"),
			Open:   func(context.Context, tun.Config) (*tun.Device, error) { return opened, nil },
			Reconfigure: func(_ context.Context, dev *tun.Device, cfg tun.Config) ([]string, error) {
				if dev != opened {
					test.Errorf("Reconfigure got device %v, want the opened one", dev)
				}
				reconfigured = append(reconfigured, cfg)
				if fail {
					return nil, reconfigureErr
				}
				return []string{"tt: no IPv6"}, nil
			},
			Started:      func(c *Capture) { started <- c },
			Direct:       DirectHandler(ttRecordingDialer(passed), passed),
			Dialer:       ttRecordingDialer(captured),
			ListenConfig: captured,
		})
	}()
	c := ttWithin(test, started, "the capture to start")
	if c.Device() != opened {
		test.Fatalf("Capture.Device() = %v, want the opened device", c.Device())
	}
	ttWithin(test, device.read, "the first read of the device")
	target := netip.MustParseAddrPort("192.0.2.1:443")
	send := func(client netip.AddrPort) {
		device.inbound <- ttUDPPacket(client, target, []byte("tt"))
	}
	send(ttClientAddr)
	if got := ttWithin(test, passed, "the flow the rules let through"); got.client != ttClientAddr.String() {
		test.Fatalf("passed %+v, want the flow from %s", got, ttClientAddr)
	}

	// A failed reconfiguration keeps the rules.
	fail = true
	cfg := ttConfig
	cfg.Routes = []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	if _, err := c.Update(ctx, cfg, ttRules(test, "udp"), nil); !errors.Is(err, reconfigureErr) {
		test.Fatalf("Update = %v, want %v", err, reconfigureErr)
	}
	send(netip.MustParseAddrPort("198.18.0.2:50001"))
	ttWithin(test, passed, "the flow the kept rules let through")

	// Rules that do not check fail before the device is touched.
	if _, err := c.Update(ctx, cfg, ttRules(test, "pass->@nowhere"), nil); err == nil || len(reconfigured) != 1 {
		test.Fatalf("Update with a missing set = %v after %d reconfigurations, want an error and none", err, len(reconfigured)-1)
	}

	fail = false
	warnings, err := c.Update(ctx, cfg, ttRules(test, "udp"), nil)
	if err != nil || !slices.Equal(warnings, []string{"tt: no IPv6"}) {
		test.Fatalf("Update = %v, %v; want the warnings of Reconfigure", warnings, err)
	}
	if len(reconfigured) != 2 || !reflect.DeepEqual(reconfigured[1], cfg) {
		test.Fatalf("reconfigured %+v, want the second with %+v", reconfigured, cfg)
	}
	send(netip.MustParseAddrPort("198.18.0.2:50002"))
	if got := ttWithin(test, captured, "the flow the new rules capture"); got.client != "198.18.0.2:50002" {
		test.Fatalf("captured %+v, want the flow from 198.18.0.2:50002", got)
	}
	select {
	case got := <-passed:
		test.Fatalf("passed %+v after the update, want it captured", got)
	default:
	}
	cancel()
	ttWithin(test, done, "the return of Serve")
}

func TestHandlerAsksTheDNSServersInTurnOverTLS(test *testing.T) {
	query, reply := ttDNSMessages(0x2468, dnsmessage.TypeA)
	certificate, roots := ttCertificate(test, "dns.test")
	for _, scenario := range []struct {
		name       string
		serverName string
		answered   bool
	}{
		{name: "verified", serverName: "dns.test", answered: true},
		{name: "certificate of another name", serverName: "other.test"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			var mu sync.Mutex
			var dialed []string
			upstream := &ttDNSServer{reply: reply}
			// Over loopback rather than a pipe, whose writes wait for their reader as no TCP conn does.
			listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{certificate}})
			if err != nil {
				test.Fatal(err)
			}
			test.Cleanup(func() { listener.Close() })
			go func() {
				for {
					conn, err := listener.Accept()
					if err != nil {
						return
					}
					go upstream.serve(conn)
				}
			}()
			dialer := netflow.DialFunc(func(ctx context.Context, network, address string) (net.Conn, error) {
				mu.Lock()
				dialed = append(dialed, network+" "+address)
				mu.Unlock()
				if address != "192.0.2.53:853" {
					return nil, errors.New("tt unreachable")
				}
				var direct net.Dialer
				return direct.DialContext(ctx, network, listener.Addr().String())
			})
			handler := Handler(Options{Dialer: dialer, DNS: DNS{
				Servers: []DNSServer{{Address: "192.0.2.52:53"}, {Address: "192.0.2.53:853", Protocol: DNSOverTLS, ServerName: scenario.serverName}},
				TLS:     &tls.Config{RootCAs: roots},
			}})
			got := ttAsk(test, handler, "udp", ttClientAddr, query)
			if scenario.answered != bytes.Equal(got, reply) {
				test.Fatalf("reply %x, answered by the TLS server %v, want %v", got, !scenario.answered, scenario.answered)
			}
			if !scenario.answered && dnsmessage.RCode(got[3]&0x0f) != dnsmessage.RCodeServerFailure {
				test.Fatalf("reply %x, want SERVFAIL once the TLS server failed its verification", got)
			}
			mu.Lock()
			defer mu.Unlock()
			// The first server fails to be dialed, and the query goes on to the second, over TLS.
			if len(dialed) < 2 || dialed[0] != "tcp 192.0.2.52:53" || dialed[1] != "tcp 192.0.2.53:853" {
				test.Fatalf("dialed %q, want the plain server and then the TLS one", dialed)
			}
			if frames := upstream.frames.Load(); (frames != 0) != scenario.answered {
				test.Fatalf("the TLS server read %d queries, want them only over a verified connection", frames)
			}
		})
	}
}

func TestDNSServerUpstreamNamesEachServerApart(test *testing.T) {
	for _, scenario := range []struct {
		server DNSServer
		want   string
	}{
		{DNSServer{Address: "1.1.1.1:53"}, "1.1.1.1:53"},
		{DNSServer{Address: "1.1.1.1:53", Protocol: DNSOverTCP}, "1.1.1.1:53"},
		{DNSServer{Address: "1.1.1.1:53", Protocol: DNSOverUDP}, "udp://1.1.1.1:53"},
		{DNSServer{Address: "1.1.1.1:853", Protocol: DNSOverTLS}, "tls://1.1.1.1:853"},
		{DNSServer{Address: "1.1.1.1:853", Protocol: DNSOverTLS, ServerName: "one.one.one.one"}, "tls://1.1.1.1:853?sni=one.one.one.one"},
	} {
		if got := scenario.server.upstream(); got != scenario.want {
			test.Errorf("%+v named %q, want %q", scenario.server, got, scenario.want)
		}
	}
}

// ttCertificate is a self-signed certificate for name and the pool that trusts it.
func ttCertificate(test *testing.T, name string) (tls.Certificate, *x509.CertPool) {
	test.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		test.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: name},
		DNSNames:              []string{name},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		test.Fatal(err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		test.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(parsed)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: parsed}, roots
}

func TestHandlerAsksUDPServersAndTruncatedRepliesAgainOverTCP(test *testing.T) {
	query, reply := ttDNSMessages(0x1357, dnsmessage.TypeA)
	truncated := bytes.Clone(reply[:12])
	truncated[2] |= 0x02
	binary.BigEndian.PutUint16(truncated[6:], 0)
	for _, scenario := range []struct {
		name string
		// truncate has the UDP server answer truncated, for the query to be asked again over TCP.
		truncate bool
		// listen gives DNS a ListenConfig; without it the UDP server is dialled with network udp.
		listen bool
	}{
		{name: "from a socket", listen: true},
		{name: "dialled"},
		{name: "truncated", truncate: true, listen: true},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			packet, err := net.ListenPacket("udp4", "127.0.0.1:0")
			if err != nil {
				test.Fatal(err)
			}
			test.Cleanup(func() { packet.Close() })
			var datagrams atomic.Int32
			go func() {
				buf := make([]byte, 4096)
				for {
					n, from, err := packet.ReadFrom(buf)
					if err != nil {
						return
					}
					datagrams.Add(1)
					answer := bytes.Clone(reply)
					if scenario.truncate {
						answer = bytes.Clone(truncated)
					}
					copy(answer, buf[:min(n, 2)])
					packet.WriteTo(answer, from)
				}
			}()
			address := packet.LocalAddr().String()
			// The same port over TCP answers in full.
			stream, err := net.Listen("tcp4", address)
			if err != nil {
				test.Fatal(err)
			}
			test.Cleanup(func() { stream.Close() })
			tcpServer := &ttDNSServer{reply: reply}
			go func() {
				for {
					conn, err := stream.Accept()
					if err != nil {
						return
					}
					go tcpServer.serve(conn)
				}
			}()
			var mu sync.Mutex
			var dialed []string
			dialer := netflow.DialFunc(func(ctx context.Context, network, address string) (net.Conn, error) {
				mu.Lock()
				dialed = append(dialed, network)
				mu.Unlock()
				var direct net.Dialer
				return direct.DialContext(ctx, network, address)
			})
			options := DNS{Servers: []DNSServer{{Address: address, Protocol: DNSOverUDP}}, Dialer: dialer}
			if scenario.listen {
				options.ListenConfig = netflow.ListenPacketFunc(func(_ context.Context, network, address string) (net.PacketConn, error) {
					return net.ListenPacket(network, address)
				})
			}
			// Options.Dialer is the rule's; DNS.Dialer takes its place for the queries.
			handler := Handler(Options{Dialer: ttRecordingDialer(nil), DNS: options})
			if got := ttAsk(test, handler, "udp", ttClientAddr, query); !bytes.Equal(got, reply) {
				test.Fatalf("reply %x, want the full answer %x", got, reply)
			}
			if datagrams.Load() != 1 {
				test.Fatalf("the UDP server read %d datagrams, want the query once", datagrams.Load())
			}
			mu.Lock()
			defer mu.Unlock()
			var want []string
			if !scenario.listen {
				want = append(want, "udp")
			}
			if scenario.truncate {
				want = append(want, "tcp")
			}
			if asked := tcpServer.frames.Load() == 1; !slices.Equal(dialed, want) || asked != scenario.truncate {
				test.Fatalf("dialed %q and asked over TCP %d times, want %q", dialed, tcpServer.frames.Load(), want)
			}
		})
	}
}

// TestHandlerSniffsTheDomainOfTCPForTheDialer hands the dialer the Host an HTTP client sends, with SniffDomains alone.
func TestHandlerSniffsTheDomainOfTCPForTheDialer(test *testing.T) {
	for _, sniffs := range []bool{false, true} {
		test.Run(fmt.Sprint("sniff=", sniffs), func(test *testing.T) {
			domains := make(chan string, 1)
			dialer := netflow.DialFunc(func(ctx context.Context, network, address string) (net.Conn, error) {
				domains <- netflow.Domain(ctx)
				return nil, errors.New("not dialed")
			})
			flow := ttNewFlow("tcp", "192.0.2.1:80")
			client, server := net.Pipe()
			flow.conn = server
			go io.WriteString(client, "GET / HTTP/1.1\r\nHost: www.example.com\r\n\r\n")
			test.Cleanup(func() { client.Close() })
			ttServeFlow(test, Handler(Options{Dialer: dialer, SniffDomains: sniffs}), flow)
			want := ""
			if sniffs {
				want = "www.example.com"
			}
			if got := ttWithin(test, domains, "a dial"); got != want {
				test.Fatalf("the dial's ctx carries the domain %q, want %q", got, want)
			}
		})
	}
}
