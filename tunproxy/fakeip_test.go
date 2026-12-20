package tunproxy

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/fakeip"
	"github.com/wzshiming/jumpway/internal/testutil"
	"github.com/wzshiming/netflow/handler/dns"
	"github.com/wzshiming/netflow/rule"
	"golang.org/x/net/dns/dnsmessage"
)

// ttFakePool is a pool of 198.19.0.0/16 whose next resolver answers every query of A with 192.0.2.80, as
// testutil.DNSMessages does, and the address it gave example.com.
func ttFakePool(test *testing.T) (*fakeip.Pool, netip.Addr) {
	test.Helper()
	pool, err := fakeip.New([]netip.Prefix{netip.MustParsePrefix("198.19.0.0/16")}, nil)
	if err != nil {
		test.Fatal(err)
	}
	r := pool.Middleware(dns.ResolverFunc(func(ctx context.Context, q *dns.Query) ([]byte, error) {
		_, reply := testutil.DNSMessages(0, dnsmessage.TypeA)
		return reply, nil
	}))
	reply, err := r.Resolve(context.Background(), &dns.Query{Message: testutil.DNSQuery(), Server: "192.0.2.53:53", Upstreams: []string{"192.0.2.53:53"}})
	if err != nil {
		test.Fatal(err)
	}
	var m dnsmessage.Message
	if err := m.Unpack(reply); err != nil || len(m.Answers) != 1 {
		test.Fatalf("the fake reply %+v, %v, want one address", m, err)
	}
	return pool, netip.AddrFrom4(m.Answers[0].Body.(*dnsmessage.AResource).A)
}

func ttRules(test *testing.T, texts ...string) func() *rule.Matcher {
	var rules []rule.Rule
	for _, text := range texts {
		r, err := rule.Parse(text)
		if err != nil {
			test.Fatal(err)
		}
		rules = append(rules, r)
	}
	m := rule.NewMatcher(fakeip.Rules(rules), nil)
	return func() *rule.Matcher { return m }
}

func TestHandlerServesTheFlowsToFakeAddressesByTheirDomain(test *testing.T) {
	pool, fake := ttFakePool(test)
	for _, scenario := range []struct {
		name, network, target string
		rules                 []string
		// next are the rules of Next, those of the TUN behind a TPROXY capture.
		next   []string
		listen bool
		// via is where the flow goes: through Dialer, through the direct dialer, or nowhere, as it is rejected.
		via  string
		want ttDial
	}{
		{name: "tcp to the domain", network: "tcp", target: netip.AddrPortFrom(fake, 443).String(), via: "way", want: ttDial{network: "tcp", address: "example.com:443"}},
		{name: "tcp of a capture rule", network: "tcp", target: netip.AddrPortFrom(fake, 443).String(), rules: []string{"pass->@reserved", "tcp->example.com"}, via: "way", want: ttDial{network: "tcp", address: "example.com:443"}},
		{name: "tcp let through", network: "tcp", target: netip.AddrPortFrom(fake, 443).String(), rules: []string{"pass->*.com", "tcp"}, via: "direct", want: ttDial{network: "tcp", address: "192.0.2.80:443"}},
		{name: "tcp no rule matches", network: "tcp", target: netip.AddrPortFrom(fake, 80).String(), rules: []string{"tcp->443"}, via: "direct", want: ttDial{network: "tcp", address: "192.0.2.80:80"}},
		{name: "tcp rejected", network: "tcp", target: netip.AddrPortFrom(fake, 443).String(), rules: []string{"reject->example.com", "tcp"}},
		{name: "unknown address", network: "tcp", target: "198.19.0.99:443"},
		{name: "udp per destination", network: "udp", target: netip.AddrPortFrom(fake, 443).String(), via: "way", want: ttDial{network: "udp", address: "192.0.2.80:443"}},
		{name: "udp full cone", network: "udp", target: netip.AddrPortFrom(fake, 443).String(), listen: true, via: "way", want: ttDial{network: "udp4", address: ":0"}},
		{name: "udp let through", network: "udp", target: netip.AddrPortFrom(fake, 443).String(), rules: []string{"pass:udp", "tcp"}, via: "direct", want: ttDial{network: "udp4", address: ":0"}},
		{name: "udp let through to the next capture", network: "udp", target: netip.AddrPortFrom(fake, 19302).String(), rules: []string{"pass:udp<-" + ttClientAddr.Addr().String(), "udp"}, next: []string{"pass->@reserved", "udp"}, listen: true, via: "way", want: ttDial{network: "udp4", address: ":0"}},
		{name: "tcp let through to the next capture", network: "tcp", target: netip.AddrPortFrom(fake, 443).String(), rules: []string{"pass->example.com"}, next: []string{"tcp"}, via: "way", want: ttDial{network: "tcp", address: "example.com:443"}},
		{name: "tcp the next capture rejects", network: "tcp", target: netip.AddrPortFrom(fake, 443).String(), rules: []string{"pass:tcp"}, next: []string{"reject->example.com", "tcp"}},
		{name: "tcp the next capture lets through", network: "tcp", target: netip.AddrPortFrom(fake, 443).String(), rules: []string{"pass:tcp"}, next: []string{"pass->example.com", "tcp"}, via: "direct", want: ttDial{network: "tcp", address: "192.0.2.80:443"}},
		{name: "tcp captured before the next capture", network: "tcp", target: netip.AddrPortFrom(fake, 443).String(), rules: []string{"tcp"}, next: []string{"reject"}, via: "way", want: ttDial{network: "tcp", address: "example.com:443"}},
		{name: "another address", network: "tcp", target: "192.0.2.1:443", rules: []string{"reject->example.com"}, via: "way", want: ttDial{network: "tcp", address: "192.0.2.1:443"}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			way, direct := make(chan ttDial, 1), make(chan ttDial, 1)
			opts := Options{Dialer: ttRecordingDialer(way), FakeIP: FakeIP{Pool: pool, Direct: ttRecordingDialer(direct), DirectListenConfig: ttRecordingListenConfig(direct)}}
			if scenario.rules != nil {
				opts.FakeIP.Rules = ttRules(test, scenario.rules...)
			}
			if scenario.next != nil {
				opts.FakeIP.Next = ttRules(test, scenario.next...)
			}
			if scenario.listen {
				opts.ListenConfig = ttRecordingListenConfig(way)
			}
			flow := ttNewFlow(scenario.network, scenario.target)
			_, done := ttServeFlow(test, Handler(opts), flow)
			want := scenario.want
			want.client = ttClientAddr.String()
			switch scenario.via {
			case "way":
				if got := ttWithin(test, way, "the dial through the way"); got != want {
					test.Fatalf("dialled %+v through the way, want %+v", got, want)
				}
			case "direct":
				if got := ttWithin(test, direct, "the direct dial"); got != want {
					test.Fatalf("dialled %+v directly, want %+v", got, want)
				}
			default:
				ttWithin(test, done, "the end of the rejected flow")
				if !flow.rejected.Load() {
					test.Fatalf("the flow was not rejected")
				}
			}
			if len(way)+len(direct) != 0 {
				test.Fatalf("dialled more: %v, %v", len(way), len(direct))
			}
		})
	}
}

func TestHandlerSniffsTheProtocolOfAFlowToAFakeAddress(test *testing.T) {
	pool, fake := ttFakePool(test)
	way := make(chan ttDial, 1)
	opts := Options{Dialer: ttRecordingDialer(way), FakeIP: FakeIP{Pool: pool, Rules: ttRules(test, "reject:tls", "tcp"), SniffTimeout: 10 * time.Millisecond}}
	// The client sends nothing: its protocol is Unknown once the timeout passes, which the tls rule does not match.
	flow := ttNewFlow("tcp", netip.AddrPortFrom(fake, 443).String())
	ttServeFlow(test, Handler(opts), flow)
	if got, want := ttWithin(test, way, "the dial through the way"), (ttDial{network: "tcp", address: "example.com:443", client: ttClientAddr.String()}); got != want {
		test.Fatalf("dialled %+v, want %+v", got, want)
	}
}

func TestHandlerAnswersDNSWithFakeAddresses(test *testing.T) {
	pool, _ := ttFakePool(test)
	way := make(chan ttDial, 1)
	flow := ttNewFlow("udp", "192.0.2.1:53")
	flow.replies = make(chan []byte, 1)
	query, _ := testutil.DNSMessages(0x4242, dnsmessage.TypeA)
	flow.query = query
	ttServeFlow(test, Handler(Options{Dialer: ttRecordingDialer(way), FakeIP: FakeIP{Pool: pool}}), flow)
	var m dnsmessage.Message
	if err := m.Unpack(ttWithin(test, flow.replies, "the reply")); err != nil || len(m.Answers) != 1 {
		test.Fatalf("the reply %+v, %v, want one record", m, err)
	}
	if addr := netip.AddrFrom4(m.Answers[0].Body.(*dnsmessage.AResource).A); !pool.Contains(addr) || m.Answers[0].Header.TTL != fakeip.TTL {
		test.Errorf("the reply answered %s with the TTL %d, want a fake address with the TTL %d", addr, m.Answers[0].Header.TTL, fakeip.TTL)
	}
	if len(way) != 0 {
		test.Errorf("the query went to a server: %+v", <-way)
	}
}
