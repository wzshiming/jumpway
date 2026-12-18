package fakeip

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
	"github.com/wzshiming/netflow/rule"
	"golang.org/x/net/dns/dnsmessage"
)

var (
	range4 = netip.MustParsePrefix("198.19.0.0/16")
	range6 = netip.MustParsePrefix("fd00:6a77:7761:1::/64")
)

func newPool(t *testing.T, ranges []netip.Prefix, filter ...string) *Pool {
	t.Helper()
	p, err := New(ranges, filter)
	if err != nil {
		t.Fatalf("New(%v) = %v", ranges, err)
	}
	return p
}

// query packs a query of one question of name and typ.
func query(t *testing.T, name string, typ dnsmessage.Type) []byte {
	t.Helper()
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: 7, RecursionDesired: true})
	b.StartQuestions()
	b.Question(dnsmessage.Question{Name: dnsmessage.MustNewName(name), Type: typ, Class: dnsmessage.ClassINET})
	message, err := b.Finish()
	if err != nil {
		t.Fatal(err)
	}
	return message
}

// upstream is the resolver below the Middleware: it answers each query with the records of answers for its question,
// as dns.Query.Reply makes them, and records the queries.
type upstream struct {
	mu      sync.Mutex
	answers map[dnsmessage.Type][]dnsmessage.ResourceBody
	asked   []dns.Query
}

func (u *upstream) Resolve(ctx context.Context, q *dns.Query) ([]byte, error) {
	u.mu.Lock()
	u.asked = append(u.asked, *q)
	u.mu.Unlock()
	question, ok := q.Question()
	if !ok {
		return nil, errors.New("no question")
	}
	var records []dnsmessage.Resource
	for typ, bodies := range u.answers {
		if typ != question.Type && question.Type != dnsmessage.TypeALL {
			continue
		}
		for _, body := range bodies {
			records = append(records, dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: question.Name, Type: typ, Class: dnsmessage.ClassINET, TTL: 60}, Body: body})
		}
	}
	return q.Reply(dnsmessage.RCodeSuccess, records...)
}

func (u *upstream) queries() []dns.Query {
	u.mu.Lock()
	defer u.mu.Unlock()
	return slices.Clone(u.asked)
}

// ask sends the query of name and typ to r as one to server, and returns the reply parsed.
func ask(t *testing.T, r dns.Resolver, name string, typ dnsmessage.Type) dnsmessage.Message {
	t.Helper()
	reply, err := r.Resolve(context.Background(), &dns.Query{Message: query(t, name, typ), Server: "8.8.8.8:53", Upstreams: []string{"8.8.8.8:53"}})
	if err != nil {
		t.Fatalf("Resolve(%s %v) = %v", name, typ, err)
	}
	var m dnsmessage.Message
	if err := m.Unpack(reply); err != nil {
		t.Fatalf("the reply to %s %v does not parse: %v", name, typ, err)
	}
	return m
}

// answerAddrs are the A and AAAA addresses of the answer of m.
func answerAddrs(m dnsmessage.Message) []netip.Addr {
	var addrs []netip.Addr
	for _, r := range m.Answers {
		switch body := r.Body.(type) {
		case *dnsmessage.AResource:
			addrs = append(addrs, netip.AddrFrom4(body.A))
		case *dnsmessage.AAAAResource:
			addrs = append(addrs, netip.AddrFrom16(body.AAAA))
		}
	}
	return addrs
}

func TestNew(t *testing.T) {
	for _, tc := range []struct {
		ranges []string
		size   int
		err    bool
	}{
		{ranges: []string{"198.19.0.0/16", "fd00::/64"}, size: MaxSize},
		{ranges: []string{"10.0.0.0/8"}, size: MaxSize},
		{ranges: []string{"10.0.0.0/24", "fd00::/64"}, size: 254},
		{ranges: []string{"fd00::/120"}, size: 255},
		{ranges: []string{"10.0.0.0/30"}, size: 2},
		{ranges: []string{"10.0.0.0/31"}, err: true},
		{ranges: []string{"10.0.0.0/24", "10.1.0.0/24"}, err: true},
		{ranges: []string{"::ffff:10.0.0.0/120"}, err: true},
		{err: true},
	} {
		var ranges []netip.Prefix
		for _, text := range tc.ranges {
			ranges = append(ranges, netip.MustParsePrefix(text))
		}
		p, err := New(ranges, nil)
		switch {
		case tc.err && err == nil:
			t.Errorf("New(%v) = nil error, want one", tc.ranges)
		case !tc.err && err != nil:
			t.Errorf("New(%v) = %v", tc.ranges, err)
		case !tc.err && p.size != tc.size:
			t.Errorf("New(%v) holds %d domains, want %d", tc.ranges, p.size, tc.size)
		}
	}
}

func TestMiddlewareAnswersFakeAddresses(t *testing.T) {
	p := newPool(t, []netip.Prefix{range4, range6})
	up := &upstream{}
	r := p.Middleware(up)

	a := ask(t, r, "Example.COM.", dnsmessage.TypeA)
	if a.Header.RCode != dnsmessage.RCodeSuccess || len(a.Answers) != 1 || a.Answers[0].Header.TTL != TTL || a.Answers[0].Header.Name.String() != "Example.COM." {
		t.Fatalf("A reply = %+v, want one record of the name asked with the TTL %d", a, TTL)
	}
	v4 := answerAddrs(a)[0]
	if want := netip.MustParseAddr("198.19.0.1"); v4 != want {
		t.Errorf("A = %s, want %s, the first address given", v4, want)
	}
	v6 := answerAddrs(ask(t, r, "example.com.", dnsmessage.TypeAAAA))[0]
	if want := netip.MustParseAddr("fd00:6a77:7761:1::1"); v6 != want {
		t.Errorf("AAAA = %s, want %s, of the same offset as the A", v6, want)
	}
	other := answerAddrs(ask(t, r, "other.example.", dnsmessage.TypeA))[0]
	if want := netip.MustParseAddr("198.19.0.2"); other != want {
		t.Errorf("A of another domain = %s, want %s", other, want)
	}
	for _, addr := range []netip.Addr{v4, v6, netip.AddrFrom16(v4.As16())} {
		if domain, ok := p.Domain(addr); !ok || domain != "example.com" {
			t.Errorf("Domain(%s) = %q, %v, want example.com", addr, domain, ok)
		}
	}
	if len(up.queries()) != 0 {
		t.Errorf("the servers were asked %v, want nothing", up.queries())
	}
}

func TestMiddlewarePassesOn(t *testing.T) {
	real := netip.MustParseAddr("192.0.2.7")
	p := newPool(t, []netip.Prefix{range4}, "*.lan", "keep.example")
	up := &upstream{answers: map[dnsmessage.Type][]dnsmessage.ResourceBody{
		dnsmessage.TypeA:   {&dnsmessage.AResource{A: real.As4()}},
		dnsmessage.TypeTXT: {&dnsmessage.TXTResource{TXT: []string{"text"}}},
	}}
	r := p.Middleware(up)
	for _, name := range []string{"nas.lan.", "keep.example.", "nas."} {
		if got := answerAddrs(ask(t, r, name, dnsmessage.TypeA)); !slices.Equal(got, []netip.Addr{real}) {
			t.Errorf("A of %s = %v, want the server's %s", name, got, real)
		}
	}
	// No range of IPv6: no address, without asking.
	asked := len(up.queries())
	if m := ask(t, r, "example.com.", dnsmessage.TypeAAAA); m.Header.RCode != dnsmessage.RCodeSuccess || len(m.Answers) != 0 {
		t.Errorf("AAAA without an IPv6 range = %+v, want no record", m)
	}
	if len(up.queries()) != asked {
		t.Errorf("the AAAA query went to the servers")
	}
	// Another type of a fake domain goes on, without the addresses the client would connect to.
	m := ask(t, r, "example.com.", dnsmessage.TypeALL)
	if len(answerAddrs(m)) != 0 || len(m.Answers) != 1 {
		t.Errorf("ANY of a fake domain = %+v, want its TXT record alone", m.Answers)
	}
	if m := ask(t, r, "nas.lan.", dnsmessage.TypeALL); !slices.Equal(answerAddrs(m), []netip.Addr{real}) {
		t.Errorf("ANY of a domain of the filter = %v, want the server's address", answerAddrs(m))
	}
}

func TestMiddlewareAnswersPTR(t *testing.T) {
	p := newPool(t, []netip.Prefix{range4, range6})
	up := &upstream{}
	r := p.Middleware(up)
	ask(t, r, "example.com.", dnsmessage.TypeA)
	for _, name := range []string{"1.0.19.198.in-addr.arpa.", "1.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.1.0.0.0.1.6.7.7.7.7.a.6.0.0.d.f.ip6.arpa."} {
		m := ask(t, r, name, dnsmessage.TypePTR)
		if len(m.Answers) != 1 || m.Answers[0].Body.(*dnsmessage.PTRResource).PTR.String() != "example.com." {
			t.Errorf("PTR %s = %+v, want example.com.", name, m)
		}
	}
	if m := ask(t, r, "9.0.19.198.in-addr.arpa.", dnsmessage.TypePTR); m.Header.RCode != dnsmessage.RCodeNameError {
		t.Errorf("PTR of an address no domain holds = %v, want NXDOMAIN", m.Header.RCode)
	}
	if len(up.queries()) != 0 {
		t.Errorf("the servers were asked %v, want nothing", up.queries())
	}
	ask(t, r, "1.2.0.192.in-addr.arpa.", dnsmessage.TypePTR)
	if len(up.queries()) != 1 {
		t.Errorf("the PTR of another address did not go to the servers")
	}
}

func TestReverseAddr(t *testing.T) {
	for name, want := range map[string]string{
		"4.3.2.1.in-addr.arpa":   "1.2.3.4",
		"04.3.2.1.in-addr.arpa":  "",
		"3.2.1.in-addr.arpa":     "",
		"256.3.2.1.in-addr.arpa": "",
		"b.a.9.8.7.6.5.0.4.0.0.0.3.0.0.0.2.0.0.0.1.0.0.0.0.0.0.0.1.2.3.4.ip6.arpa": "4321:0:1:2:3:4:567:89ab",
		"example.com": "",
	} {
		addr, ok := reverseAddr(name)
		if ok != (want != "") || ok && addr != netip.MustParseAddr(want) {
			t.Errorf("reverseAddr(%q) = %s, %v, want %q", name, addr, ok, want)
		}
	}
}

func TestPoolGivesTheLeastUsedAddressAgain(t *testing.T) {
	p := newPool(t, []netip.Prefix{netip.MustParsePrefix("10.0.0.0/30")})
	r := p.Middleware(&upstream{})
	a := answerAddrs(ask(t, r, "a.example.", dnsmessage.TypeA))[0]
	b := answerAddrs(ask(t, r, "b.example.", dnsmessage.TypeA))[0]
	// a is used since b was given, so b's address goes to c.
	if _, ok := p.Domain(a); !ok {
		t.Fatalf("Domain(%s) found none", a)
	}
	c := answerAddrs(ask(t, r, "c.example.", dnsmessage.TypeA))[0]
	if c != b {
		t.Errorf("c = %s, want %s, the address of b, used the longest ago", c, b)
	}
	if domain, _ := p.Domain(a); domain != "a.example" {
		t.Errorf("Domain(%s) = %q, want a.example", a, domain)
	}
	if domain, _ := p.Domain(b); domain != "c.example" {
		t.Errorf("Domain(%s) = %q, want c.example", b, domain)
	}
	for _, addr := range []string{"10.0.0.0", "10.0.0.3", "10.0.1.1"} {
		if _, ok := p.Domain(netip.MustParseAddr(addr)); ok {
			t.Errorf("Domain(%s) found one, an address the pool does not give", addr)
		}
	}
	if !p.Contains(netip.MustParseAddr("10.0.0.3")) || p.Contains(netip.MustParseAddr("10.0.1.1")) || (*Pool)(nil).Contains(a) {
		t.Errorf("Contains does not tell the range")
	}
}

func TestResolve(t *testing.T) {
	p := newPool(t, []netip.Prefix{range4, range6})
	real6 := netip.MustParseAddr("2001:db8::7")
	up := &upstream{answers: map[dnsmessage.Type][]dnsmessage.ResourceBody{dnsmessage.TypeAAAA: {&dnsmessage.AAAAResource{AAAA: real6.As16()}}}}
	r := p.Middleware(up)
	fake := answerAddrs(ask(t, r, "example.com.", dnsmessage.TypeA))[0]
	addrs, err := p.Resolve(context.Background(), fake)
	// No A record: those of the other family.
	if err != nil || !slices.Equal(addrs, []netip.Addr{real6}) {
		t.Fatalf("Resolve(%s) = %v, %v, want %s", fake, addrs, err, real6)
	}
	queries := up.queries()
	if len(queries) != 2 || queries[0].Server != "8.8.8.8:53" || !slices.Equal(queries[0].Upstreams, []string{"8.8.8.8:53"}) {
		t.Errorf("the servers were asked %+v, want an A then an AAAA query to the server of the client's", queries)
	}
	if _, err := p.Resolve(context.Background(), netip.MustParseAddr("198.19.0.9")); !errors.Is(err, ErrUnknown) {
		t.Errorf("Resolve of an address no domain holds = %v, want ErrUnknown", err)
	}
	up.answers = nil
	if _, err := p.Resolve(context.Background(), fake); err == nil || !strings.Contains(err.Error(), "has no address") {
		t.Errorf("Resolve of a domain without addresses = %v, want it has none", err)
	}
}

// recordingDialer records the addresses it dials, failing those of fail.
type recordingDialer struct {
	mu     sync.Mutex
	dialed []string
	fail   map[string]bool
}

func (d *recordingDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.dialed = append(d.dialed, network+" "+address)
	if d.fail[address] {
		return nil, errors.New("refused")
	}
	client, server := net.Pipe()
	server.Close()
	return client, nil
}

func TestDialers(t *testing.T) {
	p := newPool(t, []netip.Prefix{range4, range6})
	real := []netip.Addr{netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2")}
	up := &upstream{answers: map[dnsmessage.Type][]dnsmessage.ResourceBody{dnsmessage.TypeA: {&dnsmessage.AResource{A: real[0].As4()}, &dnsmessage.AResource{A: real[1].As4()}}}}
	r := p.Middleware(up)
	fake := answerAddrs(ask(t, r, "example.com.", dnsmessage.TypeA))[0]
	fake6 := answerAddrs(ask(t, r, "example.com.", dnsmessage.TypeAAAA))[0]
	pool := func() *Pool { return p }

	d := &recordingDialer{fail: map[string]bool{"192.0.2.1:443": true}}
	for _, dial := range []struct {
		dialer  netflow.Dialer
		network string
		address string
	}{
		{DomainDialer(d, pool), "tcp", netip.AddrPortFrom(fake, 443).String()},
		{DomainDialer(d, pool), "tcp", netip.AddrPortFrom(fake6, 80).String()},
		{DomainDialer(d, pool), "udp", netip.AddrPortFrom(fake, 443).String()},
		{DomainDialer(d, pool), "tcp", "192.0.2.9:80"},
		{DomainDialer(d, pool), "tcp", "example.org:80"},
		{DomainDialer(d, func() *Pool { return nil }), "tcp", netip.AddrPortFrom(fake, 80).String()},
		{RealDialer(d, pool), "tcp", netip.AddrPortFrom(fake, 80).String()},
	} {
		if conn, err := dial.dialer.DialContext(context.Background(), dial.network, dial.address); err != nil {
			t.Errorf("dial %s %s = %v", dial.network, dial.address, err)
		} else {
			conn.Close()
		}
	}
	want := []string{
		"tcp example.com:443",
		"tcp example.com:80",
		"udp 192.0.2.1:443", "udp 192.0.2.2:443",
		"tcp 192.0.2.9:80",
		"tcp example.org:80",
		"tcp " + netip.AddrPortFrom(fake, 80).String(),
		"tcp 192.0.2.1:80",
	}
	if !slices.Equal(d.dialed, want) {
		t.Errorf("dialed %q, want %q", d.dialed, want)
	}
	if _, err := DomainDialer(d, pool).DialContext(context.Background(), "tcp", "198.19.0.200:80"); !errors.Is(err, ErrUnknown) {
		t.Errorf("dial of an address no domain holds = %v, want ErrUnknown", err)
	}
}

// listener opens the one socket of conn.
type listener struct{ conn net.PacketConn }

func (l listener) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	return l.conn, nil
}

func TestPacketListener(t *testing.T) {
	server, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer server.Close()
	serverAddr := server.LocalAddr().(*net.UDPAddr).AddrPort()

	p := newPool(t, []netip.Prefix{range4})
	up := &upstream{answers: map[dnsmessage.Type][]dnsmessage.ResourceBody{dnsmessage.TypeA: {&dnsmessage.AResource{A: serverAddr.Addr().As4()}}}}
	fake := answerAddrs(ask(t, p.Middleware(up), "example.com.", dnsmessage.TypeA))[0]
	target := netip.AddrPortFrom(fake, serverAddr.Port())

	inner, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := PacketListener(listener{inner}, func() *Pool { return p }).ListenPacket(context.Background(), "udp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.(interface {
		WriteToAddrPort([]byte, netip.AddrPort) (int, error)
	}).WriteToAddrPort([]byte("ping"), target); err != nil {
		t.Fatalf("write to %s = %v", target, err)
	}
	buf := make([]byte, 16)
	n, from, err := server.ReadFrom(buf)
	if err != nil || string(buf[:n]) != "ping" {
		t.Fatalf("the server read %q, %v", buf[:n], err)
	}
	server.WriteTo([]byte("pong"), from)
	n, source, err := conn.ReadFrom(buf)
	if err != nil || string(buf[:n]) != "pong" || source.String() != target.String() {
		t.Errorf("read %q from %v, %v, want pong from %s", buf[:n], source, err, target)
	}
	if _, err := conn.WriteTo([]byte("x"), net.UDPAddrFromAddrPort(netip.MustParseAddrPort("198.19.0.200:53"))); !errors.Is(err, ErrUnknown) {
		t.Errorf("write to an address no domain holds = %v, want ErrUnknown", err)
	}
}

func TestRules(t *testing.T) {
	parse := func(texts ...string) []rule.Rule {
		var rules []rule.Rule
		for _, text := range texts {
			r, err := rule.Parse(text)
			if err != nil {
				t.Fatal(err)
			}
			rules = append(rules, r)
		}
		return rules
	}
	got := Rules(parse("->198.19.0.0/16", "pass->@reserved,@local", "reject->ads.example,10.0.0.0/8", "pass:udp->123", "tls->*.example.org", "tcp", "udp"))
	want := parse("reject->ads.example", "pass:udp->123", "tls->*.example.org", "tcp", "udp")
	if len(got) != len(want) {
		t.Fatalf("Rules = %v, want %v", got, want)
	}
	for i := range got {
		if got[i].String() != want[i].String() {
			t.Errorf("Rules[%d] = %v, want %v", i, got[i], want[i])
		}
	}
	m := rule.NewMatcher(got, nil)
	if !SniffsProtocol(m) || SniffsProtocol(rule.NewMatcher(parse("tcp"), nil)) {
		t.Errorf("SniffsProtocol does not tell the rules of a protocol")
	}
	t1 := rule.Traffic{Network: rule.TCP, Dst: netip.MustParseAddrPort("198.19.0.1:443"), Domain: "ads.example"}
	if r, ok := m.First(t1); !ok || r.Action != rule.Reject {
		t.Errorf("the flow to ads.example is decided by %v, %v, want the reject rule", r, ok)
	}
	t1.Domain = "www.example.org"
	t1.Protocol = rule.TLS
	if r, ok := m.First(t1); !ok || r.Protocol != rule.TLS {
		t.Errorf("the TLS flow to www.example.org is decided by %v, %v, want the tls rule", r, ok)
	}
}
