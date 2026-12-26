package config

import (
	"github.com/wzshiming/jumpway/settings/yamlnode"
	"gopkg.in/yaml.v3"
)

// UnmarshalYAML takes a config as it is now, or as earlier configurations wrote it, which MigrateNode moves to where
// it is now: a config of then loads, and is saved as one of now.
func (c *Config) UnmarshalYAML(value *yaml.Node) error {
	type plain Config
	if earlierFakeIP(value) != nil {
		// The node is the caller's: it is left as it is.
		value = yamlnode.Clone(value)
		MigrateNode(value)
	}
	return value.Decode((*plain)(c))
}

// MigrateNode moves what earlier configurations kept elsewhere to where it is now, in root, the mapping node of a
// config: dns.fake_ip goes to fake_ip, unless root has one, and dns goes with it once it holds nothing else. A section
// saved alone keeps what moved with the others, so what saves a section alone calls it first.
func MigrateNode(root *yaml.Node) {
	dns := yamlnode.Get(root, "dns")
	fake := earlierFakeIP(root)
	if fake == nil {
		return
	}
	if yamlnode.Get(root, "fake_ip") == nil {
		yamlnode.Set(root, "fake_ip", yamlnode.Clone(fake))
	}
	yamlnode.Set(dns, "fake_ip", nil)
	if len(dns.Content) == 0 {
		yamlnode.Set(root, "dns", nil)
	}
}

// earlierFakeIP is the node of dns.fake_ip in root, the mapping node of a config, nil when it has none.
func earlierFakeIP(root *yaml.Node) *yaml.Node {
	return yamlnode.Get(yamlnode.Get(root, "dns"), "fake_ip")
}
