package tunproxy

import (
	"bytes"
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
)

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
		{name: "dns server", network: "udp", target: "192.0.2.1:53", opts: Options{DNS: DNS{Servers: []dns.Upstream{{Network: "tcp", Address: "192.0.2.53:5353"}}}}, want: ttDial{network: "tcp", address: "192.0.2.53:5353"}},
		{name: "dns over udp per destination", network: "udp", target: "192.0.2.1:53", opts: Options{DNS: DNS{UDP: true}}, want: ttDial{network: "udp", address: "192.0.2.1:53"}},
		{name: "dns over udp full cone", network: "udp", target: "192.0.2.1:53", opts: Options{DNS: DNS{UDP: true}}, listen: true, want: ttDial{network: "udp4", address: ":0"}},
		{name: "dns over udp of a server over tcp", network: "udp", target: "192.0.2.1:53", opts: Options{DNS: DNS{UDP: true, Servers: []dns.Upstream{{Network: "tcp", Address: "192.0.2.53:5353"}}}}, want: ttDial{network: "tcp", address: "192.0.2.53:5353"}},
		{name: "dns passed per destination", network: "udp", target: "192.0.2.1:53", opts: Options{DNS: DNS{Pass: true}}, want: ttDial{network: "udp", address: "192.0.2.1:53"}},
		{name: "dns passed full cone", network: "udp", target: "192.0.2.1:53", opts: Options{DNS: DNS{Pass: true}}, listen: true, want: ttDial{network: "udp4", address: ":0"}},
		{name: "dns over tcp passed", network: "tcp", target: "192.0.2.1:53", opts: Options{DNS: DNS{Pass: true}}, want: ttDial{network: "tcp", address: "192.0.2.1:53"}},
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

func TestHandlerOpensTheSocketOfATunnelSessionWithTunnelUDP(test *testing.T) {
	tunnel := []byte("tunnel datagram")
	isTunnel := func(b []byte, _ net.Addr) bool { return bytes.Equal(b, tunnel) }
	for _, scenario := range []struct {
		name   string
		query  []byte
		tunnel func([]byte, net.Addr) bool
		// diverted is whether TunnelUDP opens the socket, rather than ListenConfig.
		diverted bool
	}{
		{name: "a tunnel datagram", query: tunnel, tunnel: isTunnel, diverted: true},
		{name: "another datagram", query: []byte("plain"), tunnel: isTunnel},
		{name: "without Tunnel", query: tunnel},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			listened, diverted := make(ttRecordingListenConfig, 1), make(ttRecordingListenConfig, 1)
			opts := Options{Dialer: ttRecordingDialer(nil), ListenConfig: listened, TunnelUDP: diverted, Tunnel: scenario.tunnel}
			flow := ttNewFlow("udp", "192.0.2.1:443")
			flow.query = scenario.query
			ttServeFlow(test, Handler(opts), flow)
			want, other := listened, diverted
			if scenario.diverted {
				want, other = diverted, listened
			}
			if got := ttWithin(test, want, "the listen of the session"); got.network != "udp4" {
				test.Fatalf("listened %+v, want udp4", got)
			}
			select {
			case got := <-other:
				test.Fatalf("the other listen config opened %+v too", got)
			default:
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
		// The family is refused whatever the DNS mode, but the flows to port 53, which DNS in pass mode serves as any
		// other port.
		{"IPv6 TCP without IPv6, DNS passed", Options{NoIPv6: true, DNS: DNS{Pass: true}}, "tcp", "[2001::1]:443", true},
		{"IPv6 TCP to port 53 without IPv6, DNS passed", Options{NoIPv6: true, DNS: DNS{Pass: true}}, "tcp", "[2001::1]:53", false},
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
