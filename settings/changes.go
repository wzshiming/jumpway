package settings

import (
	"slices"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/settings/config"
)

// NodesChange replaces the nodes of a config and where it loads more of, see Apply: the web API takes it in place of
// the nodes alone.
type NodesChange struct {
	Nodes     []config.Node    `json:"nodes"`
	SSHConfig config.SSHConfig `json:"ssh_config,omitzero"`
	// Renamed maps the name of each node renamed, as the config has it, to its name among Nodes: the hops of the
	// rules that name the node by the first name it by the second. The other nodes of Nodes name it by its new name
	// already.
	Renamed map[string]string `json:"renamed,omitempty"`
}

// Apply replaces the nodes of s with those of change, and has the hops that name a node it renamed follow it.
func (change NodesChange) Apply(s *Settings) {
	if len(change.Renamed) != 0 {
		follow := func(way []bridgeconfig.Node) {
			for _, hop := range way {
				for i, entry := range hop.LB {
					if to, ok := change.Renamed[entry]; ok && !config.IsProxyURL(entry) {
						hop.LB[i] = to
					}
				}
			}
		}
		for _, rule := range s.Rules {
			follow(rule.Listen.Way)
			for _, way := range rule.Forward.Ways() {
				follow(way)
			}
		}
	}
	s.SSHConfig = change.SSHConfig
	s.Nodes = slices.Clone(change.Nodes)
	if len(s.Nodes) == 0 {
		s.Nodes = nil
	}
}

// NodeUsers are the rules whose ways, or those of their routes, name each node, by node name, each rule once; a node
// that a node named names in turn is not named by the rule.
func (s *Settings) NodeUsers() map[string][]string {
	users := map[string][]string{}
	for _, rule := range s.Rules {
		ways := append([][]bridgeconfig.Node{rule.Listen.Way}, rule.Forward.Ways()...)
		for _, way := range ways {
			for _, hop := range way {
				for _, entry := range hop.LB {
					if _, ok := s.NodeNamed(entry); ok && !slices.Contains(users[entry], rule.Name) {
						users[entry] = append(users[entry], rule.Name)
					}
				}
			}
		}
	}
	return users
}

// DNSChange replaces the DNS of a config, see Apply: the web API takes it in place of DNS, which it holds whole.
type DNSChange struct {
	config.DNS
	// Renamed maps the name of each group renamed, as the config has it, to its name among the Groups of DNS: the rules
	// whose forward.dns names the group by the first name it by the second.
	Renamed map[string]string `json:"renamed,omitempty"`
}

// Apply replaces the DNS of s with that of change, and has what names a group it renamed follow it: the rules, by
// forward.dns, and the TUN and TPROXY entries, by their dns. A name it renames from that nothing names changes nothing.
func (change DNSChange) Apply(s *Settings) {
	follow := func(name *string) {
		if to, ok := change.Renamed[*name]; ok && *name != "" {
			*name = to
		}
	}
	for i := range s.Rules {
		follow(&s.Rules[i].Forward.DNS)
	}
	follow(&s.TUN.DNS)
	follow(&s.TPROXY.DNS)
	s.DNS = change.DNS
	s.DNS.Groups = slices.Clone(change.Groups)
}

// RenameRuleReferences makes the fields that name the rule called from, the capture's rule, the rules of the DNS, the
// download rules of the defaults, the IP location, the sources of the lists and the hosts files of the DNS, and the
// rules routes hand connections to, name to instead; the rule itself is renamed by the caller.
func (s *Settings) RenameRuleReferences(from, to string) {
	if from == "" {
		return
	}
	fields := []*string{&s.Capture.Rule, &s.Defaults.DownloadRule, &s.IPLocation.DownloadRule}
	for g := range s.DNS.Groups {
		group := &s.DNS.Groups[g]
		fields = append(fields, &group.Rule)
		for i := range group.HostsFiles {
			fields = append(fields, &group.HostsFiles[i].DownloadRule)
		}
	}
	for l := range s.Lists {
		for i := range s.Lists[l].Sources {
			fields = append(fields, &s.Lists[l].Sources[i].DownloadRule)
		}
	}
	for _, field := range fields {
		if *field == from {
			*field = to
		}
	}
	for i := range s.Rules {
		renameRoutedRule(s.Rules[i].Forward.Routes, from, to)
	}
}

// renameRoutedRule makes the routes, and those after their ways, that hand connections to the rule from hand them to
// to instead.
func renameRoutedRule(routes []config.Route, from, to string) {
	for i := range routes {
		if routes[i].Rule == from {
			routes[i].Rule = to
		}
		renameRoutedRule(routes[i].Routes, from, to)
	}
}
