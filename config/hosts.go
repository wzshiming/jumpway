package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/netip"
	"slices"

	"github.com/wzshiming/jumpway/hosts"
	"github.com/wzshiming/netflow/rule"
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

// HostEntries are the entries of the Hosts of the DNS, which Validate checked, by domain in order, as package hosts maps
// them: an address that does not parse is left out.
func (group DNSGroup) HostEntries() []hosts.Entry {
	entries := make([]hosts.Entry, 0, len(group.Hosts))
	for _, domain := range slices.Sorted(maps.Keys(group.Hosts)) {
		entry := hosts.Entry{Domain: domain}
		for _, text := range group.Hosts[domain] {
			if addr, err := netip.ParseAddr(text); err == nil {
				entry.Addresses = append(entry.Addresses, addr)
			}
		}
		entries = append(entries, entry)
	}
	return entries
}

// validateHosts checks the hosts of the dns settings, named name: domains the rules can write, each with one address
// or more, IPv4 or IPv6 ones without a zone, that do not repeat.
func validateHosts(name string, entries map[string]HostAddresses) error {
	for _, domain := range slices.Sorted(maps.Keys(entries)) {
		field := fmt.Sprintf("%s[%q]", name, domain)
		if err := rule.CheckDomain(domain); err != nil {
			return fmt.Errorf("%s: %w", field, err)
		}
		addresses := entries[domain]
		if len(addresses) == 0 {
			return fmt.Errorf("%s has no address, give one or more, as 192.0.2.1", field)
		}
		seen := make(map[netip.Addr]int, len(addresses))
		for index, text := range addresses {
			addr, err := netip.ParseAddr(text)
			if err != nil || addr.Zone() != "" {
				return fmt.Errorf("%s[%d] %q must be an IP address, as 192.0.2.1 or 2001:db8::1", field, index, text)
			}
			if first, ok := seen[addr.Unmap()]; ok {
				return fmt.Errorf("%s[%d] %q repeats %s[%d]", field, index, text, field, first)
			}
			seen[addr.Unmap()] = index
		}
	}
	return nil
}
