package config

import (
	"net"
	"net/netip"
	"slices"
	"strings"

	"github.com/wzshiming/netflow/rule"
)

// FakeIP has the TUN and TPROXY entries answer the A and AAAA queries they capture with addresses of their own, one per
// domain, taken from Ranges, instead of asking a server: a connection to such an address goes through the way to the
// domain itself, which the far side of the way resolves, and is decided by the rules of the entry by that domain, as if
// sniffed, and by its port, network and source; a rule that names destination addresses alone matches none of them. A
// connection the rules let through goes to an address of the domain that the dns servers answer, from this machine.
//
// The queries of a domain of Filter, of a domain of a single label, of a domain no_proxy names and of the host of a hop
// of a rule are answered by the servers, as without FakeIP. Only the queries the entry captures get fake addresses:
// those of a TUN go to a server its routes take, such as a public one, and not to one of the LAN it lets through.
type FakeIP struct {
	// Enabled answers the queries with fake addresses; without it the other fields are kept, and unused.
	Enabled bool `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	// Ranges are the networks the fake addresses are taken from, at most one per family, as 198.19.0.0/16; empty means
	// DefaultFakeIPRanges. Each address holds the domain it was last given to until it is given to another, the one
	// not asked for or connected to the longest; the smaller range bounds how many domains hold one at once, 65534
	// at most. A family without a range answers its queries with no address, as one ip leaves out does.
	Ranges []string `yaml:"ranges,omitempty" json:"ranges,omitempty"`
	// Filter are the domains answered by the servers, in the syntax of the domains of the rules: example.com, the domain
	// alone, *.example.com, those under it, and "*" for any characters, dots included; empty means DefaultFakeIPFilter.
	Filter []string `yaml:"filter,omitempty" json:"filter,omitempty"`
}

// DefaultFakeIPRanges are the ranges of an empty FakeIP.Ranges: blocks reserved for benchmarking and private networks,
// next to the default addresses of the TUN, 198.18.0.1/30 and fd00:6a77:7761::1/64.
var DefaultFakeIPRanges = []string{"198.19.0.0/16", "fd00:6a77:7761:1::/64"}

// DefaultFakeIPFilter is the filter of an empty FakeIP.Filter: the domains of local networks, of the checks of Windows
// that the network reaches the Internet, which asks an address of dns.msftncsi.com, of the time servers, and of the
// hosts of Tailscale's MagicDNS.
var DefaultFakeIPFilter = []string{
	"*.lan",
	"*.local",
	"*.localdomain",
	"*.localhost",
	"*.home.arpa",
	"*.internal",
	"*.msftncsi.com",
	"*.msftconnecttest.com",
	"*.ntp.org",
	"time.*.com",
	"*.ts.net",
}

// DefaultTUNAddresses are the addresses of the TUN of an empty TUN.Addresses, those of tun.DefaultConfig.
var DefaultTUNAddresses = []string{"198.18.0.1/30", "fd00:6a77:7761::1/64"}

// FakeIPRanges are the ranges of f, which Validate checked, or DefaultFakeIPRanges; nil when f is not enabled.
func (f FakeIP) FakeIPRanges() []netip.Prefix {
	if !f.Enabled {
		return nil
	}
	return networks(orDefault(f.Ranges, DefaultFakeIPRanges))
}

// FakeIPFilter are the domains of f answered by the servers: those of Filter or DefaultFakeIPFilter, then the domains
// of noProxy, as rule domains, and hosts, in lower case, without repeats.
func (f FakeIP) FakeIPFilter(noProxy, hosts []string) []string {
	filter := slices.Clone(orDefault(f.Filter, DefaultFakeIPFilter))
	for _, entry := range noProxy {
		filter = append(filter, noProxyDomains(entry)...)
	}
	filter = append(filter, hosts...)
	for i, domain := range filter {
		filter[i] = strings.ToLower(domain)
	}
	slices.Sort(filter)
	return slices.Compact(filter)
}

// noProxyDomains are the domains of a no_proxy entry as the rules write them: example.com matches the domain and those
// under it, .example.com and *.example.com those under it, as package hostmatcher reads them; an IP, a CIDR and "*" are
// none, and neither is a pattern the rules cannot write. The port of an entry is left out.
func noProxyDomains(entry string) []string {
	host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(entry)), ".")
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = strings.TrimSuffix(h, ".")
	}
	if host == "" || host == "*" {
		return nil
	}
	if _, err := netip.ParsePrefix(host); err == nil {
		return nil
	}
	if _, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return nil
	}
	var domains []string
	switch {
	case strings.HasPrefix(host, "*."):
		domains = []string{host}
	case strings.HasPrefix(host, "."):
		domains = []string{"*" + host}
	default:
		domains = []string{host, "*." + host}
	}
	return slices.DeleteFunc(domains, func(domain string) bool { return rule.CheckDomain(domain) != nil })
}

// networks parses each prefix of list, skipping any that does not parse.
func networks(list []string) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, text := range list {
		if prefix, err := netip.ParsePrefix(text); err == nil {
			prefixes = append(prefixes, prefix)
		}
	}
	return prefixes
}
