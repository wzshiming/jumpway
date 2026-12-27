// Package yamlnode reads and changes the mapping nodes of a YAML document, so that what is not changed, its comments
// included, stays as it is written.
package yamlnode

import "gopkg.in/yaml.v3"

// Get is the value of key in node, nil when node is no mapping or has no such key.
func Get(node *yaml.Node, key string) *yaml.Node {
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

// Set sets key to value in the mapping node root, keeping the comments of the value it replaces, or removes
// key when value is nil. A new key goes last.
func Set(root *yaml.Node, key string, value *yaml.Node) {
	index := -1
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == key {
			index = i
			break
		}
	}
	switch {
	case value == nil:
		if index != -1 {
			root.Content = append(root.Content[:index], root.Content[index+2:]...)
		}
	case index == -1:
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value)
	default:
		old := root.Content[index+1]
		value.HeadComment, value.LineComment, value.FootComment = old.HeadComment, old.LineComment, old.FootComment
		root.Content[index+1] = value
	}
}

// Clone is a deep copy of node, aliases pointing where those of node do.
func Clone(node *yaml.Node) *yaml.Node {
	clone := *node
	clone.Content = make([]*yaml.Node, len(node.Content))
	for i, child := range node.Content {
		clone.Content[i] = Clone(child)
	}
	return &clone
}
