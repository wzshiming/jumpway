package tunproxy

import (
	"net/netip"
	"testing"

	"github.com/wzshiming/jumpway/hosts"
	"github.com/wzshiming/jumpway/internal/testutil"
	"golang.org/x/net/dns/dnsmessage"
)

// ttHosts maps example.com, the domain of testutil.DNSMessages, to 10.0.0.80 and fd00::80.
func ttHosts() func() hosts.Source {
	table := hosts.New([]hosts.Entry{{Domain: "example.com", Addresses: []netip.Addr{netip.MustParseAddr("10.0.0.80"), netip.MustParseAddr("fd00::80")}}})
	return func() hosts.Source { return table }
}

func TestHandlerAnswersDNSByTheHosts(test *testing.T) {
	pool, _ := ttFakePool(test)
	for _, scenario := range []struct {
		name    string
		opts    Options
		network string
		ask     dnsmessage.Type
		// want is the address of the answer, none for a reply without one.
		want string
	}{
		{name: "A", opts: Options{}, network: "udp", ask: dnsmessage.TypeA, want: "10.0.0.80"},
		{name: "AAAA over TCP", opts: Options{}, network: "tcp", ask: dnsmessage.TypeAAAA, want: "fd00::80"},
		// The hosts come before the fake addresses.
		{name: "A with fake IP", opts: Options{FakeIP: FakeIP{Pool: pool}}, network: "udp", ask: dnsmessage.TypeA, want: "10.0.0.80"},
		// And after the filters of the families.
		{name: "A without IPv4", opts: Options{NoIPv4: true}, network: "udp", ask: dnsmessage.TypeA},
		{name: "AAAA without IPv4", opts: Options{NoIPv4: true}, network: "udp", ask: dnsmessage.TypeAAAA, want: "fd00::80"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			query, reply := testutil.DNSMessages(0x6161, scenario.ask)
			server := &ttDNSServer{reply: reply}
			opts := scenario.opts
			opts.Dialer = server
			opts.DNS.Hosts = ttHosts()
			got := ttAsk(test, Handler(opts), scenario.network, ttClientAddr, query)
			var parsed dnsmessage.Message
			if err := parsed.Unpack(got); err != nil {
				test.Fatalf("reply %x does not parse: %v", got, err)
			}
			if parsed.ID != 0x6161 || parsed.RCode != dnsmessage.RCodeSuccess {
				test.Fatalf("reply header %+v, want ID 0x6161 and NOERROR", parsed.Header)
			}
			var addrs []netip.Addr
			for _, answer := range parsed.Answers {
				switch body := answer.Body.(type) {
				case *dnsmessage.AResource:
					addrs = append(addrs, netip.AddrFrom4(body.A))
				case *dnsmessage.AAAAResource:
					addrs = append(addrs, netip.AddrFrom16(body.AAAA))
				}
			}
			switch {
			case scenario.want == "" && len(addrs) != 0:
				test.Errorf("answered %v, want no address", addrs)
			case scenario.want != "" && (len(addrs) != 1 || addrs[0] != netip.MustParseAddr(scenario.want)):
				test.Errorf("answered %v, want %s of the hosts", addrs, scenario.want)
			}
			if server.dials.Load() != 0 {
				test.Errorf("the server was dialled %d times, want none", server.dials.Load())
			}
		})
	}
}

func TestHandlerAsksTheServersOfADomainTheHostsDoNotMap(test *testing.T) {
	query, reply := testutil.DNSMessages(0x6262, dnsmessage.TypeA)
	server := &ttDNSServer{reply: reply}
	none := func() hosts.Source {
		return hosts.New([]hosts.Entry{{Domain: "other.example", Addresses: []netip.Addr{netip.MustParseAddr("10.0.0.1")}}})
	}
	got := ttAsk(test, Handler(Options{Dialer: server, DNS: DNS{Hosts: none}}), "udp", ttClientAddr, query)
	var parsed dnsmessage.Message
	if err := parsed.Unpack(got); err != nil || len(parsed.Answers) != 1 {
		test.Fatalf("reply %+v, %v, want the server's answer", parsed, err)
	}
	if addr := netip.AddrFrom4(parsed.Answers[0].Body.(*dnsmessage.AResource).A); addr != netip.MustParseAddr("192.0.2.80") || server.dials.Load() != 1 {
		test.Errorf("answered %s after %d dials, want 192.0.2.80 of the server", addr, server.dials.Load())
	}
}
