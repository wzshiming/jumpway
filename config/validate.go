package config

import (
	"errors"
	"fmt"
	"slices"

	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/plugin"
)

// Validate checks conf as a whole, returning the first problem found. The messages name the offending field, as
// rules[0].listen.port, and are shown to the user.
func Validate(conf *Config) error {
	if conf == nil {
		return errors.New("config is nil")
	}
	if err := checkPortRange("web_ui.port", conf.WebUI.Port); err != nil {
		return err
	}
	if err := checkEnum("language", conf.Language, append([]string{""}, i18n.Languages...)...); err != nil {
		return err
	}
	if _, err := conf.IPLocation.Settings(""); err != nil {
		return err
	}
	if err := conf.validateDefaults("defaults"); err != nil {
		return err
	}
	if err := conf.validateDownload("ip_location", conf.IPLocation.DownloadRule, conf.IPLocation.DownloadDirect); err != nil {
		return err
	}
	if err := validateSystemProxy("system_proxy", conf.SystemProxy); err != nil {
		return err
	}
	if err := validateUDP("udp", conf.UDP); err != nil {
		return err
	}
	if err := conf.validateDNSGroups("dns.groups"); err != nil {
		return err
	}
	if err := validateFakeIP("fake_ip", conf.FakeIP, conf.TUN); err != nil {
		return err
	}
	if err := validateIP("ip", conf.IP); err != nil {
		return err
	}
	if err := plugin.Check(conf.Compatibility); err != nil {
		return fmt.Errorf("compatibility: %w", err)
	}
	plugins := conf.EnabledPlugins()
	if err := validateTUN("tun", conf.TUN, conf.IP, plugins, conf.Capture.Mode); err != nil {
		return err
	}
	if err := validateTPROXY("tproxy", conf.TPROXY, conf.IP, plugins, conf.Capture.Mode); err != nil {
		return err
	}
	if err := validateCapture("capture", conf, plugins); err != nil {
		return err
	}
	for l, list := range conf.Lists {
		for i, source := range list.Sources {
			if err := conf.validateDownload(fmt.Sprintf("lists[%d].sources[%d]", l, i), source.DownloadRule, source.DownloadDirect); err != nil {
				return err
			}
		}
	}
	if err := validateLists("lists", conf.Lists); err != nil {
		return err
	}
	if err := conf.LoadSSHNodes(); err != nil {
		return err
	}
	if err := conf.validateNodes("nodes"); err != nil {
		return err
	}
	names := make(map[string]struct{}, len(conf.Rules))
	addresses := listenAddresses{webUI: conf.WebUI, rules: make(map[string]string, len(conf.Rules))}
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
		if err := addresses.claim(i, rule); err != nil {
			return err
		}
	}
	// Once the lists are known to be some, as the routes name them.
	for i, rule := range conf.Rules {
		if err := conf.validateRoutes(i, rule); err != nil {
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

// checkEnum fails when value, the value of field, is none of allowed; list "" among them when the field may be unset.
func checkEnum(field, value string, allowed ...string) error {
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

// validateUDP checks the global udp settings.
func validateUDP(prefix string, udp UDP) error {
	if err := checkEnum(prefix+".mode", udp.Mode, "", UDPModeProxy, UDPModeDirect, UDPModeBlock); err != nil {
		return err
	}
	return checkEnum(prefix+".nat", udp.NAT, "", NATFullCone, NATSymmetric)
}
