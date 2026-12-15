package config

import (
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"unicode"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/routing"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/shadowsocks"
	_ "github.com/wzshiming/shadowsocks/init"
)

func Validate(conf *Config) error {
	if conf == nil {
		return fmt.Errorf("config is nil")
	}
	if conf.WebUI.Port > 65535 {
		return fmt.Errorf("web_ui.port %d is out of range (0-65535)", conf.WebUI.Port)
	}
	if _, err := conf.IPLocation.Settings(""); err != nil {
		return err
	}
	if err := conf.validateDownloadRule(); err != nil {
		return err
	}
	if err := validateUDP("udp", conf.UDP); err != nil {
		return err
	}
	if err := validateDNS("dns", conf.DNS, conf.IP); err != nil {
		return err
	}
	if err := conf.validateDNSRule(); err != nil {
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
	if err := conf.validateRoute(); err != nil {
		return err
	}
	names := make(map[string]struct{}, len(conf.Rules))
	addresses := make(map[string]string, len(conf.Rules))
	for ruleIndex, rule := range conf.Rules {
		if strings.TrimSpace(rule.Name) == "" {
			return fmt.Errorf("rules[%d].name is empty", ruleIndex)
		}
		if strings.Contains(rule.Name, "/") {
			return fmt.Errorf("rules[%d].name %q must not contain \"/\"", ruleIndex, rule.Name)
		}
		if _, ok := names[rule.Name]; ok {
			return fmt.Errorf("duplicate rule name %q", rule.Name)
		}
		names[rule.Name] = struct{}{}
		if rule.Listen.Port > 65535 {
			return fmt.Errorf("rules[%d].listen.port %d is out of range (0-65535)", ruleIndex, rule.Listen.Port)
		}
		if rule.Forward.Port > 65535 {
			return fmt.Errorf("rules[%d].forward.port %d is out of range (0-65535)", ruleIndex, rule.Forward.Port)
		}
		if rule.Forward.Host != "" && rule.Forward.IsProxy() {
			return fmt.Errorf("rules[%d].forward.host is set but port is 0", ruleIndex)
		}
		if err := validateListenAuth(fmt.Sprintf("rules[%d].listen", ruleIndex), rule.Listen, rule.Forward.IsProxy()); err != nil {
			return err
		}
		if err := validateVirtual(fmt.Sprintf("rules[%d].listen", ruleIndex), rule.Listen.Virtual, rule.Listen.Host, rule.Listen.Port, rule.Listen.Way); err != nil {
			return err
		}
		if err := validateVirtual(fmt.Sprintf("rules[%d].forward", ruleIndex), rule.Forward.Virtual, rule.Forward.Host, rule.Forward.Port, rule.Forward.Way); err != nil {
			return err
		}
		if rule.Listen.Virtual != "" && rule.Listen.Virtual == rule.Forward.Virtual {
			return fmt.Errorf("rules[%d].forward.virtual %q loops back to its own listener", ruleIndex, rule.Forward.Virtual)
		}
		if err := validateWay(fmt.Sprintf("rules[%d].listen.way", ruleIndex), rule.Listen.Way); err != nil {
			return err
		}
		if err := validateWay(fmt.Sprintf("rules[%d].forward.way", ruleIndex), rule.Forward.Way); err != nil {
			return err
		}
		if rule.Disabled || rule.Listen.Remote() || (rule.Listen.Port == 0 && rule.Listen.Virtual == "") {
			continue
		}
		address := rule.Listen.Address()
		if name, ok := addresses[address]; ok {
			return fmt.Errorf("rules[%d].listen address %s is already used by rule %q", ruleIndex, address, name)
		}
		if conf.WebUI.Port != 0 && address == conf.WebUI.String() {
			return fmt.Errorf("rules[%d].listen address %s is already used by web_ui", ruleIndex, address)
		}
		addresses[address] = rule.Name
	}
	return nil
}

func validateListenAuth(prefix string, listen Listen, proxy bool) error {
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
	explicit := len(listen.Protocols) != 0
	// The shared password may serve ss alone, leaving the other schemes unauthenticated as before.
	sharedForSS := !explicit && listen.Cipher != ""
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
		if protocol.Type == ProtocolShadowsocks && protocol.Password == "" {
			sharedForSS = true
		}
	}
	if explicit && listen.Cipher != "" && !types[ProtocolShadowsocks] {
		return fmt.Errorf("%s.cipher is set but protocols has no ss", prefix)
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

// disabled reports whether ip leaves out the family of addr, and the setting that does.
func (ip IP) disabled(addr netip.Addr) (string, bool) {
	if addr.Unmap().Is4() {
		return "ip.disable_ipv4", ip.DisableIPv4
	}
	return "ip.disable_ipv6", ip.DisableIPv6
}

// familyName is IPv4 or IPv6, the family of addr.
func familyName(addr netip.Addr) string {
	if addr.Unmap().Is4() {
		return "IPv4"
	}
	return "IPv6"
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
		if setting, off := ip.disabled(addr); off {
			return fmt.Errorf("%s %q is an %s address, the family %s leaves out", name, text, familyName(addr), setting)
		}
	}
	return nil
}

// validateDNSRule checks that dns.rule names a proxy rule.
func (c *Config) validateDNSRule() error {
	name := c.DNS.Rule
	if name == "" {
		return nil
	}
	rule, ok := c.DNSRule()
	if !ok {
		return fmt.Errorf("dns.rule %q is not a rule", name)
	}
	if !rule.Forward.IsProxy() {
		return fmt.Errorf("dns.rule %q forwards to a fixed target, not a proxy rule", name)
	}
	return nil
}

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
	var families [2]bool
	// kept tells whether an address is of a family ip keeps, and peered whether such an address's subnet holds another
	// usable address, a peer the mixed stack needs; the default addresses are of both families, each with a peer.
	kept := len(tun.Addresses) == 0
	peered := kept
	for index, address := range tun.Addresses {
		prefixed, err := netip.ParsePrefix(address)
		if err != nil || prefixed.Addr().Zone() != "" {
			return fmt.Errorf("%s.addresses[%d] %q must be an address with its prefix length, as 198.18.0.1/30", prefix, index, address)
		}
		family := 0
		if prefixed.Addr().Is6() {
			family = 1
		}
		if families[family] {
			return fmt.Errorf("%s.addresses[%d] %q is the second address of its family, one per family is allowed", prefix, index, address)
		}
		families[family] = true
		if (family == 0 && ip.DisableIPv4) || (family == 1 && ip.DisableIPv6) {
			continue
		}
		kept = true
		if bits := prefixed.Bits(); (family == 0 && bits <= 30) || (family == 1 && bits <= 126) {
			peered = true
		}
	}
	if !kept {
		family, setting := "IPv6", "ip.disable_ipv4"
		if ip.DisableIPv6 {
			family, setting = "IPv4", "ip.disable_ipv6"
		}
		return fmt.Errorf("%s.addresses has no %s address, the one family %s keeps: the TUN would refuse every flow it captures", prefix, family, setting)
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
	resolved, err := validateSets(prefix, sets)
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
	if len(parsed) == 0 {
		return nil
	}
	if err := rule.Check(parsed, resolved); err != nil {
		return fmt.Errorf("%s.rules: %w", prefix, err)
	}
	return nil
}

// validateSets checks the sets of the rules of prefix and returns them with the set no_proxy, of a placeholder network.
func validateSets(prefix string, sets map[string][]string) (rule.Sets, error) {
	resolved := rule.Sets{NoProxySet: {noProxyPlaceholder}}
	for _, name := range slices.Sorted(maps.Keys(sets)) {
		if name == NoProxySet {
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
	if err := resolved.Check(); err != nil {
		return nil, fmt.Errorf("%s.sets: %w", prefix, err)
	}
	return resolved, nil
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

// ParseNetwork reads an IP, as the network of that one address, or a CIDR, masked to its network.
func ParseNetwork(entry string) (netip.Prefix, error) {
	if addr, err := netip.ParseAddr(entry); err == nil && addr.Zone() == "" {
		return netip.PrefixFrom(addr, addr.BitLen()), nil
	}
	prefix, err := netip.ParsePrefix(entry)
	if err != nil {
		return netip.Prefix{}, err
	}
	return prefix.Masked(), nil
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

// validateRoute checks the route: its sets, its outbounds, its rules and those of the proxy rules, which name its outbounds
// and its sets; a rule of a country or an autonomous system needs the IP location databases.
func (c *Config) validateRoute() error {
	route := c.Route
	sets, err := validateSets("route", route.Sets)
	if err != nil {
		return err
	}
	rules := make(map[string]Rule, len(c.Rules))
	for _, r := range c.Rules {
		rules[r.Name] = r
	}
	for _, name := range slices.Sorted(maps.Keys(route.Outbounds)) {
		prefix := "route.outbounds." + name
		if err := routing.CheckOutbound(name, false); err != nil {
			return fmt.Errorf("%s: %w", prefix, err)
		}
		outbound := route.Outbounds[name]
		switch {
		case outbound.Rule != "" && len(outbound.Way) != 0:
			return fmt.Errorf("%s has both a rule and a way, it goes through one of them", prefix)
		case outbound.Rule != "":
			r, ok := rules[outbound.Rule]
			if !ok {
				return fmt.Errorf("%s.rule %q is not a rule", prefix, outbound.Rule)
			}
			if !r.Forward.IsProxy() {
				return fmt.Errorf("%s.rule %q forwards to a fixed target, an outbound takes the forward way of a proxy rule", prefix, outbound.Rule)
			}
		case len(outbound.Way) == 0:
			return fmt.Errorf("%s has neither a rule nor a way: direct goes from this machine", prefix)
		default:
			if err := validateWay(prefix+".way", outbound.Way); err != nil {
				return err
			}
		}
	}
	defined := func(name string) bool {
		_, ok := route.Outbounds[name]
		return ok
	}
	locates := false
	check := func(prefix string, texts []string) error {
		parsed, err := routing.Validate(texts, sets, defined, NoProxySet)
		if err != nil {
			return fmt.Errorf("%s%w", prefix, err)
		}
		for _, r := range parsed {
			locates = locates || r.Locates()
		}
		return nil
	}
	if err := check("route.rules", route.Rules); err != nil {
		return err
	}
	for index, r := range c.Rules {
		if len(r.Forward.Routes) == 0 {
			continue
		}
		if !r.Forward.IsProxy() {
			return fmt.Errorf("rules[%d].forward.routes is only used by proxy rules", index)
		}
		if err := check(fmt.Sprintf("rules[%d].forward.routes", index), r.Forward.Routes); err != nil {
			return err
		}
	}
	if locates && c.IPLocation.Disabled {
		return errors.New("route: a rule of geo: or asn: needs the IP location databases, which ip_location.disabled turns off")
	}
	return nil
}
