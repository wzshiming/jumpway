package config

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode"

	bridgeconfig "github.com/wzshiming/bridge/config"
)

// Node is a proxy server of the config, by name, or a group of them: the hops of the ways of the rules name it among
// their URLs, in place of writing its URL there, so that rules that go through one server share it, and a change of
// its URL is one change.
//
//	nodes:
//	- name: hk
//	  url: socks5://hk.example:1080
//	- name: jp
//	  url: ssh://user@jp.example:22
//	- name: overseas        # a group: its nodes balance the hop that names it
//	  nodes: [hk, jp]
//	rules:
//	- name: default
//	  forward:
//	    way:
//	    - lb: [overseas]
//	    - lb: [socks5://gate.example:1080]
//
// A hop that names a node goes through its URL, and one that names a group through the URLs of its nodes, which it
// balances, as the URLs of one hop: what a hop names stands among its URLs where it is named, each URL once.
type Node struct {
	// Name is what the hops name the node by: no whitespace, ":", "/" or "|", so that it is told from a URL.
	Name string `yaml:"name" json:"name"`
	// URL is the proxy URL of a node, as a hop has it, e.g. socks5://host:1080; it is not set for a group.
	URL string `yaml:"url,omitempty" json:"url,omitempty"`
	// Nodes, of a group, name its nodes, other groups among them, in their order.
	Nodes []string `yaml:"nodes,omitempty" json:"nodes,omitempty"`
}

// IsGroup reports whether the node is a group of nodes rather than one server.
func (n Node) IsGroup() bool { return n.URL == "" }

// NodeNamed returns the node, or group of nodes, called name: of Nodes, or else of those SSHConfig loaded.
func (c *Config) NodeNamed(name string) (Node, bool) {
	for _, nodes := range [][]Node{c.Nodes, c.sshNodes} {
		for _, node := range nodes {
			if node.Name == name {
				return node, true
			}
		}
	}
	return Node{}, false
}

// LoadSSHNodes reads the nodes of SSHConfig again, which NodeNamed then finds; Validate does it first.
func (c *Config) LoadSSHNodes() error {
	nodes, err := c.SSHConfig.Load()
	c.sshNodes = nodes
	return err
}

// SSHNodes are the nodes SSHConfig loaded, last time LoadSSHNodes read them, that no node of Nodes takes the name of.
func (c *Config) SSHNodes() []Node {
	nodes := []Node{}
	for _, node := range c.sshNodes {
		if !slices.ContainsFunc(c.Nodes, func(n Node) bool { return n.Name == node.Name }) {
			nodes = append(nodes, node)
		}
	}
	return nodes
}

// isProxyURL tells whether an entry of a hop is a URL, which has a scheme, rather than the name of a node.
func isProxyURL(entry string) bool { return strings.Contains(entry, ":") }

// checkNodeName fails for a name a hop could not name a node by.
func checkNodeName(name string) error {
	switch {
	case name == "":
		return errors.New("is empty")
	case strings.ContainsFunc(name, unicode.IsSpace):
		return fmt.Errorf("%q must not contain whitespace", name)
	case strings.ContainsAny(name, ":/|"):
		return fmt.Errorf("%q must not contain \":\", \"/\" or \"|\"", name)
	}
	return nil
}

// validateNodes checks the nodes of the config: their names, unique, and each either a URL or a group of nodes that
// are some, which leads back to none of them.
func (c *Config) validateNodes(prefix string) error {
	names := make(map[string]struct{}, len(c.Nodes))
	for i, node := range c.Nodes {
		field := fmt.Sprintf("%s[%d]", prefix, i)
		if err := checkNodeName(node.Name); err != nil {
			return fmt.Errorf("%s.name %w", field, err)
		}
		if _, ok := names[node.Name]; ok {
			return fmt.Errorf("%s.name: duplicate node name %q", field, node.Name)
		}
		names[node.Name] = struct{}{}
		switch {
		case node.URL != "" && len(node.Nodes) != 0:
			return fmt.Errorf("%s: a node has a url or nodes, not both", field)
		case node.URL != "":
			if err := checkProxyURL(node.URL); err != nil {
				return fmt.Errorf("%s.url: %w", field, err)
			}
		case len(node.Nodes) == 0:
			return fmt.Errorf("%s: a node has a url, or nodes as a group", field)
		}
	}
	for _, node := range c.sshNodes {
		names[node.Name] = struct{}{}
	}
	for i, node := range c.Nodes {
		seen := make(map[string]bool, len(node.Nodes))
		for j, member := range node.Nodes {
			field := fmt.Sprintf("%s[%d].nodes[%d]", prefix, i, j)
			if _, ok := names[member]; !ok {
				return fmt.Errorf("%s %q is not a node of nodes", field, member)
			}
			if seen[member] {
				return fmt.Errorf("%s %q is listed twice", field, member)
			}
			seen[member] = true
		}
		if loop := c.nodeLoop(node.Name, nil); loop != nil {
			return fmt.Errorf("%s[%d].nodes lead back round a loop of groups: %s", prefix, i, strings.Join(loop, " → "))
		}
	}
	return nil
}

// nodeLoop returns the groups from name whose nodes lead back to one of them; nil when none do. path are the groups
// that lead to name.
func (c *Config) nodeLoop(name string, path []string) []string {
	if slices.Contains(path, name) {
		return append(path, name)
	}
	node, ok := c.NodeNamed(name)
	if !ok || !node.IsGroup() {
		return nil
	}
	path = append(path, name)
	for _, member := range node.Nodes {
		if loop := c.nodeLoop(member, slices.Clone(path)); loop != nil {
			return loop
		}
	}
	return nil
}

// checkProxyURL fails for a proxy URL that does not parse or has no scheme.
func checkProxyURL(proxyURL string) error {
	if strings.TrimSpace(proxyURL) == "" {
		return errors.New("empty proxy URL")
	}
	parsed, err := url.Parse(proxyURL)
	if err != nil {
		return fmt.Errorf("invalid proxy URL %q: %w (e.g. socks5://host:1080)", proxyURL, err)
	}
	if parsed.Scheme == "" {
		return fmt.Errorf("proxy URL %q has no scheme (e.g. socks5://host:1080)", proxyURL)
	}
	return nil
}

// nodeURLs are the URLs the node called name stands for: its own, or those of the nodes of its group, each once, in
// their order. Validate has checked that no group leads back to itself.
func (c *Config) nodeURLs(name string, urls []string, depth int) []string {
	node, ok := c.NodeNamed(name)
	if !ok || depth > len(c.Nodes)+len(c.sshNodes) {
		return urls
	}
	if !node.IsGroup() {
		if !slices.Contains(urls, node.URL) {
			urls = append(urls, node.URL)
		}
		return urls
	}
	for _, member := range node.Nodes {
		urls = c.nodeURLs(member, urls, depth+1)
	}
	return urls
}

// ResolveWay is way with the nodes its hops name in place of their names, see Node: the URLs each hop goes through,
// each once. A hop names a node by an entry that is not a URL; one that names none is kept as it is.
func (c *Config) ResolveWay(way []bridgeconfig.Node) []bridgeconfig.Node {
	if len(way) == 0 {
		return way
	}
	resolved := make([]bridgeconfig.Node, len(way))
	for i, hop := range way {
		urls := make([]string, 0, len(hop.LB))
		for _, entry := range hop.LB {
			if _, ok := c.NodeNamed(entry); ok && !isProxyURL(entry) {
				urls = c.nodeURLs(entry, urls, 0)
			} else if !slices.Contains(urls, entry) {
				urls = append(urls, entry)
			}
		}
		resolved[i] = bridgeconfig.Node{LB: urls}
	}
	return resolved
}

// ResolveNodes has the ways of the rules, listen and forward, and those of the routes, go through the URLs of the
// nodes they name instead of naming them, see ResolveWay: what runs them takes URLs alone.
func (c *Config) ResolveNodes() {
	if len(c.Nodes) == 0 && len(c.sshNodes) == 0 {
		return
	}
	rules := make([]Rule, len(c.Rules))
	for i, rule := range c.Rules {
		rule.Listen.Way = c.ResolveWay(rule.Listen.Way)
		rule.Forward.Way = c.ResolveWay(rule.Forward.Way)
		rule.Forward.Routes = c.resolveRoutes(rule.Forward.Routes)
		rules[i] = rule
	}
	c.Rules = rules
}

func (c *Config) resolveRoutes(routes []Route) []Route {
	if len(routes) == 0 {
		return routes
	}
	resolved := make([]Route, len(routes))
	for i, r := range routes {
		r.Way = c.ResolveWay(r.Way)
		r.Routes = c.resolveRoutes(r.Routes)
		resolved[i] = r
	}
	return resolved
}

// NodeUsers are the rules whose ways, or those of their routes, name each node, by node name, each rule once; a node
// that is the node of a group named is not named by the rule.
func (c *Config) NodeUsers() map[string][]string {
	users := map[string][]string{}
	for _, rule := range c.Rules {
		ways := append([][]bridgeconfig.Node{rule.Listen.Way}, rule.Forward.Ways()...)
		for _, way := range ways {
			for _, hop := range way {
				for _, entry := range hop.LB {
					if _, ok := c.NodeNamed(entry); ok && !slices.Contains(users[entry], rule.Name) {
						users[entry] = append(users[entry], rule.Name)
					}
				}
			}
		}
	}
	return users
}

// NodesChange replaces the nodes of a config and where it loads more of, see Apply: the web API takes it in place of
// the nodes alone.
type NodesChange struct {
	Nodes     []Node    `json:"nodes"`
	SSHConfig SSHConfig `json:"ssh_config,omitzero"`
	// Renamed maps the name of each node renamed, as the config has it, to its name among Nodes: the hops of the
	// rules that name the node by the first name it by the second. The groups of Nodes name it by its new name already.
	Renamed map[string]string `json:"renamed,omitempty"`
}

// Apply replaces the nodes of c with those of change, and has the hops that name a node it renamed follow it.
func (change NodesChange) Apply(c *Config) {
	if len(change.Renamed) != 0 {
		follow := func(way []bridgeconfig.Node) {
			for _, hop := range way {
				for i, entry := range hop.LB {
					if to, ok := change.Renamed[entry]; ok && !isProxyURL(entry) {
						hop.LB[i] = to
					}
				}
			}
		}
		for _, rule := range c.Rules {
			follow(rule.Listen.Way)
			for _, way := range rule.Forward.Ways() {
				follow(way)
			}
		}
	}
	c.SSHConfig = change.SSHConfig
	c.Nodes = slices.Clone(change.Nodes)
	if len(c.Nodes) == 0 {
		c.Nodes = nil
	}
}
