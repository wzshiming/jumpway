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
	// UDP is how the TUN and TPROXY entries carry the UDP they capture, whichever rule carries them, and, once its
	// mode is set, how every rule's SOCKS5 listener carries the UDP of its associations.
	UDP UDP `yaml:"udp,omitempty" json:"udp,omitempty,omitzero"`
	// DNS is how the TUN and TPROXY entries serve the DNS queries they capture, whichever rule carries them.
	DNS DNS `yaml:"dns,omitempty" json:"dns,omitempty,omitzero"`
	// IP is the IP families the traffic of the TUN and TPROXY entries uses, whichever rule carries them.
	IP IP `yaml:"ip,omitempty" json:"ip,omitempty,omitzero"`
	// TUN is the device the TUN entry opens and what it captures.
	TUN TUN `yaml:"tun,omitempty" json:"tun,omitempty,omitzero"`
	// TPROXY is the packet filter capture the TPROXY entry installs.
	TPROXY TPROXY `yaml:"tproxy,omitempty" json:"tproxy,omitempty,omitzero"`
	// Capture is the entry, TUN or TPROXY, that captures this machine's traffic, and the rule that carries it; absent, neither does.
	Capture Capture `yaml:"capture,omitempty" json:"capture,omitempty,omitzero"`
	// KillSwitch keeps the traffic of the TUN or TPROXY entry from leaving this machine directly while the entry is on but
	// not up: before it first comes up, while a change of the config restarts it, and after it fails until it is back.
	// The packet filter of the TPROXY entry then refuses what the rules of the entry would capture, lets through what
	// they let through, and lets JumpWay's own connections out. The block goes once the entry is up, when the entry or
	// its rule is turned off, and when JumpWay quits.
	KillSwitch bool `yaml:"kill_switch,omitempty" json:"kill_switch,omitempty"`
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

// RenameRuleReferences makes the fields that name the rule called from, the capture's rule, the DNS rule and the IP
// location's download rule, name to instead; the rule itself is renamed by the caller.
func (c *Config) RenameRuleReferences(from, to string) {
	if from == "" {
		return
	}
	for _, field := range []*string{&c.Capture.Rule, &c.DNS.Rule, &c.IPLocation.DownloadRule} {
		if *field == from {
			*field = to
		}
	}
}
