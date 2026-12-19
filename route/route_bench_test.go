package route

import (
	"context"
	"fmt"
	"net/netip"
	"testing"
)

// These benchmarks use only the exported API, so that CI runs them on the base of a pull request as well, to compare.

// benchTable is a Table of 20 routes as a config writes them, mixing the kinds of conditions that read the Request
// alone with those that resolve the domain and look into a list: only its 19th route matches benchHit.
func benchTable(b *testing.B) *Table {
	b.Helper()
	var matches []Match
	for i := range 4 {
		matches = append(matches,
			Match{KindDomain: {fmt.Sprintf("*.site%d.example", i), fmt.Sprintf("site%d.example", i)}},
			Match{KindPort: {fmt.Sprintf("%d", 8000+i)}, KindNetwork: {"udp"}},
			Match{KindIP: {fmt.Sprintf("10.%d.0.0/16", i), fmt.Sprintf("2001:db8:%d::/48", i)}},
			Match{KindList: {fmt.Sprintf("list%d", i)}},
		)
	}
	matches = append(matches,
		Match{KindDomain: {"*.other.example"}, KindPort: {"443"}},
		Match{KindNetwork: {"udp"}, KindIP: {"192.0.2.0/24"}},
		Match{KindDomain: {"*.target.example"}, KindPort: {"443", "8443"}, KindNetwork: {"tcp"}},
		Match{KindIP: {"198.51.100.0/24"}},
	)
	table, err := Compile(matches)
	if err != nil {
		b.Fatal(err)
	}
	return table
}

// benchEnv answers the routes of benchTable: every domain resolves to one address of 203.0.113.0/24, and each list
// holds a few domains and networks that neither request is in.
func benchEnv() *Env {
	lists := map[string]Condition{}
	for i := range 4 {
		var builder SetBuilder
		for j := range 50 {
			builder.Domains().AddExact(fmt.Sprintf("host%d.list%d.example", j, i))
			builder.AddPrefix(netip.PrefixFrom(netip.AddrFrom4([4]byte{172, byte(16 + i), byte(j), 0}), 24))
		}
		lists[fmt.Sprintf("list%d", i)] = builder.Build()
	}
	addrs := []netip.Addr{netip.MustParseAddr("203.0.113.7")}
	return &Env{
		Resolve: func(context.Context, string) ([]netip.Addr, error) { return addrs, nil },
		List:    func(name string) Condition { return lists[name] },
	}
}

// BenchmarkTableMatch is the routing of a connection by a Table of 20 routes: one that the route before the last
// matches, and one that none does. Each match starts from a fresh Request, as each connection does, so that the
// domain is resolved again.
func BenchmarkTableMatch(b *testing.B) {
	table := benchTable(b)
	env := benchEnv()
	for _, bench := range []struct {
		name    string
		address string
		want    int
	}{
		{"hit", "www.target.example:443", 18},
		{"miss", "www.nowhere.example:443", -1},
	} {
		b.Run(bench.name, func(b *testing.B) {
			template := NewRequest("tcp", bench.address)
			template.Sniffed = true
			ctx := context.Background()
			b.ReportAllocs()
			for b.Loop() {
				r := template
				if i, _ := table.Match(ctx, env, &r); i != bench.want {
					b.Fatalf("Match = %d, want %d", i, bench.want)
				}
			}
		})
	}
}

// BenchmarkDomainsContains is the lookup of a domain in a set of 100k domains, as the lists of the routes hold: half
// of them held alone and half with every domain under them, with a few patterns and keywords, which are tried one by
// one, after.
func BenchmarkDomainsContains(b *testing.B) {
	var domains Domains
	for i := range 50_000 {
		domains.AddExact(fmt.Sprintf("host%d.exact.example", i))
		domains.AddUnder(fmt.Sprintf("zone%d.under.example", i))
	}
	for i := range 4 {
		if err := domains.AddPattern(fmt.Sprintf("cdn%d-*.edge.example", i)); err != nil {
			b.Fatal(err)
		}
		if err := domains.AddKeyword(fmt.Sprintf("tracker%d", i)); err != nil {
			b.Fatal(err)
		}
	}
	for _, bench := range []struct {
		name, domain string
		want         bool
	}{
		{"exact", "host49999.exact.example", true},
		{"under", "a.b.zone49999.under.example", true},
		{"keyword", "x.tracker3.example", true},
		{"miss", "www.a.b.nowhere.example", false},
	} {
		b.Run(bench.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if domains.Contains(bench.domain) != bench.want {
					b.Fatalf("Contains(%q) = %v", bench.domain, !bench.want)
				}
			}
		})
	}
}

// BenchmarkSetMatch is the match of a connection to an address by a list of 20k networks, as those of the addresses
// of a country.
func BenchmarkSetMatch(b *testing.B) {
	var builder SetBuilder
	for i := range 20_000 {
		addr := netip.AddrFrom4([4]byte{byte(1 + i/256%200), byte(i % 256), byte(i / 51200), 0})
		if err := builder.AddPrefix(netip.PrefixFrom(addr, 24)); err != nil {
			b.Fatal(err)
		}
	}
	set := builder.Build()
	for _, bench := range []struct {
		name, address string
		want          Result
	}{
		{"hit", "78.199.0.9:443", Yes},
		{"miss", "240.0.0.1:443", No},
	} {
		b.Run(bench.name, func(b *testing.B) {
			template := NewRequest("tcp", bench.address)
			template.Sniffed = true
			ctx := context.Background()
			b.ReportAllocs()
			for b.Loop() {
				r := template
				if got := set.Match(ctx, nil, &r); got != bench.want {
					b.Fatalf("Match(%s) = %v, want %v", bench.address, got, bench.want)
				}
			}
		})
	}
}

// BenchmarkNewRequest is the Request of a dial, to a domain and to an address.
func BenchmarkNewRequest(b *testing.B) {
	for _, bench := range []struct{ name, network, address string }{
		{"domain", "tcp", "WWW.Example.COM.:443"},
		{"ipv4", "tcp4", "192.0.2.1:80"},
		{"ipv6", "udp6", "[2001:db8::1]:53"},
	} {
		b.Run(bench.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchRequest = NewRequest(bench.network, bench.address)
			}
		})
	}
}

// benchRequest keeps what BenchmarkNewRequest makes, so that it is not optimized away.
var benchRequest Request
