package hosts

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wzshiming/netflow/handler/dns"
	"golang.org/x/net/dns/dnsmessage"
)

func addrs(texts ...string) []netip.Addr {
	var list []netip.Addr
	for _, text := range texts {
		list = append(list, netip.MustParseAddr(text))
	}
	return list
}

func TestTableLookup(t *testing.T) {
	table := New([]Entry{
		{Domain: "Example.com.", Addresses: addrs("192.0.2.1", "2001:db8::1")},
		{Domain: "*.example.com", Addresses: addrs("192.0.2.2")},
		{Domain: "*.a.example.com", Addresses: addrs("192.0.2.3")},
		{Domain: "*", Addresses: addrs("192.0.2.9")},
		{Domain: "*.b.example.com", Addresses: addrs("192.0.2.4")},
		{Domain: "example.com", Addresses: addrs("::ffff:192.0.2.5", "192.0.2.1")},
		{Domain: "empty.example", Addresses: nil},
		{Domain: "", Addresses: addrs("192.0.2.6")},
	})
	for domain, want := range map[string][]netip.Addr{
		"example.com":       addrs("192.0.2.1", "2001:db8::1", "192.0.2.5"),
		"www.example.com":   addrs("192.0.2.2"),
		"x.a.example.com":   addrs("192.0.2.3"),
		"x.y.b.example.com": addrs("192.0.2.4"),
		"other.test":        addrs("192.0.2.9"),
	} {
		got, ok := table.Lookup(domain)
		if !ok || !slices.Equal(got, want) {
			t.Errorf("Lookup(%q) = %v, %v, want %v", domain, got, ok, want)
		}
	}
	if got, ok := New(nil).Lookup("example.com"); ok {
		t.Errorf("Lookup of an empty table = %v", got)
	}
	if _, ok := table.Lookup(""); ok {
		t.Error("Lookup(\"\") found an entry")
	}
	if got := table.Len(); got != 5 {
		t.Errorf("Len = %d, want 5", got)
	}
	var none *Table
	if _, ok := none.Lookup("example.com"); ok || none.Len() != 0 {
		t.Error("a nil table maps a domain")
	}
}

func TestTableName(t *testing.T) {
	table := New([]Entry{
		{Domain: "*.example.com", Addresses: addrs("192.0.2.1")},
		{Domain: "b.example", Addresses: addrs("192.0.2.1", "2001:db8::1")},
		{Domain: "a.example", Addresses: addrs("192.0.2.1")},
	})
	for addr, want := range map[string]string{
		"192.0.2.1":        "b.example",
		"::ffff:192.0.2.1": "b.example",
		"2001:db8::1":      "b.example",
		"192.0.2.2":        "",
	} {
		got, ok := table.Name(netip.MustParseAddr(addr))
		if ok != (want != "") || got != want {
			t.Errorf("Name(%s) = %q, %v, want %q", addr, got, ok, want)
		}
	}
}

func TestParse(t *testing.T) {
	text := "\ufeff# The hosts of the system.\n" +
		"127.0.0.1\tlocalhost LocalHost.Localdomain. # a comment\n" +
		"::1 localhost ip6-localhost\n" +
		"fe80::1%lo0 localhost\n" +
		"not-an-address example.com\n" +
		"192.0.2.1\n" +
		"192.0.2.2 *.wild.example\n" +
		"  10.0.0.1   nas   nas.lan  \n" +
		"10.0.0.2 nas" // the last line, without a newline
	table, err := Parse(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	for domain, want := range map[string][]netip.Addr{
		"localhost":             addrs("127.0.0.1", "::1"),
		"localhost.localdomain": addrs("127.0.0.1"),
		"ip6-localhost":         addrs("::1"),
		"nas":                   addrs("10.0.0.1", "10.0.0.2"),
		"nas.lan":               addrs("10.0.0.1"),
	} {
		got, ok := table.Lookup(domain)
		if !ok || !slices.Equal(got, want) {
			t.Errorf("Lookup(%q) = %v, %v, want %v", domain, got, ok, want)
		}
	}
	for _, domain := range []string{"example.com", "x.wild.example", "*.wild.example"} {
		if got, ok := table.Lookup(domain); ok {
			t.Errorf("Lookup(%q) = %v, want none", domain, got)
		}
	}
	if name, _ := table.Name(netip.MustParseAddr("127.0.0.1")); name != "localhost" {
		t.Errorf("Name(127.0.0.1) = %q, want localhost", name)
	}
	if got := table.Len(); got != 5 {
		t.Errorf("Len = %d, want 5", got)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("broken") }

func TestParseFails(t *testing.T) {
	if _, err := Parse(failingReader{}); err == nil {
		t.Error("Parse of a reader that fails succeeded")
	}
}

func TestSources(t *testing.T) {
	first := New([]Entry{{Domain: "a.example", Addresses: addrs("192.0.2.1")}})
	second := New([]Entry{
		{Domain: "a.example", Addresses: addrs("192.0.2.2")},
		{Domain: "b.example", Addresses: addrs("192.0.2.1", "192.0.2.3")},
	})
	s := Sources{first, second}
	if got, _ := s.Lookup("a.example"); !slices.Equal(got, addrs("192.0.2.1")) {
		t.Errorf("Lookup(a.example) = %v, want the first source's", got)
	}
	if got, _ := s.Lookup("b.example"); !slices.Equal(got, addrs("192.0.2.1", "192.0.2.3")) {
		t.Errorf("Lookup(b.example) = %v, want the second source's", got)
	}
	if _, ok := s.Lookup("c.example"); ok {
		t.Error("Lookup(c.example) found an entry")
	}
	if name, _ := s.Name(netip.MustParseAddr("192.0.2.1")); name != "a.example" {
		t.Errorf("Name(192.0.2.1) = %q, want a.example", name)
	}
	if name, _ := s.Name(netip.MustParseAddr("192.0.2.3")); name != "b.example" {
		t.Errorf("Name(192.0.2.3) = %q, want b.example", name)
	}
	if _, ok := s.Name(netip.MustParseAddr("192.0.2.4")); ok {
		t.Error("Name(192.0.2.4) found a name")
	}
}

func TestFileReadsAgainWhenTheFileChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	var mu sync.Mutex
	var failures []error
	f := NewFile(path, func(err error) {
		mu.Lock()
		failures = append(failures, err)
		mu.Unlock()
	})
	if f.Path() != path {
		t.Errorf("Path = %q, want %q", f.Path(), path)
	}
	failed := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(failures)
	}

	// A file that is not there maps nothing, and a lookup reports its error once.
	if _, ok := f.Lookup("nas"); ok {
		t.Error("a missing file maps nas")
	}
	if err := f.Refresh(); err == nil {
		t.Error("Refresh of a missing file succeeded")
	}
	f.mu.Lock()
	f.checked = time.Now().Add(-CheckInterval)
	f.mu.Unlock()
	f.Lookup("nas")
	if got := failed(); got != 1 {
		t.Errorf("onError called %d times, want 1", got)
	}

	write := func(text string, modTime time.Time) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, modTime, modTime); err != nil {
			t.Fatal(err)
		}
	}
	base := time.Now().Add(-time.Hour)
	write("10.0.0.1 nas\n", base)
	// Within CheckInterval of the last look, the file is not looked at.
	if _, ok := f.Lookup("nas"); ok {
		t.Error("the file was looked at again within CheckInterval")
	}
	if err := f.Refresh(); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.Lookup("nas"); !slices.Equal(got, addrs("10.0.0.1")) {
		t.Errorf("Lookup(nas) = %v, want 10.0.0.1", got)
	}

	// A lookup once CheckInterval passed reads the file that changed.
	write("10.0.0.2 nas\n", base.Add(time.Second))
	f.mu.Lock()
	f.checked = time.Now().Add(-CheckInterval)
	f.mu.Unlock()
	if got, _ := f.Lookup("nas"); !slices.Equal(got, addrs("10.0.0.2")) {
		t.Errorf("Lookup(nas) = %v, want 10.0.0.2 once the file changed", got)
	}
	if name, _ := f.Name(netip.MustParseAddr("10.0.0.2")); name != "nas" {
		t.Errorf("Name(10.0.0.2) = %q, want nas", name)
	}

	// A file removed maps nothing, and its error is reported again, as it is no longer that of the read before.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.checked = time.Now().Add(-CheckInterval)
	f.mu.Unlock()
	if _, ok := f.Lookup("nas"); ok {
		t.Error("a removed file maps nas")
	}
	if got := failed(); got != 2 {
		t.Errorf("onError called %d times, want 2", got)
	}
	// Refresh returns the error, and leaves it to its caller: the lookups do not report it again.
	if err := f.Refresh(); err == nil {
		t.Error("Refresh of a removed file succeeded")
	}
	f.mu.Lock()
	f.checked = time.Now().Add(-CheckInterval)
	f.mu.Unlock()
	f.Lookup("nas")
	if got := failed(); got != 2 {
		t.Errorf("onError called %d times, want 2", got)
	}
}

func TestSystemPath(t *testing.T) {
	if path := SystemPath(); !strings.HasSuffix(filepath.ToSlash(path), "etc/hosts") {
		t.Errorf("SystemPath = %q, want a path ending in etc/hosts", path)
	}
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

// upstream is the resolver below the Middleware: it answers the A, AAAA and TXT queries with a record each, an ANY
// query with the three, and counts the queries.
type upstream struct {
	mu    sync.Mutex
	asked int
}

func (u *upstream) Resolve(ctx context.Context, q *dns.Query) ([]byte, error) {
	u.mu.Lock()
	u.asked++
	u.mu.Unlock()
	question, _ := q.Question()
	header := func(typ dnsmessage.Type) dnsmessage.ResourceHeader {
		return dnsmessage.ResourceHeader{Name: question.Name, Type: typ, Class: dnsmessage.ClassINET, TTL: 60}
	}
	var records []dnsmessage.Resource
	for _, r := range []dnsmessage.Resource{
		{Header: header(dnsmessage.TypeA), Body: &dnsmessage.AResource{A: [4]byte{203, 0, 113, 1}}},
		{Header: header(dnsmessage.TypeAAAA), Body: &dnsmessage.AAAAResource{AAAA: netip.MustParseAddr("2001:db8:ffff::1").As16()}},
		{Header: header(dnsmessage.TypeTXT), Body: &dnsmessage.TXTResource{TXT: []string{"upstream"}}},
	} {
		if question.Type == r.Header.Type || question.Type == dnsmessage.TypeALL {
			records = append(records, r)
		}
	}
	return q.Reply(dnsmessage.RCodeSuccess, records...)
}

func (u *upstream) count() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.asked
}

// reply is a reply parsed: its rcode, the addresses and PTR names of its answers, and how many answers it has.
type reply struct {
	rcode   dnsmessage.RCode
	addrs   []netip.Addr
	names   []string
	answers int
	ttls    []uint32
}

func ask(t *testing.T, r dns.Resolver, name string, typ dnsmessage.Type) reply {
	t.Helper()
	message, err := r.Resolve(context.Background(), &dns.Query{Message: query(t, name, typ), Server: "192.0.2.53:53", Upstreams: []string{"192.0.2.53:53"}})
	if err != nil {
		t.Fatalf("Resolve(%s %s) = %v", name, typ, err)
	}
	var m dnsmessage.Message
	if err := m.Unpack(message); err != nil {
		t.Fatal(err)
	}
	if m.Header.ID != 7 || !m.Header.Response {
		t.Errorf("reply header = %+v, want a response of ID 7", m.Header)
	}
	got := reply{rcode: m.Header.RCode, answers: len(m.Answers)}
	for _, a := range m.Answers {
		got.ttls = append(got.ttls, a.Header.TTL)
		switch body := a.Body.(type) {
		case *dnsmessage.AResource:
			got.addrs = append(got.addrs, netip.AddrFrom4(body.A))
		case *dnsmessage.AAAAResource:
			got.addrs = append(got.addrs, netip.AddrFrom16(body.AAAA))
		case *dnsmessage.PTRResource:
			got.names = append(got.names, body.PTR.String())
		}
	}
	return got
}

func TestMiddleware(t *testing.T) {
	table := New([]Entry{
		{Domain: "nas.lan", Addresses: addrs("10.0.0.1", "10.0.0.2", "fd00::1")},
		{Domain: "v4.lan", Addresses: addrs("10.0.0.3")},
		{Domain: "*.dev.test", Addresses: addrs("127.0.0.1")},
	})
	up := &upstream{}
	r := Middleware(func() Source { return table })(up)

	got := ask(t, r, "NAS.lan.", dnsmessage.TypeA)
	if got.rcode != dnsmessage.RCodeSuccess || !slices.Equal(got.addrs, addrs("10.0.0.1", "10.0.0.2")) {
		t.Errorf("A nas.lan = %+v, want 10.0.0.1 and 10.0.0.2", got)
	}
	if !slices.Equal(got.ttls, []uint32{TTL, TTL}) {
		t.Errorf("TTLs = %v, want %d", got.ttls, TTL)
	}
	if got := ask(t, r, "nas.lan.", dnsmessage.TypeAAAA); !slices.Equal(got.addrs, addrs("fd00::1")) {
		t.Errorf("AAAA nas.lan = %+v, want fd00::1", got)
	}
	// A domain of one family has no record of the other, rather than one of the servers.
	if got := ask(t, r, "v4.lan.", dnsmessage.TypeAAAA); got.rcode != dnsmessage.RCodeSuccess || got.answers != 0 {
		t.Errorf("AAAA v4.lan = %+v, want NOERROR without records", got)
	}
	if got := ask(t, r, "app.dev.test.", dnsmessage.TypeA); !slices.Equal(got.addrs, addrs("127.0.0.1")) {
		t.Errorf("A app.dev.test = %+v, want 127.0.0.1 of the pattern", got)
	}
	for _, typ := range []dnsmessage.Type{dnsmessage.TypeHTTPS, dnsmessage.TypeSVCB} {
		if got := ask(t, r, "nas.lan.", typ); got.rcode != dnsmessage.RCodeSuccess || got.answers != 0 {
			t.Errorf("%s nas.lan = %+v, want NOERROR without records", typ, got)
		}
	}
	if up.count() != 0 {
		t.Fatalf("the servers were asked %d queries of the hosts", up.count())
	}
	// The other types of a domain of the hosts are the servers', an ANY query less its addresses.
	if got := ask(t, r, "nas.lan.", dnsmessage.TypeTXT); got.answers != 1 {
		t.Errorf("TXT nas.lan = %+v, want the reply of the servers", got)
	}
	if got := ask(t, r, "nas.lan.", dnsmessage.TypeALL); got.answers != 1 || len(got.addrs) != 0 {
		t.Errorf("ANY nas.lan = %+v, want the reply of the servers without addresses", got)
	}
	if got := ask(t, r, "example.com.", dnsmessage.TypeA); !slices.Equal(got.addrs, addrs("203.0.113.1")) {
		t.Errorf("A example.com = %+v, want the servers' answer", got)
	}
	if up.count() != 3 {
		t.Errorf("the servers were asked %d queries, want 3", up.count())
	}

	if got := ask(t, r, "2.0.0.10.in-addr.arpa.", dnsmessage.TypePTR); !slices.Equal(got.names, []string{"nas.lan."}) {
		t.Errorf("PTR 10.0.0.2 = %+v, want nas.lan.", got)
	}
	if got := ask(t, r, "1.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.d.f.ip6.arpa.", dnsmessage.TypePTR); !slices.Equal(got.names, []string{"nas.lan."}) {
		t.Errorf("PTR fd00::1 = %+v, want nas.lan.", got)
	}
	before := up.count()
	ask(t, r, "1.0.0.127.in-addr.arpa.", dnsmessage.TypePTR)
	ask(t, r, "not.an.arpa.", dnsmessage.TypePTR)
	if up.count() != before+2 {
		t.Error("a PTR query of an address the hosts do not map back was not passed on")
	}
}

func TestMiddlewareFollowsItsSource(t *testing.T) {
	var source Source
	up := &upstream{}
	r := Middleware(func() Source { return source })(up)
	if got := ask(t, r, "nas.lan.", dnsmessage.TypeA); !slices.Equal(got.addrs, addrs("203.0.113.1")) {
		t.Errorf("A nas.lan without hosts = %+v, want the servers' answer", got)
	}
	source = New([]Entry{{Domain: "nas.lan", Addresses: addrs("10.0.0.1")}})
	if got := ask(t, r, "nas.lan.", dnsmessage.TypeA); !slices.Equal(got.addrs, addrs("10.0.0.1")) {
		t.Errorf("A nas.lan = %+v, want 10.0.0.1 of the hosts set since", got)
	}
}

func TestTableEntries(t *testing.T) {
	table := New([]Entry{
		{Domain: "b.example", Addresses: addrs("192.0.2.2")},
		{Domain: "*.a.example", Addresses: addrs("192.0.2.3")},
		{Domain: "A.example.", Addresses: addrs("192.0.2.1")},
		{Domain: "b.example", Addresses: addrs("2001:db8::2")},
		{Domain: "none.example"},
	})
	want := []Entry{
		{Domain: "b.example", Addresses: addrs("192.0.2.2", "2001:db8::2")},
		{Domain: "*.a.example", Addresses: addrs("192.0.2.3")},
		{Domain: "a.example", Addresses: addrs("192.0.2.1")},
	}
	got := table.Entries()
	if !slices.EqualFunc(got, want, func(a, b Entry) bool { return a.Domain == b.Domain && slices.Equal(a.Addresses, b.Addresses) }) {
		t.Errorf("Entries = %v, want %v", got, want)
	}
	// The entries are copies: changing them leaves the table as it is.
	got[0].Addresses[0] = netip.MustParseAddr("203.0.113.1")
	if addrs, _ := table.Lookup("b.example"); addrs[0] != netip.MustParseAddr("192.0.2.2") {
		t.Errorf("Lookup(b.example) = %v after its entry was changed", addrs)
	}
	var none *Table
	if entries := none.Entries(); entries != nil {
		t.Errorf("Entries of a nil table = %v", entries)
	}
}

func TestReadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(path, []byte("10.0.0.2 nas.lan nas\n10.0.0.1 router.lan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	table, err := ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var domains []string
	for _, entry := range table.Entries() {
		domains = append(domains, entry.Domain)
	}
	if !slices.Equal(domains, []string{"nas.lan", "nas", "router.lan"}) {
		t.Errorf("the domains of the file = %v, want them in the order of the file", domains)
	}
	if _, err := ReadFile(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ReadFile of a missing file = %v, want os.ErrNotExist", err)
	}
}
