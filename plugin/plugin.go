// Package plugin holds the plugins that let the TUN and the TPROXY entries coexist with another program that shapes
// the network of the machine, such as a VPN: a plugin names the networks and the traffic of its program, which the
// captures then leave to it. The config's plugins turn them on and off by name, see Enabled.
package plugin

import (
	"fmt"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"
)

// Plugin is what the captures leave to a program for it to keep working beside them. Every field but Name is optional.
type Plugin struct {
	// Name names the plugin among the config's plugins.
	Name string
	// Default enables the plugin in a config whose plugins do not name it.
	Default bool
	// Sets are sets of IPs and CIDRs the rules of the TUN and the TPROXY entries name, as @NAME, beside those of their
	// own sets, which take precedence over a set of the same name.
	Sets map[string][]string
	// TUNRules come before the rules of the TUN entry, or its default rules, in their syntax.
	TUNRules []string
	// TPROXYRules come before the rules of the TPROXY entry, or its default rules, in their syntax.
	TPROXYRules []string
	// Tunnel, unless nil, reports a datagram, given with its destination, of the transport of the program's VPN tunnels:
	// a captured UDP session that sends one leaves the machine out of the capture from that datagram on, whatever the
	// way of the rule carrying it, since the transport of a VPN running on this machine must not go through a way that
	// may itself go over that VPN.
	Tunnel func(b []byte, addr net.Addr) bool
}

var (
	mu       sync.RWMutex
	registry = map[string]Plugin{}
)

// Register adds p to the plugins the config can name; it panics when p has no name or a plugin of its name is registered.
func Register(p Plugin) {
	mu.Lock()
	defer mu.Unlock()
	if p.Name == "" {
		panic("plugin: Register of a plugin without a name")
	}
	if _, ok := registry[p.Name]; ok {
		panic(fmt.Sprintf("plugin: Register of %q twice", p.Name))
	}
	registry[p.Name] = p
}

// Lookup returns the plugin of name, if registered.
func Lookup(name string) (Plugin, bool) {
	mu.RLock()
	defer mu.RUnlock()
	p, ok := registry[name]
	return p, ok
}

// All returns the registered plugins, by name.
func All() []Plugin {
	mu.RLock()
	defer mu.RUnlock()
	return slices.SortedFunc(maps.Values(registry), byName)
}

// Enabled returns, by name, the registered plugins that switches turns on: those it sets to true, and those it does
// not name that are on by Default. A name switches has that no plugin has is skipped, see Check.
func Enabled(switches map[string]bool) []Plugin {
	var enabled []Plugin
	for _, p := range All() {
		if on, ok := switches[p.Name]; ok && on || !ok && p.Default {
			enabled = append(enabled, p)
		}
	}
	return enabled
}

// Check reports a name of switches that no registered plugin has.
func Check(switches map[string]bool) error {
	for _, name := range slices.Sorted(maps.Keys(switches)) {
		if _, ok := Lookup(name); !ok {
			return fmt.Errorf("%q is unknown, the known ones are %v", name, Names())
		}
	}
	return nil
}

// Names returns the names of the registered plugins, sorted.
func Names() []string {
	var names []string
	for _, p := range All() {
		names = append(names, p.Name)
	}
	return names
}

// TUNRules are the rules plugins put before those of the TUN entry, in their order.
func TUNRules(plugins []Plugin) []string {
	var rules []string
	for _, p := range plugins {
		rules = append(rules, p.TUNRules...)
	}
	return rules
}

// TPROXYRules are the rules plugins put before those of the TPROXY entry, in their order.
func TPROXYRules(plugins []Plugin) []string {
	var rules []string
	for _, p := range plugins {
		rules = append(rules, p.TPROXYRules...)
	}
	return rules
}

// Sets are own, with the sets of plugins whose names own has not; a set two plugins define is that of the first.
// own is left as it is.
func Sets(own map[string][]string, plugins []Plugin) map[string][]string {
	sets := maps.Clone(own)
	for _, p := range plugins {
		for name, networks := range p.Sets {
			if _, ok := sets[name]; ok {
				continue
			}
			if sets == nil {
				sets = map[string][]string{}
			}
			sets[name] = slices.Clone(networks)
		}
	}
	return sets
}

// Tunnel reports a datagram that the Tunnel of one of plugins reports; it is nil when none of plugins has a Tunnel.
func Tunnel(plugins []Plugin) func(b []byte, addr net.Addr) bool {
	var tunnels []func([]byte, net.Addr) bool
	for _, p := range plugins {
		if p.Tunnel != nil {
			tunnels = append(tunnels, p.Tunnel)
		}
	}
	if len(tunnels) == 0 {
		return nil
	}
	return func(b []byte, addr net.Addr) bool {
		return slices.ContainsFunc(tunnels, func(tunnel func([]byte, net.Addr) bool) bool { return tunnel(b, addr) })
	}
}

// Tunnels are the names of the plugins of plugins that have a Tunnel.
func Tunnels(plugins []Plugin) []string {
	var names []string
	for _, p := range plugins {
		if p.Tunnel != nil {
			names = append(names, p.Name)
		}
	}
	return names
}

func byName(a, b Plugin) int { return strings.Compare(a.Name, b.Name) }
