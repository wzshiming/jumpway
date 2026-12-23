package config

import (
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"

	"github.com/wzshiming/jumpway/plugin"
	"github.com/wzshiming/netflow/rule"
)

// validateIP checks the global ip settings.
func validateIP(prefix string, ip IP) error {
	if ip.DisableIPv4 && ip.DisableIPv6 {
		return fmt.Errorf("%s.disable_ipv4 and %s.disable_ipv6 cannot both be set: no address would be left", prefix, prefix)
	}
	return nil
}

// ipFamily is an IP family, IPv4 or IPv6, as the ip settings name it.
type ipFamily struct {
	// name is IPv4 or IPv6.
	name string
	// setting is the ip setting that leaves the family out.
	setting string
	// peerBits is the longest prefix whose subnet holds a usable address besides the TUN's own.
	peerBits int
}

var (
	familyIPv4 = ipFamily{name: "IPv4", setting: "ip.disable_ipv4", peerBits: 30}
	familyIPv6 = ipFamily{name: "IPv6", setting: "ip.disable_ipv6", peerBits: 126}
)

// familyOf is IPv4 when is4 is set, IPv6 otherwise.
func familyOf(is4 bool) ipFamily {
	if is4 {
		return familyIPv4
	}
	return familyIPv6
}

// disables reports whether ip leaves out family.
func (ip IP) disables(family ipFamily) bool {
	if family == familyIPv4 {
		return ip.DisableIPv4
	}
	return ip.DisableIPv6
}

// validateTUN checks the global tun settings: an address of a family ip keeps, and for the mixed stack one with a peer, is among them.
func validateTUN(prefix string, tun TUN, ip IP, plugins []plugin.Plugin, mode string) error {
	if strings.TrimSpace(tun.Name) != tun.Name || strings.ContainsAny(tun.Name, "/\\") {
		return fmt.Errorf("%s.name %q must not contain slashes nor start or end with whitespace", prefix, tun.Name)
	}
	seen := make(map[ipFamily]bool, 2)
	// kept tells whether an address is of a family ip keeps, and peered whether such an address's subnet holds another
	// usable address, a peer the mixed stack needs; the default addresses are of both families, each with a peer.
	kept := len(tun.Addresses) == 0
	peered := kept
	for index, address := range tun.Addresses {
		prefixed, err := netip.ParsePrefix(address)
		if err != nil || prefixed.Addr().Zone() != "" {
			return fmt.Errorf("%s.addresses[%d] %q must be an address with its prefix length, as 198.18.0.1/30", prefix, index, address)
		}
		// An IPv4-mapped address counts as IPv6 here, as ParsePrefix keeps it one.
		family := familyOf(!prefixed.Addr().Is6())
		if seen[family] {
			return fmt.Errorf("%s.addresses[%d] %q is the second address of its family, one per family is allowed", prefix, index, address)
		}
		seen[family] = true
		if ip.disables(family) {
			continue
		}
		kept = true
		if prefixed.Bits() <= family.peerBits {
			peered = true
		}
	}
	if !kept {
		// Every address is of the family left out, so the other one is kept.
		left, other := familyIPv4, familyIPv6
		if ip.DisableIPv6 {
			left, other = familyIPv6, familyIPv4
		}
		return fmt.Errorf("%s.addresses has no %s address, the one family %s keeps: the TUN would refuse every flow it captures", prefix, other.name, left.setting)
	}
	if tun.MTU != 0 && (tun.MTU < 1280 || tun.MTU > 65535) {
		return fmt.Errorf("%s.mtu %d is out of range (1280-65535)", prefix, tun.MTU)
	}
	if err := checkEnum(prefix+".stack", tun.Stack, "", TUNStackGVisor, TUNStackMixed); err != nil {
		return fmt.Errorf("%w (gvisor or mixed)", err)
	}
	if tun.Stack == TUNStackMixed && !peered {
		return fmt.Errorf("%s.stack %q needs an address of a family ip keeps whose subnet holds another, as an IPv4 one of /30 or wider or an IPv6 one of /126 or wider; stack %q needs none", prefix, tun.Stack, TUNStackGVisor)
	}
	return validateRules(prefix, tun.Rules, tun.Sets, plugins, TUNDefaultRules(mode, plugins))
}

// validateTPROXY checks the global tproxy settings: the backend, the rules as tproxy parses them and the sets they name.
func validateTPROXY(prefix string, tproxy TPROXY, ip IP, plugins []plugin.Plugin, mode string) error {
	if err := checkEnum(prefix+".backend", tproxy.Backend, "", TPROXYBackendPF, TPROXYBackendIPTables, TPROXYBackendNFTables, TPROXYBackendWinDivert); err != nil {
		return err
	}
	return validateRules(prefix, tproxy.Rules, tproxy.Sets, plugins, TPROXYDefaultRules(mode, ip, plugins))
}

// noProxyPlaceholder stands for the networks of the set no_proxy while the rules are checked, which the config does not know:
// 100::/64, the discard prefix, which no rule names; fakeIPPlaceholders for those of fake_ip, the default ranges of
// both families, as the rules may be checked before fake IP is turned on; tunAddressesPlaceholders for those of
// tun_addresses, the TUN's default addresses.
var (
	noProxyPlaceholder       = netip.MustParsePrefix("100::/64")
	fakeIPPlaceholders       = []netip.Prefix{netip.MustParsePrefix("198.19.0.0/16"), netip.MustParsePrefix("fd00:6a77:7761:1::/64")}
	tunAddressesPlaceholders = TUNAddressHosts(nil)
)

// validateRules checks the rules of the TUN or the TPROXY entry, as github.com/wzshiming/netflow/rule parses and checks them, and the
// sets they name: a rule that does not parse, names a set neither sets nor one of plugins has, or is never reached, and rules
// that capture nothing. The entry takes them as they are written, or else defaults, which are checked the same way.
func validateRules(prefix string, rules []string, sets map[string][]string, plugins []plugin.Plugin, defaults []string) error {
	resolved, err := resolveRuleSets(prefix, sets, plugins)
	if err != nil {
		return err
	}
	parsed := make([]rule.Rule, 0, len(rules))
	for index, text := range rules {
		r, err := rule.Parse(text)
		if err != nil {
			return fmt.Errorf("%s.rules[%d]: %w", prefix, index, err)
		}
		for _, name := range slices.Concat(r.Sets, r.SourceSets) {
			if _, ok := resolved[name]; !ok && name != rule.Reserved {
				return fmt.Errorf("%s.rules[%d] %q names the set %q, which sets has not", prefix, index, text, name)
			}
		}
		parsed = append(parsed, r)
	}
	if len(parsed) != 0 {
		if err := rule.Check(parsed, resolved); err != nil {
			return fmt.Errorf("%s.rules: %w", prefix, err)
		}
		return nil
	}
	for _, text := range defaults {
		r, err := rule.Parse(text)
		if err != nil {
			return fmt.Errorf("%s: the default rule %q: %w", prefix, text, err)
		}
		parsed = append(parsed, r)
	}
	if err := rule.Check(Reachable(parsed, resolved), resolved); err != nil {
		return fmt.Errorf("%s: the default rules: %w", prefix, err)
	}
	return nil
}

// validateNetworks checks that every entry is an IP or a CIDR.
func validateNetworks(prefix string, list []string) error {
	for index, entry := range list {
		if _, err := ParseNetwork(entry); err != nil {
			return fmt.Errorf("%s[%d] %q must be an IP or a CIDR", prefix, index, entry)
		}
	}
	return nil
}

// validateCapture checks the transparent proxy: its preset, see Capture.Mode; the rule it names need not exist, as
// one that cannot carry the transparent proxy turns it off. The rules of the entries are checked with their sections.
func validateCapture(prefix string, conf *Config, plugins []plugin.Plugin) error {
	capture := conf.Capture
	if capture.Mode != "" && !slices.Contains(CapturePresetNames, capture.Mode) {
		return fmt.Errorf("%s.mode %q is not one of %s", prefix, capture.Mode, strings.Join(CapturePresetNames, ", "))
	}
	if strings.TrimSpace(capture.Rule) != capture.Rule {
		return fmt.Errorf("%s.rule %q must not start or end with whitespace", prefix, capture.Rule)
	}
	return nil
}

// resolveRuleSets returns sets, those of plugins it has none of the name of, no_proxy, fake_ip, tun_addresses, public_ipv4 and public_ipv6, as the rules of an entry
// name them, checking each.
func resolveRuleSets(prefix string, sets map[string][]string, plugins []plugin.Plugin) (rule.Sets, error) {
	resolved := rule.Sets{NoProxySet: {noProxyPlaceholder}, FakeIPSet: fakeIPPlaceholders, TUNAddressesSet: tunAddressesPlaceholders}
	for name, prefixes := range PublicSets() {
		resolved[name] = prefixes
	}
	for _, name := range slices.Sorted(maps.Keys(sets)) {
		if name == NoProxySet || name == FakeIPSet || name == TUNRoutesSet || name == TUNAddressesSet || name == PublicIPv4Set || name == PublicIPv6Set {
			return nil, fmt.Errorf("%s.sets: %q is a word of the rules and cannot be defined", prefix, name)
		}
		if err := rule.CheckName(name); err != nil {
			return nil, fmt.Errorf("%s.sets: %w", prefix, err)
		}
		if len(sets[name]) == 0 {
			return nil, fmt.Errorf("%s.sets.%s has no IP or CIDR", prefix, name)
		}
		if err := validateNetworks(prefix+".sets."+name, sets[name]); err != nil {
			return nil, err
		}
		for _, entry := range sets[name] {
			network, _ := ParseNetwork(entry)
			resolved[name] = append(resolved[name], network)
		}
	}
	// The sets of the plugins, unless sets has one of the name.
	for name, list := range plugin.Sets(nil, plugins) {
		if _, ok := resolved[name]; !ok {
			for _, entry := range list {
				network, _ := ParseNetwork(entry)
				resolved[name] = append(resolved[name], network)
			}
		}
	}
	if err := resolved.Check(); err != nil {
		return nil, fmt.Errorf("%s.sets: %w", prefix, err)
	}
	return resolved, nil
}
