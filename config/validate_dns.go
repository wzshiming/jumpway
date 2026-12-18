package config

import (
	"fmt"
	"net"
	"net/netip"

	"github.com/wzshiming/netflow/rule"
)

// validateDNS checks the global dns settings, whose servers, given as IPs, are of a family ip keeps, whose fake
// addresses are out of the subnets of the addresses of tun, and whose hosts map domains to addresses.
func validateDNS(prefix string, dns DNS, ip IP, tun TUN) error {
	if err := validateFakeIP(prefix+".fake_ip", dns.FakeIP, tun); err != nil {
		return err
	}
	if err := validateHosts(prefix+".hosts", dns.Hosts); err != nil {
		return err
	}
	if dns.Rule != "" && dns.Direct {
		return fmt.Errorf("%s.rule and %s.direct cannot both be set", prefix, prefix)
	}
	if dns.Server != "" {
		if len(dns.Servers) != 0 {
			return fmt.Errorf("%s.server and %s.servers cannot both be set, list the server in %s.servers", prefix, prefix, prefix)
		}
		server, err := parseLegacyDNSServer(dns.Server)
		return checkDNSServer(prefix+".server", dns.Server, server, err, ip)
	}
	seen := make(map[DNSServer]int, len(dns.Servers))
	for i, text := range dns.Servers {
		name := fmt.Sprintf("%s.servers[%d]", prefix, i)
		server, err := ParseDNSServer(text)
		if err := checkDNSServer(name, text, server, err, ip); err != nil {
			return err
		}
		if first, ok := seen[server]; ok {
			return fmt.Errorf("%s %q repeats %s.servers[%d]", name, text, prefix, first)
		}
		seen[server] = i
	}
	return nil
}

// checkDNSServer checks text, a server of the dns settings named name, which parsed to server or failed with err.
func checkDNSServer(name, text string, server DNSServer, err error, ip IP) error {
	if err != nil {
		return fmt.Errorf("%s %q %w", name, text, err)
	}
	host, _, _ := net.SplitHostPort(server.Address)
	if addr, err := netip.ParseAddr(host); err == nil {
		if family := familyOf(addr.Unmap().Is4()); ip.disables(family) {
			return fmt.Errorf("%s %q is an %s address, the family %s leaves out", name, text, family.name, family.setting)
		}
	}
	return nil
}

// fakeIPExcluded are the blocks no fake address is taken from: those no route of a TUN reaches, see tun.DefaultExclude,
// and the IPv4 network 0.0.0.0/8.
var fakeIPExcluded = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("224.0.0.0/3"),
	netip.MustParsePrefix("::/8"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("ff00::/8"),
}

// validateFakeIP checks the fake_ip settings: ranges that are networks of at least four addresses, one per family, out
// of fakeIPExcluded, and filter domains the rules can write; and, once enabled, ranges, or the default ones, out of the
// subnets of the addresses of tun.
func validateFakeIP(prefix string, fake FakeIP, tun TUN) error {
	seen := make(map[ipFamily]bool, 2)
	for index, text := range fake.Ranges {
		name := fmt.Sprintf("%s.ranges[%d] %q", prefix, index, text)
		network, err := netip.ParsePrefix(text)
		if err != nil || network.Addr().Zone() != "" || network.Addr().Is4In6() {
			return fmt.Errorf("%s must be a network, as 198.19.0.0/16", name)
		}
		if network.Masked() != network {
			return fmt.Errorf("%s must be a network, as %s, without the bits of an address", name, network.Masked())
		}
		family := familyOf(network.Addr().Is4())
		if seen[family] {
			return fmt.Errorf("%s is the second range of its family, one per family is allowed", name)
		}
		seen[family] = true
		if network.Bits() > family.peerBits {
			return fmt.Errorf("%s holds too few addresses, an IPv4 range must be /30 or wider and an IPv6 one /126 or wider", name)
		}
		for _, excluded := range fakeIPExcluded {
			if excluded.Overlaps(network) {
				return fmt.Errorf("%s overlaps %s, whose addresses no route takes to the capture", name, excluded)
			}
		}
	}
	for index, domain := range fake.Filter {
		if err := rule.CheckDomain(domain); err != nil {
			return fmt.Errorf("%s.filter[%d] %q: %w", prefix, index, domain, err)
		}
	}
	if !fake.Enabled {
		return nil
	}
	for _, network := range fake.FakeIPRanges() {
		name := fmt.Sprintf("%s.ranges %s", prefix, network)
		if len(fake.Ranges) == 0 {
			name = fmt.Sprintf("the default range %s of %s.ranges", network, prefix)
		}
		for _, address := range orDefault(tun.Addresses, DefaultTUNAddresses) {
			if subnet, err := netip.ParsePrefix(address); err == nil && subnet.Masked().Overlaps(network) {
				return fmt.Errorf("%s overlaps the subnet of the TUN address %s: the TUN would keep its addresses for itself", name, address)
			}
		}
	}
	return nil
}
