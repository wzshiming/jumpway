package config

import (
	"fmt"
	"strings"
)

// validateDNSGroups checks the DNS of the field named prefix: each has a name of its own, as the entries and the rules
// name it, at most one is the default, it and its hosts files go through the way of a proxy rule, its own, or from this
// machine; and tun.dns and tproxy.dns name one of them. The runtime checks the servers and the hosts.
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
		if group.Rule != "" && group.Direct {
			return fmt.Errorf("%s.rule and %s.direct cannot both be set", field, field)
		}
		if err := c.validateProxyRule(field+".rule", group.Rule); err != nil {
			return err
		}
		for j, file := range group.HostsFiles {
			if err := c.validateDownload(fmt.Sprintf("%s.hosts_files[%d]", field, j), file.DownloadRule, file.DownloadDirect); err != nil {
				return err
			}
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
