package configs

import (
	"errors"

	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
)

// Nodes are the nodes of the config, the proxy servers and the groups of them that the hops of the rules name, and
// those the SSH config gives.
type Nodes struct {
	// Nodes are those of the config, in their order.
	Nodes []config.Node `json:"nodes"`
	// SSHConfig tells whether nodes are loaded from an SSH config, and from which.
	SSHConfig config.SSHConfig `json:"ssh_config"`
	// SSHNodes are the nodes the SSH config gives, by its Host, but those Nodes takes the names of.
	SSHNodes []config.Node `json:"ssh_nodes"`
	// SSHError is why the SSH config could not be read.
	SSHError string `json:"ssh_error,omitempty"`
	// Users are the rules whose hops name each node, by node name.
	Users map[string][]string `json:"users"`
}

// GetNodes returns the nodes the hops of the ways of the rules name, those of the SSH config among them, and the rules that name each
// #route:"GET /nodes"#
func (s *ConfigsService) GetNodes() (nodes *Nodes, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	nodes = &Nodes{Nodes: conf.Nodes, SSHConfig: conf.SSHConfig, Users: conf.NodeUsers()}
	if nodes.Nodes == nil {
		nodes.Nodes = []config.Node{}
	}
	if err := conf.LoadSSHNodes(); err != nil {
		nodes.SSHError = err.Error()
	}
	nodes.SSHNodes = conf.SSHNodes()
	// Once the SSH nodes are known, which the rules may name.
	nodes.Users = conf.NodeUsers()
	return nodes, nil
}

// UpdateNodes replaces the nodes and the SSH config they are loaded from (the hops that name a node it renames follow it); a node a hop still names cannot be left out
// #route:"PUT /nodes"#
func (s *ConfigsService) UpdateNodes(nodes *settings.NodesChange /* #in:"body"# */) (err error) {
	if nodes == nil {
		return errors.New("nodes is nil")
	}
	return s.modify(func(conf *settings.Settings) error {
		nodes.Apply(conf)
		return nil
	})
}
