// Package plugin holds the plugins that let the TUN and the TPROXY entries coexist with another program that shapes
// the network of the machine, such as a VPN: a plugin names the networks and the traffic of its program, which the
// captures then leave to it. The config's plugins turn them on and off by name, see Enabled.
package plugin

import (
	"fmt"
	"maps"
	"slices"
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
}

// all are the plugins, by name.
var all = []Plugin{Tailscale}

// All returns the plugins, by name.
func All() []Plugin { return slices.Clone(all) }

// Lookup returns the plugin of name, if there is one.
func Lookup(name string) (Plugin, bool) {
	for _, p := range all {
		if p.Name == name {
			return p, true
		}
	}
	return Plugin{}, false
}

// Enabled returns, by name, the plugins that switches turns on: those it sets to true, and those it does
// not name that are on by Default. A name switches has that no plugin has is skipped, see Check.
func Enabled(switches map[string]bool) []Plugin {
	var enabled []Plugin
	for _, p := range all {
		if on, ok := switches[p.Name]; ok && on || !ok && p.Default {
			enabled = append(enabled, p)
		}
	}
	return enabled
}

// Check reports a name of switches that no plugin has.
func Check(switches map[string]bool) error {
	for _, name := range slices.Sorted(maps.Keys(switches)) {
		if _, ok := Lookup(name); !ok {
			return fmt.Errorf("%q is unknown, the known ones are %v", name, Names())
		}
	}
	return nil
}

// Names returns the names of the plugins, sorted.
func Names() []string {
	var names []string
	for _, p := range all {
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
