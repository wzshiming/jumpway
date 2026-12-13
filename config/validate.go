package config

import (
	"fmt"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/shadowsocks"
	_ "github.com/wzshiming/shadowsocks/init"
	tproxylib "github.com/wzshiming/tproxy"
)

func Validate(conf *Config) error {
	if conf == nil {
		return fmt.Errorf("config is nil")
	}
	if conf.WebUI.Port > 65535 {
		return fmt.Errorf("web_ui.port %d is out of range (0-65535)", conf.WebUI.Port)
	}
	if err := validateUDP("udp", conf.UDP); err != nil {
		return err
	}
	if err := validateDNS("dns", conf.DNS); err != nil {
		return err
	}
	if err := validateTUN("tun", conf.TUN); err != nil {
		return err
	}
	if err := validateTPROXY("tproxy", conf.TPROXY); err != nil {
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

// validateDNS checks the global dns settings.
func validateDNS(prefix string, dns DNS) error {
	switch dns.Mode {
	case "", DNSModeTCP:
	case DNSModeUDP:
		switch {
		case dns.Server != "":
			return fmt.Errorf("%s.server is only used by mode tcp", prefix)
		case dns.Idle != 0:
			return fmt.Errorf("%s.idle is only used by mode tcp", prefix)
		case dns.DisableIPv4:
			return fmt.Errorf("%s.disable_ipv4 is only used by mode tcp", prefix)
		case dns.DisableIPv6:
			return fmt.Errorf("%s.disable_ipv6 is only used by mode tcp", prefix)
		}
	default:
		return fmt.Errorf("%s.mode %q is unknown", prefix, dns.Mode)
	}
	if dns.DisableIPv4 && dns.DisableIPv6 {
		return fmt.Errorf("%s.disable_ipv4 and %s.disable_ipv6 cannot both be set: no name would have an address", prefix, prefix)
	}
	if dns.Server == "" {
		return nil
	}
	if strings.TrimSpace(dns.Server) != dns.Server {
		return fmt.Errorf("%s.server %q must not start or end with whitespace", prefix, dns.Server)
	}
	host, port, err := net.SplitHostPort(dns.Server)
	if err != nil || host == "" {
		return fmt.Errorf("%s.server %q must be host:port", prefix, dns.Server)
	}
	if number, err := strconv.ParseUint(port, 10, 16); err != nil || number == 0 {
		return fmt.Errorf("%s.server %q port must be a number from 1 to 65535", prefix, dns.Server)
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

// validateTUN checks the global tun settings.
func validateTUN(prefix string, tun TUN) error {
	if strings.TrimSpace(tun.Name) != tun.Name || strings.ContainsAny(tun.Name, "/\\") {
		return fmt.Errorf("%s.name %q must not contain slashes nor start or end with whitespace", prefix, tun.Name)
	}
	var families [2]bool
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
	}
	if tun.MTU != 0 && (tun.MTU < 1280 || tun.MTU > 65535) {
		return fmt.Errorf("%s.mtu %d is out of range (1280-65535)", prefix, tun.MTU)
	}
	for _, field := range []struct {
		name string
		list []string
	}{{"routes", tun.Routes}, {"exclude", tun.Exclude}, {"include", tun.Include}} {
		if err := validateNetworks(prefix+"."+field.name, field.list); err != nil {
			return err
		}
	}
	return nil
}

// validateTPROXY checks the global tproxy settings: the backend, the rules as tproxy parses them and the sets they name.
func validateTPROXY(prefix string, tproxy TPROXY) error {
	switch tproxy.Backend {
	case "", TPROXYBackendPF, TPROXYBackendIPTables, TPROXYBackendNFTables, TPROXYBackendWinDivert:
	default:
		return fmt.Errorf("%s.backend %q is unknown", prefix, tproxy.Backend)
	}
	for _, name := range slices.Sorted(maps.Keys(tproxy.Sets)) {
		if !setName.MatchString(name) {
			return fmt.Errorf("%s.sets: the name %q must be letters, digits, \"-\" and \"_\", starting with a letter", prefix, name)
		}
		if name == "reserved" || name == "local" || name == NoProxySet {
			return fmt.Errorf("%s.sets: %q is a word of the rules and cannot be defined", prefix, name)
		}
		if len(tproxy.Sets[name]) == 0 {
			return fmt.Errorf("%s.sets.%s has no IP or CIDR", prefix, name)
		}
		if err := validateNetworks(prefix+".sets."+name, tproxy.Sets[name]); err != nil {
			return err
		}
	}
	for index, text := range tproxy.Rules {
		rule, err := tproxylib.ParseRule(text)
		if err != nil {
			return fmt.Errorf("%s.rules[%d]: %w", prefix, index, err)
		}
		for _, name := range rule.Sets {
			if _, ok := tproxy.Sets[name]; !ok && name != "reserved" && name != NoProxySet {
				return fmt.Errorf("%s.rules[%d] %q names the set %q, which sets has not", prefix, index, text, name)
			}
		}
	}
	return nil
}

var setName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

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
