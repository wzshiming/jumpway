package config

import "gopkg.in/yaml.v3"

// UnmarshalYAML takes a config as it is now, or as earlier configurations wrote it, which migrateNode moves to where
// it is now: a config of then loads, and is saved as one of now.
func (c *Config) UnmarshalYAML(value *yaml.Node) error {
	type plain Config
	if earlierFakeIP(value) != nil {
		// The node is the caller's: it is left as it is.
		value = cloneNode(value)
		migrateNode(value)
	}
	return value.Decode((*plain)(c))
}

// migrateNode moves what earlier configurations kept elsewhere to where it is now, in root, the mapping node of a
// config: dns.fake_ip goes to fake_ip, unless root has one, and dns goes with it once it holds nothing else. A section
// saved alone keeps what moved with the others, see Store.saveKey.
func migrateNode(root *yaml.Node) {
	dns := mappingValue(root, "dns")
	fake := earlierFakeIP(root)
	if fake == nil {
		return
	}
	if mappingValue(root, "fake_ip") == nil {
		setMappingKey(root, "fake_ip", cloneNode(fake))
	}
	setMappingKey(dns, "fake_ip", nil)
	if len(dns.Content) == 0 {
		setMappingKey(root, "dns", nil)
	}
}

// earlierFakeIP is the node of dns.fake_ip in root, the mapping node of a config, nil when it has none.
func earlierFakeIP(root *yaml.Node) *yaml.Node {
	return mappingValue(mappingValue(root, "dns"), "fake_ip")
}

// mappingValue is the value of key in node, nil when node is no mapping or has no such key.
func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

// cloneNode is a deep copy of node, aliases pointing where those of node do.
func cloneNode(node *yaml.Node) *yaml.Node {
	clone := *node
	clone.Content = make([]*yaml.Node, len(node.Content))
	for i, child := range node.Content {
		clone.Content[i] = cloneNode(child)
	}
	return &clone
}
