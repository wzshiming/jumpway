package config

import (
	"bytes"
	"encoding/json"

	"gopkg.in/yaml.v3"
)

// HostAddresses are the addresses a domain of DNS.Hosts maps to, each an IPv4 or IPv6 address: a list of them, or one
// written alone, as example.com: 192.0.2.1.
type HostAddresses []string

// UnmarshalYAML takes an address alone as the list of it, and an empty value as no address.
func (a *HostAddresses) UnmarshalYAML(value *yaml.Node) error {
	switch {
	case value.Kind == yaml.ScalarNode && value.ShortTag() == "!!null":
		*a = nil
		return nil
	case value.Kind == yaml.ScalarNode:
		*a = HostAddresses{value.Value}
		return nil
	}
	var list []string
	if err := value.Decode(&list); err != nil {
		return err
	}
	*a = list
	return nil
}

// MarshalYAML writes one address alone, and more as a list.
func (a HostAddresses) MarshalYAML() (any, error) {
	if len(a) == 1 {
		return a[0], nil
	}
	return []string(a), nil
}

// UnmarshalJSON takes an address alone as the list of it, and null as no address.
func (a *HostAddresses) UnmarshalJSON(data []byte) error {
	if string(bytes.TrimSpace(data)) == "null" {
		*a = nil
		return nil
	}
	var one string
	if err := json.Unmarshal(data, &one); err == nil {
		*a = HostAddresses{one}
		return nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	*a = list
	return nil
}
