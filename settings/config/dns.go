package config

import (
	"slices"
	"strconv"

	"gopkg.in/yaml.v3"
)

// DNS is the DNS of JumpWay: Groups, each a DNS of its own by name, one of which may be the default. The TUN and TPROXY
// entries answer the DNS queries they capture, over UDP and TCP to port 53, by the DNS their dns names,
// or else by the default one, and a rule resolves the domains it dials by the DNS its forward.dns names, if any. With
// no DNS for them, the entries ask the server each captured query was sent to, over TCP through the way of the rule
// that carries the entry.
type DNS struct {
	// Groups are the DNS, each with a name of its own, which the entries and the rules name it by, see DNSGroup; at
	// most one is the default.
	Groups []DNSGroup `yaml:"groups,omitempty" json:"groups,omitempty"`
}

// UnmarshalYAML takes the DNS of earlier configurations, whose servers, server, rule, direct, idle, hosts and
// system_hosts were those of dns itself, as a group named EarlierDNSGroup, or another name no group has, before the
// others, the default unless one of them is: a config of then loads, and is saved as one of now.
func (dns *DNS) UnmarshalYAML(value *yaml.Node) error {
	type plain DNS
	var earlier struct {
		plain       `yaml:",inline"`
		Servers     []string                 `yaml:"servers"`
		Server      string                   `yaml:"server"`
		Rule        string                   `yaml:"rule"`
		Direct      bool                     `yaml:"direct"`
		Idle        uint32                   `yaml:"idle"`
		Hosts       map[string]HostAddresses `yaml:"hosts"`
		SystemHosts bool                     `yaml:"system_hosts"`
	}
	if err := value.Decode(&earlier); err != nil {
		return err
	}
	*dns = DNS(earlier.plain)
	if len(earlier.Servers) == 0 && earlier.Server == "" && earlier.Rule == "" && !earlier.Direct && earlier.Idle == 0 &&
		len(earlier.Hosts) == 0 && !earlier.SystemHosts {
		return nil
	}
	group := DNSGroup{
		Name: freeGroupName(EarlierDNSGroup, dns.Groups), Servers: earlier.Servers, Rule: earlier.Rule,
		Direct: earlier.Direct, Idle: earlier.Idle, Hosts: earlier.Hosts, SystemHosts: earlier.SystemHosts,
	}
	if len(group.Servers) == 0 && earlier.Server != "" {
		// The one server of the configurations before them, asked over TCP.
		group.Servers = []string{DNSProtocolTCP + "://" + earlier.Server}
	}
	_, hasDefault := dns.Default()
	group.Default = !hasDefault
	dns.Groups = append([]DNSGroup{group}, dns.Groups...)
	return nil
}

// EarlierDNSGroup names the DNS of earlier configurations, see DNS.UnmarshalYAML.
const EarlierDNSGroup = "default"

// freeGroupName is name, or name-2, name-3 and on, the first no group of groups has.
func freeGroupName(name string, groups []DNSGroup) string {
	taken := func(candidate string) bool {
		return slices.ContainsFunc(groups, func(group DNSGroup) bool { return group.Name == candidate })
	}
	free := name
	for n := 2; taken(free); n++ {
		free = name + "-" + strconv.Itoa(n)
	}
	return free
}

// DNS server protocols, the schemes of DNS.Servers, and their default ports.
const (
	DNSProtocolTCP = "tcp"
)
