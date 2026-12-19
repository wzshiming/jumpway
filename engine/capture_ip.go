package engine

import (
	"net/netip"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/netflow/rule"
)

// The addresses of a family kept out that the packet filter of the TPROXY entry refuses the connections to, see
// refuseFamilies: those of the hosts of the Internet, the unicast addresses of IPv4, 0.0.0.0 to 223.255.255.255, and
// the global unicast ones of IPv6. The rest are those the rules mostly let through, and are refused as before.
var (
	refusedIPv4 = netset.PrefixesOf(netip.MustParsePrefix("0.0.0.0/1"), netip.MustParsePrefix("128.0.0.0/2"), netip.MustParsePrefix("192.0.0.0/3"))
	refusedIPv6 = netset.PrefixesOf(netip.MustParsePrefix("2000::/3"))
)

// refusedLimit is the most networks a rule refuseFamilies adds names: a rule of more is not added.
const refusedLimit = 128

// refusedWidths are the lengths the networks the rules let through are widened to, of IPv4 and of IPv6, for a rule
// refuseFamilies adds to leave them out within refusedLimit: as they are first.
var refusedWidths = [...][2]int{{32, 128}, {24, 64}, {16, 48}, {12, 32}, {8, 16}}

// refuseFamilies is rules, which name the sets of sets, with a rule before each of them that captures TCP connections
// whatever they carry, which rejects those of them to the addresses of the family ip keeps out. The packet filter of
// the TPROXY entry refuses such a connection itself, before its handshake, and its client goes on to an address of the
// other family at once, as it does with a TUN. The entry cannot: the filter hands it a connection once it is
// established, which it can only reset, see tunproxy.Options.NoIPv6, and most clients take that for a failure of the
// server rather than of the address. A client with an address of the family from elsewhere than the DNS of the entry,
// a cache or a DNS the capture does not see, then never reached its server.
//
// The rule added matches no more than the rule it comes before, so that it refuses no connection the rules do not
// capture: it has its sources, its ports but 53, that of the DNS servers, and its destinations among refusedIPv4 or
// refusedIPv6. It leaves out the destinations a rule before lets through that the filter does not match itself, the
// narrow ones and those of a rule that sniffs, see tproxy.Config: a reject rule that matched one of them would be
// left to the entry as well. For the same reason none is added after a rule that lets a protocol or a domain through
// at every address, or at those of the machine itself. The datagrams, which have no handshake, are dropped by the
// entry as before.
func refuseFamilies(rules []rule.Rule, sets rule.Sets, ip config.IP) []rule.Rule {
	var refused netset.Prefixes
	switch {
	case ip.DisableIPv4:
		refused = refusedIPv4
	case ip.DisableIPv6:
		refused = refusedIPv6
	default:
		return rules
	}
	resolved, err := rule.Resolve(rules, sets)
	if err != nil {
		// Rules that name a set they do not have are not installed, see config.Validate.
		return rules
	}
	out := make([]rule.Rule, 0, len(rules)+2)
	// passed are the destinations the rules so far leave the entry to let through.
	var passed netset.Prefixes
	for i, r := range resolved {
		switch {
		case r.Action == rule.Pass && r.Sniffs():
			// The addresses of the machine itself are not known here, so that @local stands for every address as well.
			if r.AnyDestination() || len(r.Domains) != 0 || r.Local {
				return config.Reachable(append(out, rules[i:]...), sets)
			}
			passed = passed.Union(unmapped(r.Destinations))
		case r.Action == rule.Pass:
			passed = passed.Union(unmapped(narrow(r.Destinations)))
		case r.Action == rule.Capture && !r.Sniffs() && r.Network.Matches(rule.TCP):
			if refusal, ok := refusalOf(rules[i], r, refused, passed); ok {
				out = append(out, refusal)
			}
		}
		out = append(out, rules[i])
	}
	return config.Reachable(out, sets)
}

// refusalOf is the rule that rejects the TCP connections the capture rule r captures to the addresses of refused but
// those of passed, see refuseFamilies; resolved is r with the networks of its sets. ok is false when there is none:
// r captures no such connection, or telling them apart would take more than refusedLimit networks.
func refusalOf(r, resolved rule.Rule, refused, passed netset.Prefixes) (_ rule.Rule, ok bool) {
	ports := netset.PortsOf(rule.PortRange{First: 1, Last: 65535})
	if len(r.Ports) != 0 {
		ports = netset.PortsOf(r.Ports...)
	}
	ports = ports.Difference(netset.PortsOf(rule.PortRange{First: 53, Last: 53}))
	if ports.IsEmpty() {
		return rule.Rule{}, false
	}
	if len(resolved.Sources) != 0 && unmapped(resolved.Sources).Intersection(netset.Families(refused.Prefixes())).IsEmpty() {
		// From the other family alone, r captures no connection of this one.
		return rule.Rule{}, false
	}
	if !resolved.AnyDestination() {
		// The addresses of the machine itself that r captures with @local are not known here.
		refused = refused.Intersection(unmapped(resolved.Destinations))
	}
	for _, width := range refusedWidths {
		destinations := refused.Difference(widened(passed, width[0], width[1])).Prefixes()
		if len(destinations) == 0 {
			return rule.Rule{}, false
		}
		if len(destinations) <= refusedLimit {
			return rule.Rule{
				Action: rule.Reject, Network: rule.TCP, Ports: ports.Ranges(), Destinations: destinations,
				SourcePorts: r.SourcePorts, Sources: r.Sources, SourceSets: r.SourceSets,
			}, true
		}
	}
	return rule.Rule{}, false
}

// narrow are the networks of prefixes the packet filter does not match for a rule that lets the traffic through,
// which the entry lets through itself: the IPv4 ones longer than /16 and the IPv6 ones longer than /48, as
// tproxy.Config tells.
func narrow(prefixes []netip.Prefix) []netip.Prefix {
	var kept []netip.Prefix
	for _, p := range prefixes {
		p, ok := netset.UnmapPrefix(p)
		if !ok || !p.IsValid() {
			continue
		}
		if p.Addr().Is4() && p.Bits() > 16 || p.Addr().Is6() && p.Bits() > 48 {
			kept = append(kept, p)
		}
	}
	return kept
}

// unmapped is the set of the addresses of prefixes, the IPv4 ones mapped into IPv6 taken for IPv4.
func unmapped(prefixes []netip.Prefix) netset.Prefixes {
	kept := make([]netip.Prefix, 0, len(prefixes))
	for _, p := range prefixes {
		if p, ok := netset.UnmapPrefix(p); ok && p.IsValid() {
			kept = append(kept, p)
		}
	}
	return netset.PrefixesOf(kept...)
}

// widened is set with its networks longer than bits4, of IPv4, or bits6, of IPv6, cut to that length.
func widened(set netset.Prefixes, bits4, bits6 int) netset.Prefixes {
	prefixes := set.Prefixes()
	for i, p := range prefixes {
		bits := bits6
		if p.Addr().Is4() {
			bits = bits4
		}
		if p.Bits() > bits {
			prefixes[i] = netip.PrefixFrom(p.Addr(), bits).Masked()
		}
	}
	return netset.PrefixesOf(prefixes...)
}
