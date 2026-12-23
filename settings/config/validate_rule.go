package config

import (
	"fmt"
	"strings"
	"unicode"

	bridgeconfig "github.com/wzshiming/bridge/config"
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
	if err := CheckPortRange(listen+".port", rule.Listen.Port); err != nil {
		return err
	}
	if err := CheckPortRange(forward+".port", rule.Forward.Port); err != nil {
		return err
	}
	if rule.Forward.Host != "" && rule.Forward.IsProxy() {
		return fmt.Errorf("%s.host is set but port is 0", forward)
	}
	if err := validateFixed(listen, rule.Listen, rule.Forward.IsProxy()); err != nil {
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
	return nil
}

// localAddress is the address of this machine the rule is configured to listen on; ok is false for a rule that is
// disabled, remote or has no address of its own choosing.
func (r Rule) localAddress() (address string, ok bool) {
	if r.Disabled || r.Listen.Remote() || (r.Listen.Port == 0 && r.Listen.Virtual == "") {
		return "", false
	}
	return r.Listen.Address(), true
}

// CheckAddressFree fails when an enabled rule of c listens on address, which the program that embeds the runtime listens
// on itself for owner, a field of its configuration; port 0 is always free.
func (c *Config) CheckAddressFree(owner string, address Address) error {
	if address.Port == 0 {
		return nil
	}
	for i, rule := range c.Rules {
		if used, ok := rule.localAddress(); ok && used == address.String() {
			return fmt.Errorf("%s address %s is already used by %s", ruleField(i, "listen"), used, owner)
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

// validateFixed checks that a listener has what only proxy rules use for a proxy rule alone.
func validateFixed(prefix string, listen Listen, proxy bool) error {
	switch {
	case proxy:
	case listen.Username != "":
		return fmt.Errorf("%s.username is only used by proxy rules", prefix)
	case listen.Cipher != "":
		return fmt.Errorf("%s.cipher is only used by proxy rules", prefix)
	case listen.Password != "":
		return fmt.Errorf("%s.password is only used by proxy rules", prefix)
	case len(listen.Protocols) != 0:
		return fmt.Errorf("%s.protocols is only used by proxy rules", prefix)
	}
	return nil
}
