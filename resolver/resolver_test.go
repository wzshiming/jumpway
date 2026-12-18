package resolver

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/hosts"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
	"golang.org/x/net/dns/dnsmessage"
)

// zone answers the questions of a test server: the addresses of each domain, without its trailing dot, and the rcode
// of each domain that fails.
type zone struct {
	addrs  map[string][]netip.Addr
	rcodes map[string]dnsmessage.RCode
}

// answer packs the reply of z to query, nil for one that does not parse.
func (z zone) answer(query []byte) []byte {
	var p dnsmessage.Parser
	header, err := p.Start(query)
	if err != nil {
		return nil
	}
	question, err := p.Question()
	if err != nil {
		return nil
	}
	domain := strings.TrimSuffix(question.Name.String(), ".")
	reply := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: header.ID, Response: true, RecursionAvailable: true, RCode: z.rcodes[domain]},
		Questions: []dnsmessage.Question{question},
	}
	addrs, known := z.addrs[domain]
	if _, fails := z.rcodes[domain]; !known && !fails {
		reply.RCode = dnsmessage.RCodeNameError
	}
	for _, addr := range addrs {
		h := dnsmessage.ResourceHeader{Name: question.Name, Class: dnsmessage.ClassINET, TTL: 300}
		switch {
		case addr.Is4() && question.Type == dnsmessage.TypeA:
			h.Type = dnsmessage.TypeA
			reply.Answers = append(reply.Answers, dnsmessage.Resource{Header: h, Body: &dnsmessage.AResource{A: addr.As4()}})
		case addr.Is6() && question.Type == dnsmessage.TypeAAAA:
			h.Type = dnsmessage.TypeAAAA
			reply.Answers = append(reply.Answers, dnsmessage.Resource{Header: h, Body: &dnsmessage.AAAAResource{AAAA: addr.As16()}})
		}
	}
	packed, err := reply.Pack()
	if err != nil {
		return nil
	}
	return packed
}

// server is a DNS server of a zone over TCP, or over UDP, on the loopback, which counts the queries and the conns.
type server struct {
	address string
	queries atomic.Int32
	conns   atomic.Int32
}

// serveTCP serves z over TCP until the test ends.
func serveTCP(t *testing.T, z zone) *server {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	s := &server{address: l.Addr().String()}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			s.conns.Add(1)
			go func() {
				defer conn.Close()
				for {
					var size [2]byte
					if _, err := io.ReadFull(conn, size[:]); err != nil {
						return
					}
					query := make([]byte, binary.BigEndian.Uint16(size[:]))
					if _, err := io.ReadFull(conn, query); err != nil {
						return
					}
					s.queries.Add(1)
					if reply := z.answer(query); reply != nil {
						conn.Write(dns.AppendFrame(nil, reply))
					}
				}
			}()
		}
	}()
	return s
}

// serveUDP serves z over UDP until the test ends.
func serveUDP(t *testing.T, z zone) *server {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	s := &server{address: pc.LocalAddr().String()}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			s.queries.Add(1)
			if reply := z.answer(buf[:n]); reply != nil {
				pc.WriteTo(reply, addr)
			}
		}
	}()
	return s
}

var testZone = zone{
	addrs: map[string][]netip.Addr{
		"example.com":    {netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2")},
		"v4.example.com": {netip.MustParseAddr("192.0.2.4")},
		"empty.example":  nil,
	},
	rcodes: map[string]dnsmessage.RCode{"fail.example": dnsmessage.RCodeServerFailure},
}

// newResolver is a resolver of servers that ends with the test.
func newResolver(t *testing.T, opts Options) *Resolver {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return New(ctx, opts)
}

func tcpServer(s *server) dns.Upstream { return dns.Upstream{Network: "tcp", Address: s.address} }

func TestLookupNetIP(t *testing.T) {
	tcp := serveTCP(t, testZone)
	udp := serveUDP(t, testZone)
	for name, upstream := range map[string]dns.Upstream{
		"tcp": tcpServer(tcp),
		"udp": {Network: "udp", Address: udp.address},
	} {
		t.Run(name, func(t *testing.T) {
			r := newResolver(t, Options{Servers: []dns.Upstream{upstream}})
			addrs, err := r.LookupNetIP(context.Background(), "Example.COM.")
			want := []netip.Addr{netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2"), netip.MustParseAddr("2001:db8::1")}
			if err != nil || !slices.Equal(addrs, want) {
				t.Fatalf("LookupNetIP = %v, %v; want %v, IPv4 first", addrs, err, want)
			}
		})
	}
}

func TestLookupNetIPFailures(t *testing.T) {
	r := newResolver(t, Options{Servers: []dns.Upstream{tcpServer(serveTCP(t, testZone))}})
	for _, test := range []struct {
		host                string
		notFound, temporary bool
	}{
		{host: "missing.example", notFound: true},
		{host: "empty.example", notFound: true},
		{host: "fail.example", temporary: true},
	} {
		t.Run(test.host, func(t *testing.T) {
			addrs, err := r.LookupNetIP(context.Background(), test.host)
			dnsErr, ok := errors.AsType[*net.DNSError](err)
			if !ok || dnsErr.IsNotFound != test.notFound || dnsErr.IsTemporary != test.temporary || dnsErr.Name != test.host {
				t.Fatalf("LookupNetIP = %v, %#v; want a DNSError of %s, not found %v, temporary %v", addrs, err, test.host, test.notFound, test.temporary)
			}
		})
	}
	if _, err := newResolver(t, Options{}).LookupNetIP(context.Background(), "example.com"); !errors.Is(err, ErrNoServers) {
		t.Fatalf("LookupNetIP without servers = %v, want ErrNoServers", err)
	}
}

// TestLookupNetIPOfAnAddress has an IP be its own address, without a query.
func TestLookupNetIPOfAnAddress(t *testing.T) {
	s := serveTCP(t, testZone)
	r := newResolver(t, Options{Servers: []dns.Upstream{tcpServer(s)}})
	for _, host := range []string{"192.0.2.9", "2001:db8::9"} {
		addrs, err := r.LookupNetIP(context.Background(), host)
		if err != nil || !slices.Equal(addrs, []netip.Addr{netip.MustParseAddr(host)}) {
			t.Fatalf("LookupNetIP(%s) = %v, %v", host, addrs, err)
		}
	}
	if n := s.queries.Load(); n != 0 {
		t.Fatalf("the server got %d queries, want none", n)
	}
}

// TestLookupNetIPFailsOver has a server that answers SERVFAIL, or cannot be reached, give way to the next.
func TestLookupNetIPFailsOver(t *testing.T) {
	failing := serveTCP(t, zone{rcodes: map[string]dnsmessage.RCode{"v4.example.com": dnsmessage.RCodeServerFailure}})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := l.Addr().String()
	l.Close()
	good := serveTCP(t, testZone)
	r := newResolver(t, Options{Servers: []dns.Upstream{{Network: "tcp", Address: closed}, tcpServer(failing), tcpServer(good)}})
	addrs, err := r.LookupNetIP(context.Background(), "v4.example.com")
	if err != nil || !slices.Equal(addrs, []netip.Addr{netip.MustParseAddr("192.0.2.4")}) {
		t.Fatalf("LookupNetIP = %v, %v; want the address the last server answers", addrs, err)
	}
}

// TestLookupNetIPKeepsTheSession has the lookups that follow one another share the conn to the server, and the replies
// of the server answer the same questions again; once the session idled, a lookup starts another.
func TestLookupNetIPKeepsTheSession(t *testing.T) {
	s := serveTCP(t, testZone)
	r := newResolver(t, Options{Servers: []dns.Upstream{tcpServer(s)}, Idle: 300 * time.Millisecond})
	lookup := func(host string) {
		t.Helper()
		if _, err := r.LookupNetIP(context.Background(), host); err != nil {
			t.Fatalf("LookupNetIP(%s) = %v", host, err)
		}
	}
	lookup("example.com")
	lookup("v4.example.com")
	lookup("example.com")
	if conns, queries := s.conns.Load(), s.queries.Load(); conns != 1 || queries != 4 {
		t.Fatalf("the server got %d conns and %d queries, want 1 conn and 4 queries, the last lookup answered from the cache", conns, queries)
	}
	first := r.session
	deadline := time.Now().Add(5 * time.Second)
	for !first.ended() {
		if time.Now().After(deadline) {
			t.Fatal("the session did not end once it idled")
		}
		time.Sleep(10 * time.Millisecond)
	}
	lookup("v4.example.com")
	if r.session == first {
		t.Fatal("the lookup after the session ended went on the ended session")
	}
}

func TestLookupNetIPConcurrent(t *testing.T) {
	s := serveTCP(t, testZone)
	r := newResolver(t, Options{Servers: []dns.Upstream{tcpServer(s)}})
	var wg sync.WaitGroup
	errs := make(chan error, 200)
	for i := range 200 {
		wg.Go(func() {
			host := []string{"example.com", "v4.example.com", "missing.example"}[i%3]
			addrs, err := r.LookupNetIP(context.Background(), host)
			if host == "missing.example" {
				if dnsErr, ok := errors.AsType[*net.DNSError](err); !ok || !dnsErr.IsNotFound {
					errs <- fmt.Errorf("LookupNetIP(%s) = %v, want not found", host, err)
				}
				return
			}
			if err != nil || len(addrs) == 0 {
				errs <- fmt.Errorf("LookupNetIP(%s) = %v, %v", host, addrs, err)
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// TestLookupNetIPTimesOut has a lookup fail by the deadline of its ctx when the server does not answer.
func TestLookupNetIPTimesOut(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
		}
	}()
	r := newResolver(t, Options{Servers: []dns.Upstream{{Network: "tcp", Address: l.Addr().String()}}})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err = r.LookupNetIP(ctx, "example.com")
	dnsErr, ok := errors.AsType[*net.DNSError](err)
	if !ok || !dnsErr.IsTimeout || time.Since(started) > 5*time.Second {
		t.Fatalf("LookupNetIP = %v after %v, want a timeout by the deadline", err, time.Since(started))
	}
}

// TestLookupNetIPAfterTheEnd has the lookups of a resolver whose ctx is done fail.
func TestLookupNetIPAfterTheEnd(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := New(ctx, Options{Servers: []dns.Upstream{tcpServer(serveTCP(t, testZone))}})
	if _, err := r.LookupNetIP(context.Background(), "example.com"); err != nil {
		t.Fatal(err)
	}
	cancel()
	if _, err := r.LookupNetIP(context.Background(), "v4.example.com"); !errors.Is(err, context.Canceled) {
		t.Fatalf("LookupNetIP after the end = %v, want context.Canceled", err)
	}
}

// recordingDialer dials as a zero net.Dialer, refusing the addresses of refuse, and records the addresses dialled and
// whether a dial carried a client.
type recordingDialer struct {
	refuse map[string]bool
	mu     sync.Mutex
	dialed []string
	client bool
}

func (d *recordingDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	d.mu.Lock()
	d.dialed = append(d.dialed, network+" "+address)
	d.client = d.client || netflow.ClientAddr(ctx) != nil
	refused := d.refuse[address]
	d.mu.Unlock()
	if refused {
		return nil, fmt.Errorf("refused %s", address)
	}
	var dialer net.Dialer
	return dialer.DialContext(ctx, network, address)
}

func (d *recordingDialer) addresses() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.dialed)
}

// TestUpstreamDialsCarryNoClient has the conns to the servers, which every lookup shares, carry none of the client of
// the lookup that dialled them.
func TestUpstreamDialsCarryNoClient(t *testing.T) {
	s := serveTCP(t, testZone)
	d := &recordingDialer{}
	r := newResolver(t, Options{Servers: []dns.Upstream{tcpServer(s)}, Dialer: d})
	ctx := netflow.WithClientAddr(context.Background(), &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 5555})
	if _, err := r.LookupNetIP(ctx, "example.com"); err != nil {
		t.Fatal(err)
	}
	if got := d.addresses(); !slices.Equal(got, []string{"tcp " + s.address}) || d.client {
		t.Fatalf("the resolver dialled %q, with a client %v; want the server alone, without", got, d.client)
	}
}

func TestDialer(t *testing.T) {
	target, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	go func() {
		for {
			conn, err := target.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(target.Addr().String())
	z := zone{addrs: map[string][]netip.Addr{
		"app.example": {netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("::1")},
		"v6.example":  {netip.MustParseAddr("::1")},
	}}
	r := newResolver(t, Options{Servers: []dns.Upstream{tcpServer(serveTCP(t, z))}})
	for _, test := range []struct {
		name, network, address string
		want                   []string
		wantErr                func(error) bool
	}{
		{
			// The first address fails: the next, of the same family, answers.
			name: "domain", network: "tcp", address: "app.example:" + port,
			want: []string{"tcp 192.0.2.1:" + port, "tcp 127.0.0.1:" + port},
		},
		{
			name: "ip", network: "tcp", address: "127.0.0.1:" + port,
			want: []string{"tcp 127.0.0.1:" + port},
		},
		{
			// [::1] is refused as well, for a machine without IPv6.
			name: "family", network: "tcp6", address: "app.example:" + port,
			want:    []string{"tcp6 [::1]:" + port},
			wantErr: func(err error) bool { return err != nil && strings.Contains(err.Error(), "refused [::1]:"+port) },
		},
		{
			name: "family_without_an_address", network: "tcp4", address: "v6.example:" + port,
			wantErr: func(err error) bool {
				dnsErr, ok := errors.AsType[*net.DNSError](err)
				return ok && dnsErr.IsNotFound
			},
		},
		{
			name: "missing", network: "tcp", address: "missing.example:" + port,
			wantErr: func(err error) bool {
				dnsErr, ok := errors.AsType[*net.DNSError](err)
				return ok && dnsErr.IsNotFound
			},
		},
		{
			name: "other_network", network: "unix", address: "app.example:1",
			want:    []string{"unix app.example:1"},
			wantErr: func(err error) bool { return err != nil },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			d := &recordingDialer{refuse: map[string]bool{"192.0.2.1:" + port: true, "[::1]:" + port: true}}
			conn, err := Dialer(d, r).DialContext(context.Background(), test.network, test.address)
			if conn != nil {
				conn.Close()
			}
			if test.wantErr != nil && !test.wantErr(err) || test.wantErr == nil && err != nil {
				t.Fatalf("DialContext = %v", err)
			}
			if got := d.addresses(); !slices.Equal(got, test.want) {
				t.Fatalf("dialled %q, want %q", got, test.want)
			}
		})
	}
}

func TestQueryAndAddresses(t *testing.T) {
	query, err := NewQuery(7, "example.com", dnsmessage.TypeAAAA)
	if err != nil {
		t.Fatal(err)
	}
	var p dnsmessage.Parser
	header, err := p.Start(query)
	if err != nil || header.ID != 7 || !header.RecursionDesired {
		t.Fatalf("query header = %+v, %v", header, err)
	}
	if q, err := p.Question(); err != nil || q.Name.String() != "example.com." || q.Type != dnsmessage.TypeAAAA {
		t.Fatalf("question = %+v, %v", q, err)
	}
	addrs, rcode, err := Addresses(testZone.answer(query), dnsmessage.TypeAAAA)
	if err != nil || rcode != dnsmessage.RCodeSuccess || !slices.Equal(addrs, []netip.Addr{netip.MustParseAddr("2001:db8::1")}) {
		t.Fatalf("Addresses = %v, %v, %v", addrs, rcode, err)
	}
	failed, _ := NewQuery(8, "fail.example", dnsmessage.TypeA)
	if addrs, rcode, err := Addresses(testZone.answer(failed), dnsmessage.TypeA); err != nil || rcode != dnsmessage.RCodeServerFailure || len(addrs) != 0 {
		t.Fatalf("Addresses of SERVFAIL = %v, %v, %v", addrs, rcode, err)
	}
}

// staticHosts maps one domain to its addresses.
type staticHosts struct {
	domain string
	addrs  []netip.Addr
}

func (h staticHosts) Lookup(domain string) ([]netip.Addr, bool) {
	if domain != h.domain {
		return nil, false
	}
	return h.addrs, true
}

func (h staticHosts) Name(netip.Addr) (string, bool) { return "", false }

// TestLookupNetIPByHosts has the hosts answer the domains they map before the servers, which the others go to.
func TestLookupNetIPByHosts(t *testing.T) {
	s := serveTCP(t, testZone)
	mapped := []netip.Addr{netip.MustParseAddr("10.0.0.2"), netip.MustParseAddr("fd00::2")}
	r := newResolver(t, Options{
		Servers: []dns.Upstream{tcpServer(s)},
		Hosts:   func() hosts.Source { return staticHosts{domain: "nas.lan", addrs: mapped} },
	})
	if addrs, err := r.LookupNetIP(context.Background(), "NAS.lan"); err != nil || !slices.Equal(addrs, mapped) {
		t.Fatalf("LookupNetIP(nas.lan) = %v, %v; want %v", addrs, err, mapped)
	}
	if n := s.queries.Load(); n != 0 {
		t.Fatalf("the server got %d queries of a domain the hosts map, want none", n)
	}
	if addrs, err := r.LookupNetIP(context.Background(), "v4.example.com"); err != nil || !slices.Equal(addrs, []netip.Addr{netip.MustParseAddr("192.0.2.4")}) {
		t.Fatalf("LookupNetIP(v4.example.com) = %v, %v; want the address the server answers", addrs, err)
	}
}
