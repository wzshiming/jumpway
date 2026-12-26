package config

import (
	"errors"
	"fmt"
	"slices"

	"github.com/wzshiming/jumpway/settings/plugin"
)

// Validate checks what the settings alone have, returning the first problem found; the rest is for the runtime to check
// once it is translated, see package supervisor. The messages name the offending field, as rules[0].listen.port, and are
// shown to the user.
func Validate(conf *Config) error {
	if conf == nil {
		return errors.New("config is nil")
	}
	if err := conf.validateDefaults("defaults"); err != nil {
		return err
	}
	if err := conf.validateDownload("ip_location", conf.IPLocation.DownloadRule, conf.IPLocation.DownloadDirect); err != nil {
		return err
	}
	if err := conf.validateDNSGroups("dns.groups"); err != nil {
		return err
	}
	if err := validateIP("ip", conf.IP); err != nil {
		return err
	}
	if err := plugin.Check(conf.Compatibility); err != nil {
		return fmt.Errorf("compatibility: %w", err)
	}
	if err := validateSets("tun", conf.TUN.Sets); err != nil {
		return err
	}
	if err := validateSets("tproxy", conf.TPROXY.Sets); err != nil {
		return err
	}
	if err := validateCapture("capture", conf); err != nil {
		return err
	}
	for l, list := range conf.Lists {
		for i, source := range list.Sources {
			if err := conf.validateDownload(fmt.Sprintf("lists[%d].sources[%d]", l, i), source.DownloadRule, source.DownloadDirect); err != nil {
				return err
			}
		}
	}
	if err := conf.LoadSSHNodes(); err != nil {
		return err
	}
	if err := conf.validateNodes("nodes"); err != nil {
		return err
	}
	names := make(map[string]struct{}, len(conf.Rules))
	for i, rule := range conf.Rules {
		if err := validateRuleName(i, rule.Name, names); err != nil {
			return err
		}
		if err := conf.validateRule(i, rule); err != nil {
			return err
		}
		if err := conf.validateRuleDNS(i, rule); err != nil {
			return err
		}
	}
	// Once the lists are known to be some, as the routes name them.
	for i, rule := range conf.Rules {
		if err := conf.validateRoutes(i, rule); err != nil {
			return err
		}
	}
	return conf.checkEndpoints()
}

// ruleField names a field of the rule at index i, as rules[0].listen.
func ruleField(i int, field string) string {
	return fmt.Sprintf("rules[%d].%s", i, field)
}

// CheckPortRange fails when port, the value of field, does not fit in 16 bits.
func CheckPortRange(field string, port uint32) error {
	if port > 65535 {
		return fmt.Errorf("%s %d is out of range (0-65535)", field, port)
	}
	return nil
}

// CheckEnum fails when value, the value of field, is none of allowed; list "" among them when the field may be unset.
func CheckEnum(field, value string, allowed ...string) error {
	if slices.Contains(allowed, value) {
		return nil
	}
	return fmt.Errorf("%s %q is unknown", field, value)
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

// validateDownload checks the download_rule and download_direct of field, what downloads by them, as ip_location or
// lists[0].sources[0]: rule is empty or names a proxy rule, and the two are not both set.
func (c *Config) validateDownload(field, rule string, direct bool) error {
	if rule != "" && direct {
		return fmt.Errorf("%s.download_rule and %s.download_direct cannot both be set", field, field)
	}
	return c.validateProxyRule(field+".download_rule", rule)
}
