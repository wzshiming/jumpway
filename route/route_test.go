package route

import (
	"context"
	"errors"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// request is the Request of a dial of tcp to address, sniffed or not to be.
func request(address string) *Request {
	r := NewRequest("tcp", address)
	r.Sniffed = true
	return &r
}

// compileOne compiles one route of match.
func compileOne(t *testing.T, match Match) *Table {
	t.Helper()
	table, err := Compile([]Match{match})
	if err != nil {
		t.Fatal(err)
	}
	return table
}

// compileOneExpr compiles one route of expr.
func compileOneExpr(t *testing.T, expr Expr) *Table {
	t.Helper()
	table, err := CompileExprs([]Expr{expr})
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func TestNewRequest(t *testing.T) {
	for _, tt := range []struct {
		network, address string
		want             Request
	}{
		{"tcp", "Example.COM.:443", Request{Network: "tcp", Domain: "example.com", Port: 443}},
		{"tcp4", "192.0.2.1:80", Request{Network: "tcp", Addr: netip.MustParseAddr("192.0.2.1"), Port: 80}},
		{"udp6", "[2001:db8::1]:53", Request{Network: "udp", Addr: netip.MustParseAddr("2001:db8::1"), Port: 53}},
		{"udp", "[::ffff:192.0.2.1]:53", Request{Network: "udp", Addr: netip.MustParseAddr("192.0.2.1"), Port: 53}},
	} {
		if got := NewRequest(tt.network, tt.address); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("NewRequest(%q, %q) = %+v, want %+v", tt.network, tt.address, got, tt.want)
		}
	}
}

func TestKindsMatch(t *testing.T) {
	env := &Env{
		Locate: func(_ context.Context, addr netip.Addr) (Location, error) {
			switch {
			case addr.IsPrivate():
				return Location{Private: true}, nil
			case addr == netip.MustParseAddr("1.2.3.4"):
				return Location{Country: "CN", ASN: 4134}, nil
			}
			return Location{}, errors.New("unknown")
		},
		List: func(name string) Condition {
			if name != "corp" {
				return nil
			}
			var b SetBuilder
			b.Domains().AddExact("corp.example")
			b.Domains().AddUnder("corp.example")
			b.AddPrefix(netip.MustParsePrefix("198.51.100.0/24"))
			return b.Build()
		},
	}
	for _, tt := range []struct {
		name    string
		match   Match
		yes, no []string
	}{
		{"domain", Match{"domain": {"example.com", "*.example.org", "time.*.com"}},
			[]string{"example.com:443", "a.b.example.org:443", "time.apple.com:123"},
			[]string{"www.example.com:443", "example.org:443", "notexample.com:1", "192.0.2.1:443"}},
		{"ip", Match{"ip": {"192.0.2.1", "10.0.0.0/8", "2001:db8::/32"}},
			[]string{"192.0.2.1:1", "10.9.8.7:1", "[2001:db8::5]:1", "[::ffff:10.0.0.1]:1"},
			[]string{"192.0.2.2:1", "example.com:1"}},
		{"port", Match{"port": {"443", "8000-8999"}},
			[]string{"example.com:443", "192.0.2.1:8000", "192.0.2.1:8999"},
			[]string{"example.com:80", "192.0.2.1:9000"}},
		{"geoip", Match{"geoip": {"cn"}}, []string{"1.2.3.4:443"}, []string{"8.8.8.8:443", "10.0.0.1:443", "example.com:443"}},
		{"geoip private", Match{"geoip": {"US", "private"}}, []string{"10.0.0.1:443"}, []string{"1.2.3.4:443"}},
		{"asn", Match{"asn": {"AS4134", "13335"}}, []string{"1.2.3.4:443"}, []string{"8.8.8.8:443", "10.0.0.1:1"}},
		{"list", Match{"list": {"missing", "corp"}},
			[]string{"corp.example:443", "git.corp.example:22", "198.51.100.9:443"},
			[]string{"example.com:443", "198.51.101.1:443"}},
		{"every kind of a route", Match{"domain": {"*.example.com"}, "port": {"443"}},
			[]string{"www.example.com:443"},
			[]string{"www.example.com:80", "example.org:443"}},
		{"no condition", Match{}, []string{"example.com:1", "192.0.2.1:2"}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			table := compileOne(t, tt.match)
			for _, address := range tt.yes {
				if index, result := table.Match(context.Background(), env, request(address)); index != 0 || result != Yes {
					t.Errorf("%s: got route %d, %v, want a match", address, index, result)
				}
			}
			for _, address := range tt.no {
				if index, result := table.Match(context.Background(), env, request(address)); index != -1 || result != No {
					t.Errorf("%s: got route %d, %v, want none", address, index, result)
				}
			}
		})
	}
}

func TestProcess(t *testing.T) {
	asked, networks := 0, []string{}
	env := &Env{Process: func(_ context.Context, network string, source netip.AddrPort) (Process, bool) {
		asked++
		networks = append(networks, network)
		switch source.Port() {
		case 1:
			return Process{Name: "curl", Path: "/usr/bin/curl"}, true
		case 2:
			return Process{Name: "chrome.exe", Path: `C:\Program Files\Google\Chrome\chrome.exe`}, true
		case 3:
			// A name the system shortened, without a path.
			return Process{Name: "telegram-deskt"}, true
		}
		return Process{}, false
	}}
	for _, tt := range []struct {
		values []string
		port   uint16
		want   Result
	}{
		{[]string{"curl"}, 1, Yes},
		{[]string{"CURL"}, 1, Yes},
		{[]string{"/usr/bin/curl"}, 1, Yes},
		{[]string{"/usr/local/bin/curl"}, 1, No},
		{[]string{"wget"}, 1, No},
		{[]string{"chrome"}, 2, Yes},
		{[]string{"Chrome.exe"}, 2, Yes},
		{[]string{`c:\program files\google\chrome\chrome.exe`}, 2, Yes},
		{[]string{"C:/Program Files/Google/Chrome/chrome.exe"}, 2, Yes},
		{[]string{"telegram-deskt"}, 3, Yes},
		{[]string{"curl"}, 4, No},
	} {
		table := compileOne(t, Match{"process": tt.values})
		r := Request{Network: "tcp", Source: netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), tt.port)}
		if _, result := table.Match(context.Background(), env, &r); result != tt.want {
			t.Errorf("%v of the process at port %d = %v, want %v", tt.values, tt.port, result, tt.want)
		}
	}
	// A request asks for its process once, whatever asks it again.
	asked = 0
	table := compileOne(t, Match{"process": {"wget"}})
	r := Request{Network: "tcp", Source: netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), 1)}
	table.Match(context.Background(), env, &r)
	table.Match(context.Background(), env, &r)
	if asked != 1 {
		t.Errorf("the process was asked %d times, want once", asked)
	}
	// The UDP a client of a proxy listener asks over its TCP is of the process of that socket.
	networks = nil
	r = Request{Network: "udp", SourceNetwork: "tcp", Source: netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), 1)}
	table.Match(context.Background(), env, &r)
	if len(networks) != 1 || networks[0] != "tcp" {
		t.Errorf("the process was asked of the networks %v, want tcp", networks)
	}
	if _, err := Compile([]Match{{"process": {" "}}}); err == nil {
		t.Error("an empty process was taken")
	}
}

func TestNetworkProtocolAndSource(t *testing.T) {
	table, err := Compile([]Match{
		{"network": {"udp"}, "protocol": {"quic"}},
		{"protocol": {"tls", "unknown"}},
		{"source": {"192.168.1.0/24"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		r    Request
		want int
	}{
		{Request{Network: "udp", Protocol: "quic", Sniffed: true}, 0},
		{Request{Network: "tcp", Protocol: "tls", Sniffed: true}, 1},
		{Request{Network: "tcp", Protocol: "unknown", Sniffed: true}, 1},
		{Request{Network: "tcp", Protocol: "http", Sniffed: true, Source: netip.MustParseAddrPort("192.168.1.7:5000")}, 2},
		{Request{Network: "tcp", Protocol: "http", Sniffed: true, Source: netip.MustParseAddrPort("[::ffff:192.168.1.7]:5000")}, 2},
		// The connections of a proxy listener are not sniffed: they have no protocol.
		{Request{Network: "tcp", Sniffed: true}, -1},
		{Request{Network: "tcp", Sniffed: true, Source: netip.MustParseAddrPort("192.168.2.7:5000")}, -1},
	} {
		if index, _ := table.Match(context.Background(), nil, &tt.r); index != tt.want {
			t.Errorf("%+v: got route %d, want %d", tt.r, index, tt.want)
		}
	}
}

func TestFirstMatchingRouteDecides(t *testing.T) {
	table, err := Compile([]Match{
		{"domain": {"mail.example.com"}},
		{"domain": {"*.example.com"}},
		{"port": {"443"}},
		{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if table.Len() != 4 {
		t.Fatalf("Len() = %d, want 4", table.Len())
	}
	for address, want := range map[string]int{
		"mail.example.com:25": 0,
		"www.example.com:443": 1,
		"example.org:443":     2,
		"example.org:80":      3,
	} {
		if index, result := table.Match(context.Background(), nil, request(address)); index != want || result != Yes {
			t.Errorf("%s: got route %d, %v, want %d", address, index, result, want)
		}
	}
	var none *Table
	if index, result := none.Match(context.Background(), nil, request("example.com:1")); index != -1 || result != No || none.Len() != 0 || none.Sniffs() {
		t.Errorf("a nil Table matched route %d, %v", index, result)
	}
}

// TestSniff checks that a connection is to be sniffed exactly when the first route that may match it depends on what
// sniffing tells, and that what a sniffed one holds is final.
func TestSniff(t *testing.T) {
	table, err := Compile([]Match{
		{"port": {"22"}},
		{"domain": {"*.example.com"}},
		{"protocol": {"tls"}, "ip": {"192.0.2.0/24"}},
		{"ip": {"198.51.100.0/24"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !table.Sniffs() {
		t.Fatal("Sniffs() = false for routes by domain and protocol")
	}
	if plain := compileOne(t, Match{"ip": {"10.0.0.0/8"}, "port": {"80"}}); plain.Sniffs() {
		t.Fatal("Sniffs() = true for routes by address and port alone")
	}
	unsniffed := func(address string) *Request {
		r := NewRequest("tcp", address)
		return &r
	}
	for _, tt := range []struct {
		name   string
		r      *Request
		index  int
		result Result
	}{
		{"a route before decides without sniffing", unsniffed("192.0.2.1:22"), 0, Yes},
		{"an address may have a domain of the route", unsniffed("192.0.2.1:443"), -1, Sniff},
		{"a domain that is known is not sniffed for", unsniffed("www.example.com:443"), 1, Yes},
		{"a domain no route may match whatever its protocol is not sniffed", unsniffed("example.org:443"), -1, No},
		{"once sniffed, the domain found matches", &Request{Network: "tcp", Addr: netip.MustParseAddr("203.0.113.1"), Domain: "www.example.com", Port: 443, Protocol: "tls", Sniffed: true}, 1, Yes},
		{"once sniffed, the protocol matches", &Request{Network: "tcp", Addr: netip.MustParseAddr("192.0.2.1"), Port: 443, Protocol: "tls", Sniffed: true}, 2, Yes},
		{"once sniffed, the routes after decide", &Request{Network: "tcp", Addr: netip.MustParseAddr("198.51.100.1"), Port: 443, Protocol: "unknown", Sniffed: true}, 3, Yes},
		{"once sniffed, no route is none", &Request{Network: "tcp", Addr: netip.MustParseAddr("203.0.113.1"), Port: 443, Protocol: "http", Sniffed: true}, -1, No},
	} {
		if index, result := table.Match(context.Background(), nil, tt.r); index != tt.index || result != tt.result {
			t.Errorf("%s: got route %d, %v, want %d, %v", tt.name, index, result, tt.index, tt.result)
		}
	}
	// A route that cannot match whatever sniffing finds asks for none.
	other := compileOne(t, Match{"protocol": {"tls"}, "port": {"443"}})
	if index, result := other.Match(context.Background(), nil, unsniffed("192.0.2.1:80")); index != -1 || result != No {
		t.Errorf("a route of another port: got route %d, %v, want none", index, result)
	}
}

// TestDomainIsResolvedOnceAndOnlyWhenNeeded checks that the addresses of a domain are asked for by the first condition
// on addresses that is reached, once for all of them.
func TestDomainIsResolvedOnceAndOnlyWhenNeeded(t *testing.T) {
	resolved, located := 0, 0
	env := &Env{
		Resolve: func(_ context.Context, domain string) ([]netip.Addr, error) {
			resolved++
			return []netip.Addr{netip.MustParseAddr("::ffff:1.2.3.4"), netip.MustParseAddr("5.6.7.8")}, nil
		},
		Locate: func(_ context.Context, addr netip.Addr) (Location, error) {
			located++
			if addr == netip.MustParseAddr("5.6.7.8") {
				return Location{Country: "JP"}, nil
			}
			return Location{Country: "CN"}, nil
		},
	}
	table, err := Compile([]Match{
		{"domain": {"*.example.com"}},
		{"ip": {"192.0.2.0/24"}, "port": {"80"}},
		{"ip": {"192.0.2.0/24"}},
		{"geoip": {"us"}},
		{"geoip": {"jp"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if index, _ := table.Match(context.Background(), env, request("www.example.com:443")); index != 0 || resolved != 0 {
		t.Fatalf("got route %d after %d resolutions, want route 0 without any", index, resolved)
	}
	if index, _ := table.Match(context.Background(), env, request("example.org:443")); index != 4 {
		t.Fatalf("got route %d, want 4, that of an address of the domain", index)
	}
	if resolved != 1 || located != 2 {
		t.Fatalf("%d resolutions and %d locations, want 1 and 2", resolved, located)
	}
	// Without a resolver, a domain has no address.
	if index, _ := table.Match(context.Background(), &Env{}, request("example.org:443")); index != -1 {
		t.Fatalf("got route %d without a resolver, want none", index)
	}
}

func TestCompileErrors(t *testing.T) {
	for _, tt := range []struct {
		match Match
		want  string
	}{
		{Match{"colour": {"red"}}, "[1].match.colour is not a kind of condition"},
		{Match{"domain": {}}, "[1].match.domain has no values"},
		{Match{"domain": {"Example.com"}}, "[1].match.domain: "},
		{Match{"ip": {"example.com"}}, `[1].match.ip: "example.com" is no address or CIDR`},
		{Match{"port": {"0"}}, `[1].match.port: "0" is no port`},
		{Match{"port": {"90-80"}}, `[1].match.port: "90-80" is no port`},
		{Match{"network": {"icmp"}}, `[1].match.network: "icmp" is neither tcp nor udp`},
		{Match{"protocol": {"ftp"}}, `[1].match.protocol: "ftp" is none of the protocols`},
		{Match{"geoip": {"china"}}, `[1].match.geoip: "china" is no country code`},
		{Match{"asn": {"ASx"}}, `[1].match.asn: "ASx" is no number`},
		{Match{"list": {"My List"}}, `[1].match.list: the name "My List"`},
		{Match{"source": {"lan"}}, `[1].match.source: "lan" is no address or CIDR`},
	} {
		_, err := Compile([]Match{{}, tt.match})
		if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("Compile(%v) = %v, want an error starting with %q", tt.match, err, tt.want)
		}
		if err := Check(tt.match); err == nil {
			t.Errorf("Check(%v) = nil, want an error", tt.match)
		}
	}
}

func TestRegister(t *testing.T) {
	want := []string{"asn", "domain", "geoip", "ip", "list", "network", "port", "process", "protocol", "source"}
	if got := Kinds(); !slices.Equal(got, want) {
		t.Fatalf("Kinds() = %v, want %v", got, want)
	}
	// A kind of another package is one more Register.
	Register(Kind{Name: "test_even_port", Compile: func(values []string) (Condition, error) {
		return ConditionFunc(func(_ context.Context, _ *Env, r *Request) Result { return result(r.Port%2 == 0) }), nil
	}})
	defer func() {
		kindsMu.Lock()
		delete(kinds, "test_even_port")
		kindsMu.Unlock()
	}()
	table := compileOne(t, Match{"test_even_port": {"yes"}})
	if index, _ := table.Match(context.Background(), nil, request("example.com:442")); index != 0 {
		t.Fatalf("got route %d, want 0", index)
	}
	if index, _ := table.Match(context.Background(), nil, request("example.com:443")); index != -1 {
		t.Fatalf("got route %d, want none", index)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("Register of a name taken did not panic")
		}
	}()
	Register(Kind{Name: KindDomain, Compile: compileDomain})
}

func TestSet(t *testing.T) {
	var b SetBuilder
	for _, entry := range []string{"example.com", "*.example.org", "time.*.com", "192.0.2.0/24", "2001:db8::1", "::ffff:198.51.100.0/120"} {
		if err := b.Add(entry); err != nil {
			t.Fatalf("Add(%q): %v", entry, err)
		}
	}
	if err := b.Add("not a domain"); err == nil {
		t.Fatal("Add of what is neither a network nor a domain succeeded")
	}
	if err := b.AddPrefix(netip.MustParsePrefix("::ffff:0.0.0.0/90")); err == nil {
		t.Fatal("AddPrefix of IPv4-mapped addresses and more succeeded")
	}
	set := b.Build()
	if set.Len() != 6 || !set.HasDomains() || !set.HasAddrs() {
		t.Fatalf("Len() = %d, HasDomains() = %v, HasAddrs() = %v, want 6, true, true", set.Len(), set.HasDomains(), set.HasAddrs())
	}
	for domain, want := range map[string]bool{
		"example.com": true, "www.example.com": false, "example.org": false, "a.example.org": true,
		"time.windows.com": true, "": false,
	} {
		if got := set.ContainsDomain(domain); got != want {
			t.Errorf("ContainsDomain(%q) = %v, want %v", domain, got, want)
		}
	}
	for addr, want := range map[string]bool{
		"192.0.2.200": true, "192.0.3.1": false, "2001:db8::1": true, "2001:db8::2": false, "198.51.100.7": true,
	} {
		if got := set.ContainsAddr(netip.MustParseAddr(addr)); got != want {
			t.Errorf("ContainsAddr(%s) = %v, want %v", addr, got, want)
		}
	}
	var none *Set
	if none.Len() != 0 || none.HasDomains() || none.HasAddrs() || none.ContainsDomain("example.com") || none.ContainsAddr(netip.MustParseAddr("192.0.2.1")) ||
		none.Match(context.Background(), nil, request("example.com:443")) != No {
		t.Fatal("a nil Set holds something")
	}
}

func TestDomainsKeywordsAndRegexps(t *testing.T) {
	var domains Domains
	if err := domains.AddKeyword(" Track "); err != nil {
		t.Fatal(err)
	}
	if err := domains.AddRegexp(`^ads?[0-9]*\.`); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []func() error{
		func() error { return domains.AddKeyword(" ") },
		func() error { return domains.AddRegexp("") },
		func() error { return domains.AddRegexp("(") },
	} {
		if bad() == nil {
			t.Fatal("an empty keyword or a regular expression that is none was added")
		}
	}
	if domains.Len() != 2 {
		t.Fatalf("Len() = %d, want 2", domains.Len())
	}
	for domain, want := range map[string]bool{
		"tracker.example": true, "a.b-track.example": true, "ad.example": true, "ads12.example": true,
		"example.com": false, "bad.example": false, "": false,
	} {
		if got := domains.Contains(domain); got != want {
			t.Errorf("Contains(%q) = %v, want %v", domain, got, want)
		}
	}
}

func TestRequiredLiteral(t *testing.T) {
	for expr, want := range map[string]string{
		`(?:^|\.)ads.*\.example\.com$`: ".example.com",
		`^ad[0-9]+\.`:                  "ad",
		`(?:^|\.)google\..*$`:          "google.",
		`^(a|b)$`:                      "",
		`example`:                      "example",
		`(?i)example\.com`:             "",
		`.*`:                           "",
		`(`:                            "",
	} {
		if got := requiredLiteral(expr); got != want {
			t.Errorf("requiredLiteral(%q) = %q, want %q", expr, got, want)
		}
	}
	// The text spares the expression, and changes nothing of what it matches.
	var domains Domains
	for _, expr := range []string{`(?:^|\.)ads.*\.example\.com$`, `^(a|b)\.test$`, `(?i)^Mixed\.test$`} {
		if err := domains.AddRegexp(expr); err != nil {
			t.Fatal(err)
		}
	}
	for domain, want := range map[string]bool{
		"ads1.example.com": true, "x.ads.example.com": true, "ads.example.org": false, "example.com": false,
		"a.test": true, "c.test": false, "mixed.test": true,
	} {
		if got := domains.Contains(domain); got != want {
			t.Errorf("Contains(%q) = %v, want %v", domain, got, want)
		}
	}
}

// A Set is a list as the routes match it: by the domain, by the addresses only when it holds networks, and not before
// sniffing had its say when it holds domains.
func TestSetMatch(t *testing.T) {
	build := func(entries ...string) *Set {
		var b SetBuilder
		for _, entry := range entries {
			if err := b.Add(entry); err != nil {
				t.Fatal(err)
			}
		}
		return b.Build()
	}
	resolved := 0
	env := &Env{Resolve: func(context.Context, string) ([]netip.Addr, error) {
		resolved++
		return []netip.Addr{netip.MustParseAddr("192.0.2.9")}, nil
	}}
	unsniffed := func(address string) *Request {
		r := NewRequest("tcp", address)
		return &r
	}
	domains, networks, both := build("example.com"), build("192.0.2.0/24"), build("example.com", "192.0.2.0/24")
	for _, tt := range []struct {
		name string
		set  *Set
		r    *Request
		want Result
		// resolves is whether the addresses of the domain are asked for.
		resolves bool
	}{
		{"a domain held", domains, request("example.com:443"), Yes, false},
		{"a domain not held, without networks", domains, request("other.example:443"), No, false},
		{"a domain by its addresses", networks, request("other.example:443"), Yes, true},
		{"a domain held before its addresses", both, request("example.com:443"), Yes, false},
		{"an address held", networks, request("192.0.2.1:443"), Yes, false},
		{"an address whose domain sniffing may find", domains, unsniffed("198.51.100.1:443"), Sniff, false},
		{"an address held whatever its domain", both, unsniffed("192.0.2.1:443"), Yes, false},
		{"an address sniffed without a domain", domains, request("198.51.100.1:443"), No, false},
		{"networks need no sniffing", networks, unsniffed("198.51.100.1:443"), No, false},
	} {
		resolved = 0
		if got := tt.set.Match(context.Background(), env, tt.r); got != tt.want || (resolved != 0) != tt.resolves {
			t.Errorf("%s: Match = %v after %d resolutions, want %v and resolved %v", tt.name, got, resolved, tt.want, tt.resolves)
		}
	}
}

// A list is any Condition: the kind list matches by what the lists of its names say, whatever they are made of.
func TestListsAreConditions(t *testing.T) {
	answer := func(result Result) Condition {
		return ConditionFunc(func(context.Context, *Env, *Request) Result { return result })
	}
	lists := map[string]Condition{
		"yes": answer(Yes), "no": answer(No), "sniff": answer(Sniff),
		// A list of a format of its own: the destinations of a port.
		"web": ConditionFunc(func(_ context.Context, _ *Env, r *Request) Result { return result(r.Port == 443) }),
	}
	env := &Env{List: func(name string) Condition { return lists[name] }}
	for _, tt := range []struct {
		names []string
		want  Result
	}{
		{[]string{"no"}, No},
		{[]string{"missing"}, No},
		{[]string{"no", "sniff"}, Sniff},
		{[]string{"sniff", "no", "yes"}, Yes},
		{[]string{"web"}, Yes},
		{[]string{"missing", "web", "no"}, Yes},
	} {
		table, err := Compile([]Match{{KindList: tt.names}})
		if err != nil {
			t.Fatal(err)
		}
		// Only a connection that was not sniffed yet may be answered Sniff.
		unsniffed := NewRequest("tcp", "example.com:443")
		index, got := table.Match(context.Background(), env, &unsniffed)
		if want := map[Result]int{Yes: 0, No: -1, Sniff: -1}[tt.want]; got != tt.want || index != want {
			t.Errorf("list %v: route %d, %v, want %d, %v", tt.names, index, got, want, tt.want)
		}
		conditions := make([]Condition, 0, len(tt.names))
		for _, name := range tt.names {
			if list := lists[name]; list != nil {
				conditions = append(conditions, list)
			}
		}
		if got := Any(conditions...).Match(context.Background(), env, &unsniffed); got != tt.want {
			t.Errorf("Any of %v = %v, want %v", tt.names, got, tt.want)
		}
	}
}

// TestExprs checks that not, and and or put conditions together, to any depth, and that what sniffing may still tell
// is asked for through them.
func TestExprs(t *testing.T) {
	kinds := func(kind string, values ...string) Expr { return Expr{Kinds: Match{kind: values}} }
	table, err := CompileExprs([]Expr{
		// Not port 22, and either under example.com or to 192.0.2.0/24.
		{Not: []Expr{kinds("port", "22")}, Or: []Expr{kinds("domain", "*.example.com"), kinds("ip", "192.0.2.0/24")}},
		// Port 22 of anything but the two hosts.
		{Kinds: Match{"port": {"22"}}, Not: []Expr{kinds("domain", "a.example.org"), kinds("domain", "b.example.org")}},
		// Both of two matches, one of which is neither of two.
		{And: []Expr{kinds("port", "8000-8999"), {Not: []Expr{{Or: []Expr{kinds("ip", "10.0.0.0/8"), kinds("ip", "172.16.0.0/12")}}}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !table.Sniffs() {
		t.Fatal("Sniffs() = false for routes that match by domain under not and or")
	}
	for address, want := range map[string]int{
		"www.example.com:443": 0,
		"192.0.2.7:443":       0,
		"www.example.com:22":  1,
		"a.example.org:22":    -1,
		"b.example.org:22":    -1,
		"c.example.org:22":    1,
		"203.0.113.1:8080":    2,
		"10.1.2.3:8080":       -1,
		"172.16.9.9:8999":     -1,
		"203.0.113.1:9000":    -1,
	} {
		if index, _ := table.Match(context.Background(), nil, request(address)); index != want {
			t.Errorf("%s: got route %d, want %d", address, index, want)
		}
	}
	unsniffed := func(address string) *Request {
		r := NewRequest("tcp", address)
		return &r
	}
	for _, tt := range []struct {
		name   string
		table  *Table
		r      *Request
		index  int
		result Result
	}{
		{"or decides by what is known without sniffing", table, unsniffed("192.0.2.7:443"), 0, Yes},
		{"or waits for the domain sniffing may find", table, unsniffed("203.0.113.1:443"), -1, Sniff},
		{"not waits for the domain sniffing may find", table, unsniffed("203.0.113.1:22"), -1, Sniff},
		{"and is none as soon as one is not, whatever sniffing finds", compileOne(t, Match{"port": {"80"}, "domain": {"*.example.com"}}), unsniffed("203.0.113.1:9000"), -1, No},
		{"or of what sniffing cannot tell is none", compileOneExpr(t, Expr{Or: []Expr{kinds("port", "80"), kinds("ip", "10.0.0.0/8")}}), unsniffed("203.0.113.1:9000"), -1, No},
	} {
		if index, result := tt.table.Match(context.Background(), nil, tt.r); index != tt.index || result != tt.result {
			t.Errorf("%s: got route %d, %v, want %d, %v", tt.name, index, result, tt.index, tt.result)
		}
	}
	for _, tt := range []struct {
		expr Expr
		want string
	}{
		{Expr{Not: []Expr{{}}}, "[0].match.not[0] has no conditions"},
		{Expr{Or: []Expr{kinds("port", "80"), {And: []Expr{kinds("colour", "red")}}}}, "[0].match.or[1].and[0].colour is not a kind of condition"},
		{Expr{And: []Expr{{Not: []Expr{kinds("port", "0")}}}}, `[0].match.and[0].not[0].port: "0" is no port`},
	} {
		if _, err := CompileExprs([]Expr{tt.expr}); err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			t.Errorf("CompileExprs(%+v) = %v, want an error starting with %q", tt.expr, err, tt.want)
		}
		if err := CheckExpr(tt.expr); err == nil {
			t.Errorf("CheckExpr(%+v) = nil, want an error", tt.expr)
		}
	}
	for _, name := range []string{OpNot, OpAnd, OpOr} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Register took %q as a kind", name)
				}
			}()
			Register(Kind{Name: name, Compile: compilePort})
		}()
	}
}
