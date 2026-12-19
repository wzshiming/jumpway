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

// Node is a proxy server of the config by name, or several: the hops of the ways of the rules name it among their
// URLs, in place of writing them there, so that rules that go through one server share it, and a change of its URL
// is one change.
//
//	nodes:
//	- name: hk
//	  entries: [socks5://hk.example:1080]
//	- name: jp
//	  entries: [ssh://user@jp.example:22]
//	- name: overseas        # its entries balance the hop that names it
//	  entries: [hk, jp, socks5://sg.example:1080]
//	rules:
//	- name: default
//	  forward:
//	    way:
//	    - lb: [overseas]
//	    - lb: [socks5://gate.example:1080]
//
// Each entry of a node is a proxy URL, as a hop has it, or the name of another node, which stands for the URLs of
// that one. A hop that names a node goes through the URLs it stands for, which it balances as the URLs of one hop:
// what a hop names stands among its URLs where it is named, each URL once.
type Node struct {
	// Name is what the hops name the node by: no whitespace, ":", "/" or "|", so that it is told from a URL.
	Name string `yaml:"name" json:"name"`
	// Entries are the proxy URLs of the node, e.g. socks5://host:1080, and the names of other nodes, in their order.
	Entries []string `yaml:"entries" json:"entries"`
}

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

// validateNodes checks the nodes of the config: their names, unique, and their entries, each a proxy URL or the name
// of another node, none of which leads back to the node.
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
		if len(node.Entries) == 0 {
			return fmt.Errorf("%s.entries: a node has a proxy URL or names another node", field)
		}
	}
	for _, node := range c.sshNodes {
		names[node.Name] = struct{}{}
	}
	for i, node := range c.Nodes {
		seen := make(map[string]bool, len(node.Entries))
		for j, entry := range node.Entries {
			field := fmt.Sprintf("%s[%d].entries[%d]", prefix, i, j)
			if isProxyURL(entry) {
				if err := checkProxyURL(entry); err != nil {
					return fmt.Errorf("%s: %w", field, err)
				}
			} else if _, ok := names[entry]; !ok {
				return fmt.Errorf("%s: proxy URL %q has no scheme (e.g. socks5://host:1080) and names no node of nodes", field, entry)
			}
			if seen[entry] {
				return fmt.Errorf("%s %q is listed twice", field, entry)
			}
			seen[entry] = true
		}
		if loop := c.nodeLoop(node.Name, nil); loop != nil {
			return fmt.Errorf("%s[%d].entries lead back round a loop of nodes: %s", prefix, i, strings.Join(loop, " → "))
		}
	}
	return nil
}

// nodeLoop returns the nodes from name whose entries lead back to one of them; nil when none do. path are the nodes
// that lead to name.
func (c *Config) nodeLoop(name string, path []string) []string {
	if slices.Contains(path, name) {
		return append(path, name)
	}
	node, ok := c.NodeNamed(name)
	if !ok {
		return nil
	}
	path = append(path, name)
	for _, entry := range node.Entries {
		if isProxyURL(entry) {
			continue
		}
		if loop := c.nodeLoop(entry, slices.Clone(path)); loop != nil {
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

// nodeURLs are the URLs the node called name stands for: its own, and those of the nodes it names, each once, in
// their order. Validate has checked that no node leads back to itself.
func (c *Config) nodeURLs(name string, urls []string, depth int) []string {
	node, ok := c.NodeNamed(name)
	if !ok || depth > len(c.Nodes)+len(c.sshNodes) {
		return urls
	}
	for _, entry := range node.Entries {
		if isProxyURL(entry) {
			if !slices.Contains(urls, entry) {
				urls = append(urls, entry)
			}
		} else {
			urls = c.nodeURLs(entry, urls, depth+1)
		}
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
// that a node named names in turn is not named by the rule.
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
	// rules that name the node by the first name it by the second. The other nodes of Nodes name it by its new name
	// already.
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
