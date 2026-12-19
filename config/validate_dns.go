package config

import (
	"fmt"
	"net"
	"net/netip"
	"strings"

	"github.com/wzshiming/netflow/rule"
)

// validateDNSServers checks texts, the servers of the field named prefix, as DNSGroup.Servers holds them: each parses,
// given as an IP is of a family ip keeps, and none repeats another.
func validateDNSServers(prefix string, texts []string, ip IP) error {
	seen := make(map[DNSServer]int, len(texts))
	for i, text := range texts {
		name := fmt.Sprintf("%s[%d]", prefix, i)
		server, err := ParseDNSServer(text)
		if err := checkDNSServer(name, text, server, err, ip); err != nil {
			return err
		}
		if first, ok := seen[server]; ok {
			return fmt.Errorf("%s %q repeats %s[%d]", name, text, prefix, first)
		}
		seen[server] = i
	}
	return nil
}

// validateDNSGroups checks the DNS of the field named prefix: each has a name of its own, as the entries and the rules
// name it, at most one is the default, its servers parse, as DNSGroup.Servers holds them, it goes through the way of a
// proxy rule, its own, or from this machine, and its hosts map domains to addresses; and tun.dns and tproxy.dns name
// one of them. The servers may be of any family, the ip settings being those of the TUN and TPROXY entries alone, but
// for those of a DNS the captured queries are answered by: the default one and those the entries name.
func (c *Config) validateDNSGroups(prefix string) error {
	names := make(map[string]int, len(c.DNS.Groups))
	defaultAt := -1
	for i, group := range c.DNS.Groups {
		field := fmt.Sprintf("%s[%d]", prefix, i)
		switch {
		case group.Name == "":
			return fmt.Errorf("%s.name is empty", field)
		case strings.TrimSpace(group.Name) != group.Name:
			return fmt.Errorf("%s.name %q must not start or end with whitespace", field, group.Name)
		}
		if first, ok := names[group.Name]; ok {
			return fmt.Errorf("%s.name %q repeats %s[%d].name", field, group.Name, prefix, first)
		}
		names[group.Name] = i
		if group.Default {
			if defaultAt >= 0 {
				return fmt.Errorf("%s.default is set, as %s[%d].default is: one DNS is the default", field, prefix, defaultAt)
			}
			defaultAt = i
		}
		// The servers of a DNS the captured queries are answered by keep to the families of the capture.
		family := IP{}
		if group.Default || group.Name == c.TUN.DNS || group.Name == c.TPROXY.DNS {
			family = c.IP
		}
		if err := validateDNSServers(field+".servers", group.Servers, family); err != nil {
			return err
		}
		if group.Rule != "" && group.Direct {
			return fmt.Errorf("%s.rule and %s.direct cannot both be set", field, field)
		}
		if err := c.validateProxyRule(field+".rule", group.Rule); err != nil {
			return err
		}
		if err := validateHosts(field+".hosts", group.Hosts); err != nil {
			return err
		}
		for j, file := range group.HostsFiles {
			if err := c.validateDownload(fmt.Sprintf("%s.hosts_files[%d]", field, j), file.DownloadRule, file.DownloadDirect); err != nil {
				return err
			}
		}
		if _, err := group.HostsList(""); err != nil {
			return fmt.Errorf("%s.%w", field, err)
		}
	}
	for _, entry := range []struct{ field, name string }{{"tun.dns", c.TUN.DNS}, {"tproxy.dns", c.TPROXY.DNS}} {
		if _, ok := names[entry.name]; entry.name != "" && !ok {
			return fmt.Errorf("%s %q is not the name of a DNS of dns.groups", entry.field, entry.name)
		}
	}
	return nil
}

// validateRuleDNS checks forward.dns of the rule at index i: empty, or the name of a DNS with servers, for a rule that
// dials its targets rather than an in-process channel.
func (c *Config) validateRuleDNS(i int, rule Rule) error {
	name := rule.Forward.DNS
	if name == "" {
		return nil
	}
	field := ruleField(i, "forward.dns")
	group, ok := c.DNSGroupNamed(name)
	switch {
	case !ok:
		return fmt.Errorf("%s %q is not the name of a DNS of dns.groups", field, name)
	case len(group.Servers) == 0:
		// Without servers a DNS asks the server a captured query was sent to, which a rule's dial has none of.
		return fmt.Errorf("%s %q names a DNS without servers, which asks the server each captured query was sent to: list servers in it", field, name)
	}
	if rule.Forward.Virtual != "" {
		return fmt.Errorf("%s %q is set, but the rule forwards to the in-process channel %q and dials no domain", field, name, rule.Forward.Virtual)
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
