package routing

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/netflow/rule"
)

func TestParse(t *testing.T) {
	tests := []struct {
		text      string
		outbound  string
		network   rule.Network
		countries []string
		asns      []uint32
		domains   []string
		canonical string
	}{
		{text: "proxy", outbound: Proxy, canonical: "proxy"},
		{text: " direct ", outbound: Direct, canonical: "direct"},
		{text: "reject->*.ads.example", outbound: Reject, domains: []string{"*.ads.example"}, canonical: "reject->*.ads.example"},
		{text: "direct->geo:CN", outbound: Direct, countries: []string{"CN"}, canonical: "direct->geo:cn"},
		{text: "jp:tcp->geo:jp,asn:AS2516,443", outbound: "jp", network: rule.TCP, countries: []string{"JP"}, asns: []uint32{2516}, canonical: "jp:tcp->443,geo:jp,asn:2516"},
		{text: "direct->@reserved,10.0.0.0/8,*.cn", outbound: Direct, domains: []string{"*.cn"}},
		{text: "office:udp->10.8.0.0/16:53<-192.168.1.0/24", outbound: "office", network: rule.UDP},
		{text: "direct->geo:cn<-192.168.1.2", outbound: Direct, countries: []string{"CN"}, canonical: "direct->geo:cn<-192.168.1.2"},
		{text: "proxy<-10.0.0.0/8", outbound: Proxy, canonical: "proxy<-10.0.0.0/8"},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			r, err := Parse(tt.text)
			if err != nil {
				t.Fatal(err)
			}
			if r.Outbound != tt.outbound || r.Match.Network != tt.network {
				t.Fatalf("outbound %q network %q, want %q %q", r.Outbound, r.Match.Network, tt.outbound, tt.network)
			}
			if !slices.Equal(r.Countries, tt.countries) || !slices.Equal(r.ASNs, tt.asns) || !slices.Equal(r.Match.Domains, tt.domains) {
				t.Fatalf("countries %v asns %v domains %v", r.Countries, r.ASNs, r.Match.Domains)
			}
			if tt.canonical != "" && r.String() != tt.canonical {
				t.Fatalf("String() = %q, want %q", r.String(), tt.canonical)
			}
			again, err := Parse(r.String())
			if err != nil {
				t.Fatalf("the canonical form %q does not parse: %v", r.String(), err)
			}
			if again.String() != r.String() {
				t.Fatalf("the canonical form %q reads back as %q", r.String(), again.String())
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	for text, want := range map[string]string{
		"":                     "empty",
		"->1.2.3.4":            "starts with",
		"Proxy":                "lower-case",
		"tcp->1.2.3.4":         "word of the rules",
		"direct:pass->1.2.3.4": "not a network",
		"direct:tls":           "not a network",
		"direct->geo:china":    "two letters",
		"direct->asn:x":        "number",
		"direct->@local":       "@local",
		"a=direct":             "=",
		"direct->1.2.3.4/":     "",
	} {
		t.Run(text, func(t *testing.T) {
			_, err := Parse(text)
			if err == nil {
				t.Fatal("parsed")
			}
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("%v does not say %q", err, want)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	outbounds := func(name string) bool { return name == "jp" }
	sets := Sets{"office": {netip.MustParsePrefix("10.8.0.0/16")}}
	if _, err := Validate([]string{"jp->geo:jp", "direct->@office,@reserved,@no_proxy", "proxy"}, sets, outbounds, "no_proxy"); err != nil {
		t.Fatal(err)
	}
	if _, err := Validate([]string{"us->geo:us"}, sets, outbounds); err == nil || !strings.Contains(err.Error(), "not defined") {
		t.Fatalf("an unknown outbound: %v", err)
	}
	if _, err := Validate([]string{"direct->@home"}, sets, outbounds); err == nil || !strings.Contains(err.Error(), "set") {
		t.Fatalf("an unknown set: %v", err)
	}
}

func mustTable(t *testing.T, opts Options, texts ...string) *Table {
	t.Helper()
	rules, err := Validate(texts, Sets{"office": {netip.MustParsePrefix("10.8.0.0/16")}}, func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	return NewTable(rules, Sets{"office": {netip.MustParsePrefix("10.8.0.0/16")}}, opts)
}

func TestDecide(t *testing.T) {
	resolved := map[string][]netip.Addr{
		"cn.example":   {netip.MustParseAddr("1.0.1.1")},
		"jp.example":   {netip.MustParseAddr("133.242.0.1")},
		"lan.example":  {netip.MustParseAddr("192.168.1.10")},
		"corp.example": {netip.MustParseAddr("10.8.1.1")},
	}
	var lookups []string
	opts := Options{
		Locate: func(_ context.Context, addr netip.Addr) (Location, bool) {
			switch addr.String() {
			case "1.0.1.1":
				return Location{Country: "CN", ASN: 4134}, true
			case "133.242.0.1":
				return Location{Country: "JP", ASN: 2516}, true
			}
			return Location{}, false
		},
		LookupHost: func(_ context.Context, host string) ([]netip.Addr, error) {
			lookups = append(lookups, host)
			if addrs, ok := resolved[host]; ok {
				return slices.Clone(addrs), nil
			}
			return nil, errors.New("no such host")
		},
	}
	table := mustTable(t, opts,
		"reject->*.ads.example",
		"office->@office",
		"direct->@reserved",
		"direct:udp->53",
		"jp->asn:2516",
		"direct->geo:cn,*.cn",
		"us<-192.0.2.7",
	)
	tests := []struct {
		name     string
		traffic  Traffic
		outbound string
		index    int
		lookups  []string
	}{
		{name: "domain rejected without resolving", traffic: Traffic{Network: "tcp", Address: "x.ads.example:443"}, outbound: Reject, index: 0},
		{name: "reserved IP", traffic: Traffic{Network: "tcp4", Address: "192.168.1.1:80"}, outbound: Direct, index: 2},
		{name: "reserved after resolving", traffic: Traffic{Network: "tcp", Address: "lan.example:80"}, outbound: Direct, index: 2, lookups: []string{"lan.example"}},
		{name: "a set", traffic: Traffic{Network: "tcp", Address: "corp.example:22"}, outbound: "office", index: 1, lookups: []string{"corp.example"}},
		{name: "a network and port", traffic: Traffic{Network: "udp", Address: "8.8.8.8:53"}, outbound: Direct, index: 3},
		{name: "not of that network", traffic: Traffic{Network: "tcp", Address: "8.8.8.8:53"}, outbound: Proxy, index: -1},
		{name: "an autonomous system", traffic: Traffic{Network: "tcp", Address: "jp.example:443"}, outbound: "jp", index: 4, lookups: []string{"jp.example"}},
		{name: "a country", traffic: Traffic{Network: "tcp", Address: "1.0.1.1:443"}, outbound: Direct, index: 5},
		{name: "a domain suffix", traffic: Traffic{Network: "tcp", Address: "www.example.cn:443"}, outbound: Direct, index: 5, lookups: []string{"www.example.cn"}},
		{name: "a sniffed domain", traffic: Traffic{Network: "tcp", Address: "8.8.4.4:443", Domain: "Img.Ads.Example."}, outbound: Reject, index: 0},
		{name: "a source", traffic: Traffic{Network: "tcp", Address: "8.8.4.4:443", Source: netip.MustParseAddrPort("192.0.2.7:5000")}, outbound: "us", index: 6},
		{name: "unmatched", traffic: Traffic{Network: "tcp", Address: "unknown.example:443"}, outbound: Proxy, index: -1, lookups: []string{"unknown.example"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lookups = nil
			d := table.Decide(context.Background(), tt.traffic)
			if d.Outbound != tt.outbound || d.Index != tt.index {
				t.Fatalf("decided %+v, want %q by rule %d", d, tt.outbound, tt.index)
			}
			if !slices.Equal(lookups, tt.lookups) {
				t.Fatalf("looked up %v, want %v", lookups, tt.lookups)
			}
		})
	}
}

func TestDecideWithoutResolving(t *testing.T) {
	table := mustTable(t, Options{}, "direct->geo:cn,10.0.0.0/8", "jp->*.jp")
	if d := table.Decide(context.Background(), Traffic{Network: "tcp", Address: "example.cn:443"}); d.Outbound != Proxy {
		t.Fatalf("a domain matched by address without resolving: %+v", d)
	}
	if d := table.Decide(context.Background(), Traffic{Network: "tcp", Address: "www.example.jp:443"}); d.Outbound != "jp" {
		t.Fatalf("a domain was not matched by name: %+v", d)
	}
	if d := table.Decide(context.Background(), Traffic{Network: "tcp", Address: "[::ffff:10.1.2.3]:443"}); d.Outbound != Direct {
		t.Fatalf("an IPv4-mapped address was not matched: %+v", d)
	}
}

func TestTable(t *testing.T) {
	var nilTable *Table
	if !nilTable.Empty() || nilTable.Decide(context.Background(), Traffic{Address: "x:1"}).Outbound != Proxy {
		t.Fatal("a nil table does not send everything through the rule's way")
	}
	table := mustTable(t, Options{}, "proxy->*.example", "jp->geo:jp", "us->1.2.3.4", "jp->5.6.7.8")
	if table.Empty() || !table.Domains() || !table.Locates() || !slices.Equal(table.Outbounds(), []string{"jp", "us"}) {
		t.Fatalf("empty %v domains %v locates %v outbounds %v", table.Empty(), table.Domains(), table.Locates(), table.Outbounds())
	}
	if !mustTable(t, Options{}, "proxy", "proxy->1.2.3.4").Empty() {
		t.Fatal("a table of proxy alone is not empty")
	}
}

func TestHostCache(t *testing.T) {
	calls := 0
	now := time.Unix(0, 0)
	c := NewHostCache(func(context.Context, string) ([]netip.Addr, error) {
		calls++
		return []netip.Addr{netip.MustParseAddr("192.0.2.1")}, nil
	}, time.Minute, 2)
	c.now = func() time.Time { return now }
	for range 3 {
		if addrs, err := c.LookupHost(context.Background(), "Example.com."); err != nil || len(addrs) != 1 {
			t.Fatal(addrs, err)
		}
	}
	if calls != 1 {
		t.Fatalf("looked up %d times", calls)
	}
	now = now.Add(2 * time.Minute)
	c.LookupHost(context.Background(), "example.com")
	c.LookupHost(context.Background(), "a.example")
	c.LookupHost(context.Background(), "b.example")
	if calls != 4 || len(c.answers) > 2 {
		t.Fatalf("looked up %d times, %d answers kept", calls, len(c.answers))
	}
}
