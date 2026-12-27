package config

import (
	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"
)

// SSHConfig loads nodes from an OpenSSH client config, as ~/.ssh/config: each Host it names without a pattern is a
// node of that name, which ssh://user@hostname:port reaches with the identity files it gives, see Node. A node of
// nodes with the same name takes its place.
//
//	ssh_config:
//	  enabled: true
//	  file: ~/.ssh/config       # the default
//
// Of its keywords, Host, HostName, User, Port, IdentityFile and Include are read, as ssh reads them: the first value
// of a keyword that a matching Host block gives is taken, Host * included. Without IdentityFile, the keys ssh tries
// by default that exist are. Match blocks and the other keywords, ProxyJump among them, are left out; a key with a
// passphrase cannot be used.
type SSHConfig struct {
	// Enabled loads the nodes.
	Enabled bool `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	// File is the config to load; empty means ~/.ssh/config. A leading tilde is the home directory, and a relative
	// path is under ~/.ssh.
	File string `yaml:"file,omitempty" json:"file,omitempty"`
}

// load reads the nodes of the SSH config, by Host, in their order; none when it is not enabled. A default file that does
// not exist has none; one named that does not exist is an error.
func (s SSHConfig) load() ([]Node, error) {
	servers, err := bored.SSHServers(boredconfig.SSHConfig(s))
	var nodes []Node
	for _, server := range servers {
		nodes = append(nodes, Node{Name: server.Name, Entries: server.URLs})
	}
	return nodes, err
}
