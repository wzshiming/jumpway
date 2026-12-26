package config

import (
	"fmt"
	"net"
	"strings"

	"github.com/wzshiming/jumpway/settings/plugin"
)

// Config is the configuration of the runtime: what it listens on, the ways it takes and what it captures. A program that
// embeds the runtime may keep it in one file with settings of its own.
type Config struct {
	Rules []Rule `yaml:"rules" json:"rules"`
	// Nodes are the proxy servers, and groups of them, that the hops of the ways of the rules name, see Node.
	Nodes []Node `yaml:"nodes,omitempty" json:"nodes,omitempty"`
	// SSHConfig loads nodes from an OpenSSH client config, as ~/.ssh/config, beside Nodes, see SSHConfig.
	SSHConfig SSHConfig `yaml:"ssh_config,omitempty" json:"ssh_config,omitempty,omitzero"`
	// sshNodes are the nodes SSHConfig loaded, see LoadSSHNodes.
	sshNodes   []Node
	NoProxy    NoProxy    `yaml:"no_proxy" json:"no_proxy"`
	IPLocation IPLocation `yaml:"ip_location,omitempty" json:"ip_location"`
	// Metrics is where the runtime serves its metrics, in the Prometheus format, at /metrics; without a port, it does not.
	Metrics Address `yaml:"metrics,omitempty" json:"metrics,omitempty,omitzero"`
	// Defaults are what the items of the config that leave a field empty take for it: the rule the downloads go
	// through and how often the lists and the hosts files are downloaded again, see Defaults.
	Defaults Defaults `yaml:"defaults,omitempty" json:"defaults,omitempty,omitzero"`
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
	// Capture is the transparent proxy, which captures this machine's traffic through the TUN, the TPROXY entry or both,
	// and the rule that carries it; absent, it is off.
	Capture Capture `yaml:"capture,omitempty" json:"capture,omitempty,omitzero"`
	// Compatibility turns the compatibility options, the plugins of package plugin, on, with true, or off, with false,
	// by name: they let the TUN and the TPROXY entries coexist with other programs, such as Tailscale. An option it
	// does not name keeps its default.
	Compatibility map[string]bool `yaml:"compatibility,omitempty" json:"compatibility,omitempty"`
}

// EnabledPlugins are the plugins that Compatibility turns on, by name.
func (c *Config) EnabledPlugins() []plugin.Plugin { return plugin.Enabled(c.Compatibility) }

// Address is a local TCP listen address; an empty Host means 127.0.0.1.
type Address struct {
	Host string `yaml:"host" json:"host"`
	Port uint32 `yaml:"port" json:"port"`
}

// String is the host:port to listen on.
func (a Address) String() string {
	host := a.host()
	if host == "" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, fmt.Sprint(a.Port))
}

// host is Host without the whitespace around it and the brackets an IPv6 address may be written in, which the runtime
// refuses.
func (a Address) host() string {
	host := strings.TrimSpace(a.Host)
	if inner, ok := strings.CutPrefix(host, "["); ok && strings.Contains(inner, ":") {
		if inner, ok = strings.CutSuffix(inner, "]"); ok {
			return inner
		}
	}
	return host
}

// checkEndpoints checks where the metrics and the API of the runtime listen.
func (c *Config) checkEndpoints() error {
	if err := CheckPortRange("metrics.port", c.Metrics.Port); err != nil {
		return err
	}
	return c.CheckAddressFree("metrics", c.Metrics)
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
