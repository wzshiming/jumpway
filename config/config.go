package config

import (
	"fmt"
	"net"

	"github.com/wzshiming/jumpway/plugin"
)

// Config is the whole configuration, as config.yaml holds it.
type Config struct {
	WebUI      Address    `yaml:"web_ui" json:"web_ui"`
	Rules      []Rule     `yaml:"rules" json:"rules"`
	NoProxy    NoProxy    `yaml:"no_proxy" json:"no_proxy"`
	IPLocation IPLocation `yaml:"ip_location,omitempty" json:"ip_location"`
	// DownloadRule names the proxy rule whose forward way, with its routes, downloads what names no download_rule of
	// its own and is not download_direct: the IP location databases, the URL sources of the lists and the URL hosts
	// files of the DNS, see DownloadVia. Empty downloads them directly, through the HTTP_PROXY and HTTPS_PROXY
	// environment variables if set.
	DownloadRule string `yaml:"download_rule,omitempty" json:"download_rule,omitempty"`
	// Lists are the lists of domains and networks the routes of the rules match by name, see List.
	Lists []List `yaml:"lists,omitempty" json:"lists,omitempty"`
	// UDP is how the TUN and TPROXY entries carry the UDP they capture, whichever rule carries them, and, once its
	// mode is set, how every rule's SOCKS5 listener carries the UDP of its associations.
	UDP UDP `yaml:"udp,omitempty" json:"udp,omitempty,omitzero"`
	// DNS are the DNS by name, one of them the default, by which the TUN and TPROXY entries serve the DNS queries they
	// capture, whichever rule carries them, and the rules may resolve the domains they dial.
	DNS DNS `yaml:"dns,omitempty" json:"dns,omitempty,omitzero"`
	// FakeIP has the TUN and TPROXY entries answer the A and AAAA queries they capture with fake addresses, whose
	// connections go through the way to their domain, whichever DNS they answer by.
	FakeIP FakeIP `yaml:"fake_ip,omitempty" json:"fake_ip,omitempty,omitzero"`
	// IP is the IP families the traffic of the TUN and TPROXY entries uses, whichever rule carries them.
	IP IP `yaml:"ip,omitempty" json:"ip,omitempty,omitzero"`
	// TUN is the device the TUN entry opens and what it captures.
	TUN TUN `yaml:"tun,omitempty" json:"tun,omitempty,omitzero"`
	// TPROXY is the packet filter capture the TPROXY entry installs.
	TPROXY TPROXY `yaml:"tproxy,omitempty" json:"tproxy,omitempty,omitzero"`
	// Capture is the entry, TUN or TPROXY, that captures this machine's traffic, and the rule that carries it; absent, neither does.
	Capture Capture `yaml:"capture,omitempty" json:"capture,omitempty,omitzero"`
	// Language is the language of the tray and the web UI, en or zh; absent, they show the language of the system
	// JumpWay runs on. Either of them changes it, and the other follows.
	Language string `yaml:"language,omitempty" json:"language,omitempty"`
	// Tray tells whether JumpWay shows its tray; absent, it does. With false it runs headless: the rules, the capture
	// and the web UI alone. It takes effect at the next start. The system service of Linux and Windows, with no desktop, runs headless whatever it is.
	Tray *bool `yaml:"tray,omitempty" json:"tray,omitempty"`
	// PrivilegedService tells whether JumpWay keeps the privileged service installed, which starts the helpers of the
	// TUN and TPROXY entries with administrator privileges without the prompt; absent, it does: it installs the service
	// the first time it starts such a helper behind the prompt. With false it installs nothing, and asks once per run.
	PrivilegedService *bool `yaml:"privileged_service,omitempty" json:"privileged_service,omitempty"`
	// Compatibility turns the compatibility options, the plugins of package plugin, on, with true, or off, with false,
	// by name: they let the TUN and the TPROXY entries coexist with other programs, such as Tailscale. An option it
	// does not name keeps its default.
	Compatibility map[string]bool `yaml:"compatibility,omitempty" json:"compatibility,omitempty"`
}

// EnabledPlugins are the plugins that Compatibility turns on, by name.
func (c *Config) EnabledPlugins() []plugin.Plugin { return plugin.Enabled(c.Compatibility) }

// ShowTray tells whether JumpWay shows its tray, see Tray.
func (c *Config) ShowTray() bool { return c.Tray == nil || *c.Tray }

// KeepPrivilegedService tells whether JumpWay keeps the privileged service installed, see PrivilegedService.
func (c *Config) KeepPrivilegedService() bool {
	return c.PrivilegedService == nil || *c.PrivilegedService
}

// Address is a local TCP listen address; an empty Host means 127.0.0.1.
type Address struct {
	Host string `yaml:"host" json:"host"`
	Port uint32 `yaml:"port" json:"port"`
}

// String is the host:port to listen on.
func (a Address) String() string {
	if a.Host == "" {
		a.Host = "127.0.0.1"
	}
	return net.JoinHostPort(a.Host, fmt.Sprint(a.Port))
}

// RuleNamed returns the rule called name, false when no rule is; an empty name names none.
func (c *Config) RuleNamed(name string) (Rule, bool) {
	if name == "" {
		return Rule{}, false
	}
	for _, rule := range c.Rules {
		if rule.Name == name {
			return rule, true
		}
	}
	return Rule{}, false
}

// DownloadVia names the rule whose forward way, with its routes, carries a download that names rule as its own
// download_rule and is download_direct or not: rule, when it names one; else none, when it is direct; else the default,
// DownloadRule. Empty downloads directly. Every download of the config goes through the rule it tells: the IP location
// databases, the URL sources of the lists and the URL hosts files of the DNS.
func (c *Config) DownloadVia(rule string, direct bool) string {
	switch {
	case rule != "":
		return rule
	case direct:
		return ""
	}
	return c.DownloadRule
}

// RenameRuleReferences makes the fields that name the rule called from, the capture's rule, the rules of the DNS, the
// default download rule, the download rules of the IP location, of the sources of the lists and of the hosts files of
// the DNS and the rules routes hand connections to, name to instead; the rule itself is renamed by the caller.
func (c *Config) RenameRuleReferences(from, to string) {
	if from == "" {
		return
	}
	fields := []*string{&c.Capture.Rule, &c.DownloadRule, &c.IPLocation.DownloadRule}
	for i := range c.DNS.Groups {
		fields = append(fields, &c.DNS.Groups[i].Rule)
	}
	for _, field := range fields {
		if *field == from {
			*field = to
		}
	}
	for i := range c.Rules {
		renameRoutedRule(c.Rules[i].Forward.Routes, from, to)
	}
	for _, group := range c.DNS.Groups {
		for i := range group.HostsFiles {
			if group.HostsFiles[i].DownloadRule == from {
				group.HostsFiles[i].DownloadRule = to
			}
		}
	}
	for _, list := range c.Lists {
		for i := range list.Sources {
			if list.Sources[i].DownloadRule == from {
				list.Sources[i].DownloadRule = to
			}
		}
	}
}

// renameRoutedRule makes the routes, and those after their ways, that hand connections to the rule from hand them to
// to instead.
func renameRoutedRule(routes []Route, from, to string) {
	for i := range routes {
		if routes[i].Rule == from {
			routes[i].Rule = to
		}
		renameRoutedRule(routes[i].Routes, from, to)
	}
}
