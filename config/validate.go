package config

import (
	"fmt"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"unicode"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/shadowsocks"
	_ "github.com/wzshiming/shadowsocks/init"
)

// Validate checks conf as a whole, returning the first problem found. The messages name the offending field, as
// rules[0].listen.port, and are shown to the user.
func Validate(conf *Config) error {
	if conf == nil {
		return fmt.Errorf("config is nil")
	}
	if err := checkPortRange("web_ui.port", conf.WebUI.Port); err != nil {
		return err
	}
	if _, err := conf.IPLocation.Settings(""); err != nil {
		return err
	}
	if err := conf.validateProxyRule("ip_location.download_rule", conf.IPLocation.DownloadRule); err != nil {
		return err
	}
	if err := validateUDP("udp", conf.UDP); err != nil {
		return err
	}
	if err := validateDNS("dns", conf.DNS, conf.IP); err != nil {
		return err
	}
	if err := conf.validateProxyRule("dns.rule", conf.DNS.Rule); err != nil {
		return err
	}
	if err := validateIP("ip", conf.IP); err != nil {
		return err
	}
	if err := validateTUN("tun", conf.TUN, conf.IP); err != nil {
		return err
	}
	if err := validateTPROXY("tproxy", conf.TPROXY); err != nil {
		return err
	}
	if err := validateCapture("capture", conf.Capture); err != nil {
		return err
	}
	names := make(map[string]struct{}, len(conf.Rules))
	addresses := listenAddresses{webUI: conf.WebUI, rules: make(map[string]string, len(conf.Rules))}
	for i, rule := range conf.Rules {
		if err := validateRuleName(i, rule.Name, names); err != nil {
			return err
		}
		if err := validateRule(i, rule); err != nil {
			return err
		}
		if err := addresses.claim(i, rule); err != nil {
			return err
		}
	}
	return nil
}

// ruleField names a field of the rule at index i, as rules[0].listen.
func ruleField(i int, field string) string {
	return fmt.Sprintf("rules[%d].%s", i, field)
}

// checkPortRange fails when port, the value of field, does not fit in 16 bits.
func checkPortRange(field string, port uint32) error {
	if port > 65535 {
		return fmt.Errorf("%s %d is out of range (0-65535)", field, port)
	}
	return nil
}

// validateRuleName checks the name of the rule at index i, which must be set, free of "/" and not in names, and
// adds it to names.
func validateRuleName(i int, name string, names map[string]struct{}) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%s is empty", ruleField(i, "name"))
	}
	if strings.Contains(name, "/") {
		return fmt.Errorf("%s %q must not contain \"/\"", ruleField(i, "name"), name)
	}
	if _, ok := names[name]; ok {
		return fmt.Errorf("duplicate rule name %q", name)
	}
	names[name] = struct{}{}
	return nil
}

// validateRule checks the listen and forward sides of the rule at index i on their own.
func validateRule(i int, rule Rule) error {
	listen, forward := ruleField(i, "listen"), ruleField(i, "forward")
	if err := checkPortRange(listen+".port", rule.Listen.Port); err != nil {
		return err
	}
	if err := checkPortRange(forward+".port", rule.Forward.Port); err != nil {
		return err
	}
	if rule.Forward.Host != "" && rule.Forward.IsProxy() {
		return fmt.Errorf("%s.host is set but port is 0", forward)
	}
	if err := validateProtocols(listen, rule.Listen, rule.Forward.IsProxy()); err != nil {
		return err
	}
	if err := validateCredentials(listen, rule.Listen); err != nil {
		return err
	}
	if err := validateVirtual(listen, rule.Listen.Virtual, rule.Listen.Host, rule.Listen.Port, rule.Listen.Way); err != nil {
		return err
	}
	if err := validateVirtual(forward, rule.Forward.Virtual, rule.Forward.Host, rule.Forward.Port, rule.Forward.Way); err != nil {
		return err
	}
	if rule.Listen.Virtual != "" && rule.Listen.Virtual == rule.Forward.Virtual {
		return fmt.Errorf("%s.virtual %q loops back to its own listener", forward, rule.Forward.Virtual)
	}
	if err := validateWay(listen+".way", rule.Listen.Way); err != nil {
		return err
	}
	return validateWay(forward+".way", rule.Forward.Way)
}

// listenAddresses records the rule bound to each address this machine listens on, so that no two enabled rules, nor
// a rule and the web UI, share one.
type listenAddresses struct {
	webUI Address
	rules map[string]string
}

// claim takes the listen address of the rule at index i, unless the rule is disabled, remote or has no address.
func (a listenAddresses) claim(i int, rule Rule) error {
	if rule.Disabled || rule.Listen.Remote() || (rule.Listen.Port == 0 && rule.Listen.Virtual == "") {
		return nil
	}
	address := rule.Listen.Address()
	if name, ok := a.rules[address]; ok {
		return fmt.Errorf("%s address %s is already used by rule %q", ruleField(i, "listen"), address, name)
	}
	if a.webUI.Port != 0 && address == a.webUI.String() {
		return fmt.Errorf("%s address %s is already used by web_ui", ruleField(i, "listen"), address)
	}
	a.rules[address] = rule.Name
	return nil
}

// validateProtocols checks the shared credentials of a listener and its protocol list, which only proxy rules use.
func validateProtocols(prefix string, listen Listen, proxy bool) error {
	if strings.Contains(listen.Username, ":") {
		return fmt.Errorf("%s.username %q must not contain \":\"", prefix, listen.Username)
	}
	if listen.Cipher != "" && !shadowsocks.IsCipher(listen.Cipher) {
		return fmt.Errorf("%s.cipher %q is unsupported", prefix, listen.Cipher)
	}
	if !proxy {
		switch {
		case listen.Username != "":
			return fmt.Errorf("%s.username is only used by proxy rules", prefix)
		case listen.Cipher != "":
			return fmt.Errorf("%s.cipher is only used by proxy rules", prefix)
		case len(listen.Protocols) != 0:
			return fmt.Errorf("%s.protocols is only used by proxy rules", prefix)
		}
	}
	types := make(map[string]bool, len(listen.Protocols))
	for index, protocol := range listen.Protocols {
		field := fmt.Sprintf("%s.protocols[%d]", prefix, index)
		switch protocol.Type {
		case ProtocolHTTP, ProtocolSOCKS5, ProtocolSOCKS4, ProtocolSSH, ProtocolShadowsocks:
		default:
			return fmt.Errorf("%s.type %q is unknown", field, protocol.Type)
		}
		if types[protocol.Type] {
			return fmt.Errorf("%s.type %q is duplicated", field, protocol.Type)
		}
		types[protocol.Type] = true
		if strings.Contains(protocol.Username, ":") {
			return fmt.Errorf("%s.username %q must not contain \":\"", field, protocol.Username)
		}
		if protocol.Cipher != "" && protocol.Type != ProtocolShadowsocks {
			return fmt.Errorf("%s.cipher is only used by ss", field)
		}
		if protocol.Cipher != "" && !shadowsocks.IsCipher(protocol.Cipher) {
			return fmt.Errorf("%s.cipher %q is unsupported", field, protocol.Cipher)
		}
	}
	if len(listen.Protocols) != 0 && listen.Cipher != "" && !types[ProtocolShadowsocks] {
		return fmt.Errorf("%s.cipher is set but protocols has no ss", prefix)
	}
	return nil
}

// validateCredentials checks that every served scheme, with the shared credentials filled in, has what its password
// needs: a cipher for ss, a username for the others. The error names the field the user set.
func validateCredentials(prefix string, listen Listen) error {
	explicit := len(listen.Protocols) != 0
	// The shared password may serve ss alone, leaving the other schemes unauthenticated as before.
	sharedForSS := !explicit && listen.Cipher != ""
	for _, protocol := range listen.Protocols {
		if protocol.Type == ProtocolShadowsocks && protocol.Password == "" {
			sharedForSS = true
		}
	}
	for index, scheme := range listen.Schemes() {
		var raw Protocol
		if explicit {
			raw = listen.Protocols[index]
		}
		field := fmt.Sprintf("%s.protocols[%d]", prefix, index)
		if scheme.Type == ProtocolShadowsocks {
			switch {
			case scheme.Cipher == "":
				return fmt.Errorf("%s.cipher is empty", field)
			case scheme.Password != "":
			case raw.Cipher != "":
				return fmt.Errorf("%s.cipher is set but password is empty", field)
			default:
				return fmt.Errorf("%s.cipher is set but password is empty", prefix)
			}
			continue
		}
		switch {
		case scheme.Password == "" || scheme.Username != "":
		case raw.Password != "":
			return fmt.Errorf("%s.password is set but username is empty", field)
		case !sharedForSS:
			return fmt.Errorf("%s.password is set but username is empty", prefix)
		}
	}
	return nil
}

// validateVirtual checks the in-process channel of a listen or forward side, which takes no host, port or way.
func validateVirtual(prefix, virtual, host string, port uint32, way []bridgeconfig.Node) error {
	if virtual == "" {
		return nil
	}
	if strings.ContainsFunc(virtual, unicode.IsSpace) || strings.Contains(virtual, "/") {
		return fmt.Errorf("%s.virtual %q must not contain whitespace or \"/\"", prefix, virtual)
	}
	if host != "" {
		return fmt.Errorf("%s.virtual must not be combined with host", prefix)
	}
	if port != 0 {
		return fmt.Errorf("%s.virtual must not be combined with port", prefix)
	}
	if len(way) != 0 {
		return fmt.Errorf("%s.virtual must not be combined with way", prefix)
	}
	return nil
}

// validateUDP checks the global udp settings.
func validateUDP(prefix string, udp UDP) error {
	switch udp.Mode {
	case "", UDPModeProxy, UDPModeDirect, UDPModeBlock:
	default:
		return fmt.Errorf("%s.mode %q is unknown", prefix, udp.Mode)
	}
	switch udp.NAT {
	case "", NATFullCone, NATSymmetric:
	default:
		return fmt.Errorf("%s.nat %q is unknown", prefix, udp.NAT)
	}
	return nil
}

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

// validateProxyRule checks that name, the value of field, is empty or names a proxy rule.
func (c *Config) validateProxyRule(field, name string) error {
	if name == "" {
		return nil
	}
	rule, ok := c.RuleNamed(name)
	if !ok {
		return fmt.Errorf("%s %q is not a rule", field, name)
	}
	if !rule.Forward.IsProxy() {
		return fmt.Errorf("%s %q forwards to a fixed target, not a proxy rule", field, name)
	}
	return nil
}

// validateWay checks that every hop of way lists proxy URLs, each with a scheme.
func validateWay(prefix string, way []bridgeconfig.Node) error {
	for nodeIndex, node := range way {
		if len(node.LB) == 0 {
			return fmt.Errorf("%s[%d] has no proxy URL", prefix, nodeIndex)
		}
		for _, proxyURL := range node.LB {
			if strings.TrimSpace(proxyURL) == "" {
				return fmt.Errorf("%s[%d] contains an empty proxy URL", prefix, nodeIndex)
			}
			parsedURL, err := url.Parse(proxyURL)
			if err != nil {
				return fmt.Errorf("%s[%d]: invalid proxy URL %q: %w (e.g. socks5://host:1080)", prefix, nodeIndex, proxyURL, err)
			}
			if parsedURL.Scheme == "" {
				return fmt.Errorf("%s[%d]: proxy URL %q has no scheme (e.g. socks5://host:1080)", prefix, nodeIndex, proxyURL)
			}
		}
	}
	return nil
}

// validateTUN checks the global tun settings: an address of a family ip keeps, and for the mixed stack one with a peer, is among them.
func validateTUN(prefix string, tun TUN, ip IP) error {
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
	switch tun.Stack {
	case "", TUNStackGVisor:
	case TUNStackMixed:
		if !peered {
			return fmt.Errorf("%s.stack %q needs an address of a family ip keeps whose subnet holds another, as an IPv4 one of /30 or wider or an IPv6 one of /126 or wider", prefix, tun.Stack)
		}
	default:
		return fmt.Errorf("%s.stack %q is unknown (gvisor or mixed)", prefix, tun.Stack)
	}
	return validateRules(prefix, tun.Rules, tun.Sets)
}

// validateTPROXY checks the global tproxy settings: the backend, the rules as tproxy parses them and the sets they name.
func validateTPROXY(prefix string, tproxy TPROXY) error {
	switch tproxy.Backend {
	case "", TPROXYBackendPF, TPROXYBackendIPTables, TPROXYBackendNFTables, TPROXYBackendWinDivert:
	default:
		return fmt.Errorf("%s.backend %q is unknown", prefix, tproxy.Backend)
	}
	return validateRules(prefix, tproxy.Rules, tproxy.Sets)
}

// noProxyPlaceholder stands for the networks of the set no_proxy while the rules are checked, which the config does not know:
// 100::/64, the discard prefix, which no rule names.
var noProxyPlaceholder = netip.MustParsePrefix("100::/64")

// validateRules checks the rules of the TUN or the TPROXY entry, as github.com/wzshiming/netflow/rule parses and checks them, and the
// sets they name: a rule that does not parse, names a set sets has not, or is never reached, and rules that capture nothing.
func validateRules(prefix string, rules []string, sets map[string][]string) error {
	resolved := rule.Sets{NoProxySet: {noProxyPlaceholder}}
	for _, name := range slices.Sorted(maps.Keys(sets)) {
		if name == NoProxySet {
			return fmt.Errorf("%s.sets: %q is a word of the rules and cannot be defined", prefix, name)
		}
		if err := rule.CheckName(name); err != nil {
			return fmt.Errorf("%s.sets: %w", prefix, err)
		}
		if len(sets[name]) == 0 {
			return fmt.Errorf("%s.sets.%s has no IP or CIDR", prefix, name)
		}
		if err := validateNetworks(prefix+".sets."+name, sets[name]); err != nil {
			return err
		}
		for _, entry := range sets[name] {
			network, _ := ParseNetwork(entry)
			resolved[name] = append(resolved[name], network)
		}
	}
	if err := resolved.Check(); err != nil {
		return fmt.Errorf("%s.sets: %w", prefix, err)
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
	if len(parsed) == 0 {
		return nil
	}
	if err := rule.Check(parsed, resolved); err != nil {
		return fmt.Errorf("%s.rules: %w", prefix, err)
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

// validateCapture checks the capture selection; the rule it names need not exist, as one that cannot carry the entry turns it off.
func validateCapture(prefix string, capture Capture) error {
	switch capture.Mode {
	case "":
		if capture.Rule != "" {
			return fmt.Errorf("%s.rule is set but mode is empty", prefix)
		}
		return nil
	case CaptureTUN, CaptureTPROXY:
	default:
		return fmt.Errorf("%s.mode %q is unknown (tun or tproxy)", prefix, capture.Mode)
	}
	if strings.TrimSpace(capture.Rule) == "" {
		return fmt.Errorf("%s.rule is empty", prefix)
	}
	return nil
}
