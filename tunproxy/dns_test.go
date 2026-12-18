package tunproxy

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/netip"
	"reflect"
	"sync"
	"testing"

	"github.com/wzshiming/jumpway/internal/testutil"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
	"golang.org/x/net/dns/dnsmessage"
)

func TestHandlerAnswersRepeatedDNSQueryFromCache(test *testing.T) {
	query, reply := testutil.DNSMessages(0x1234, dnsmessage.TypeA)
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
			query, reply := testutil.DNSMessages(0x5151, scenario.ask)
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
	got := newDNSDialer(Options{Dialer: netflow.DialFunc(dial), DNS: options}).DialContext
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

func TestAddressedOverUDPAsksTheAddressedServerOverUDP(test *testing.T) {
	query, reply := testutil.DNSMessages(9, dnsmessage.TypeA)
	nxdomain := bytes.Clone(reply)
	nxdomain[3] = nxdomain[3]&0xf0 | byte(dnsmessage.RCodeNameError)
	direct := func(server netip.AddrPort) bool { return server.Addr().IsPrivate() }
	for _, scenario := range []struct {
		name      string
		server    string
		upstreams []string
		fallback  bool
		wantAsks  []string
	}{
		{name: "the addressed server", server: "192.0.2.1:53", upstreams: []string{"192.0.2.1:53"}, wantAsks: []string{"udp://192.0.2.1:53"}},
		{name: "an IPv6 addressed server", server: "[2001:db8::1]:53", upstreams: []string{"[2001:db8::1]:53"}, wantAsks: []string{"udp://[2001:db8::1]:53"}},
		{name: "the servers given", server: "192.0.2.1:53", upstreams: []string{"tls://1.1.1.1:853", "8.8.8.8:53"}, wantAsks: []string{"tls://1.1.1.1:853", "8.8.8.8:53"}},
		// The server a query goes on to with directFallback is the addressed one, asked over UDP as well.
		{name: "the direct server after the servers given", server: "192.168.1.1:53", upstreams: []string{"8.8.8.8:53"}, fallback: true, wantAsks: []string{"8.8.8.8:53", "udp://192.168.1.1:53"}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			var asks []string
			next := dns.ResolverFunc(func(_ context.Context, q *dns.Query) ([]byte, error) {
				asks = append(asks, q.Upstreams...)
				if q.Upstreams[0] == "8.8.8.8:53" {
					return nxdomain, nil
				}
				return reply, nil
			})
			resolver := addressedOverUDP(next)
			if scenario.fallback {
				resolver = directFallback(direct)(resolver)
			}
			q := &dns.Query{Message: query, Server: scenario.server, Upstreams: scenario.upstreams}
			if _, err := resolver.Resolve(context.Background(), q); err != nil {
				test.Fatal(err)
			}
			if !reflect.DeepEqual(asks, scenario.wantAsks) {
				test.Fatalf("asked %q, want %q", asks, scenario.wantAsks)
			}
			if !reflect.DeepEqual(q.Upstreams, scenario.upstreams) {
				test.Fatalf("the query's Upstreams changed to %q", q.Upstreams)
			}
		})
	}
}

func TestHandlerAsksTheDNSServersInTurnOverTLS(test *testing.T) {
	query, reply := testutil.DNSMessages(0x2468, dnsmessage.TypeA)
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
				Servers: []dns.Upstream{{Network: "tcp", Address: "192.0.2.52:53"}, {Network: "tcp", Address: "192.0.2.53:853", TLS: true, ServerName: scenario.serverName}},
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
