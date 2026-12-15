package config

import (
	"fmt"
	"net"
	"net/netip"
)

// validateDNS checks the global dns settings, whose servers, given as IPs, are of a family ip keeps.
func validateDNS(prefix string, dns DNS, ip IP) error {
	switch dns.Mode {
	case "", DNSModeTCP:
	case DNSModeUDP:
		if len(dns.Servers) != 0 || dns.Server != "" || dns.Rule != "" || dns.Direct || dns.Idle != 0 {
			return fmt.Errorf("%s.mode udp leaves the queries alone and takes no other %s setting: remove it to have JumpWay answer them", prefix, prefix)
		}
	default:
		return fmt.Errorf("%s.mode %q is unknown", prefix, dns.Mode)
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
