package config

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/shadowsocks"
	_ "github.com/wzshiming/shadowsocks/init"
)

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
func (c *Config) validateRule(i int, rule Rule) error {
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
	if err := c.validateWay(listen+".way", rule.Listen.Way); err != nil {
		return err
	}
	return c.validateWay(forward+".way", rule.Forward.Way)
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
		if err := checkEnum(field+".type", protocol.Type, ProtocolHTTP, ProtocolSOCKS5, ProtocolSOCKS4, ProtocolSSH, ProtocolShadowsocks); err != nil {
			return err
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

// validateWay checks that every hop of way lists proxy URLs, each with a scheme, or names nodes of the config.
func (c *Config) validateWay(prefix string, way []bridgeconfig.Node) error {
	for nodeIndex, node := range way {
		if len(node.LB) == 0 {
			return fmt.Errorf("%s[%d] has no proxy URL", prefix, nodeIndex)
		}
		for _, proxyURL := range node.LB {
			if strings.TrimSpace(proxyURL) == "" {
				return fmt.Errorf("%s[%d] contains an empty proxy URL", prefix, nodeIndex)
			}
			if !isProxyURL(proxyURL) {
				if _, ok := c.NodeNamed(proxyURL); ok {
					continue
				}
				return fmt.Errorf("%s[%d]: proxy URL %q has no scheme (e.g. socks5://host:1080) and names no node of nodes", prefix, nodeIndex, proxyURL)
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
