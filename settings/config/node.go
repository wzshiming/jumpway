package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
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
	nodes, err := c.SSHConfig.load()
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

// IsProxyURL tells whether an entry of a hop is a URL, which has a scheme, rather than the name of a node.
func IsProxyURL(entry string) bool { return strings.Contains(entry, ":") }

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

// validateNodes checks the nodes of the config: their names, unique, and that each has entries, none of them twice.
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
	for i, node := range c.Nodes {
		seen := make(map[string]bool, len(node.Entries))
		for j, entry := range node.Entries {
			if seen[entry] {
				return fmt.Errorf("%s[%d].entries[%d] %q is listed twice", prefix, i, j, entry)
			}
			seen[entry] = true
		}
	}
	return nil
}
