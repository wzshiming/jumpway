package configs

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/plugin"
)

// CompatibilityOption is a compatibility option, a plugin of package plugin, as the Settings page shows it: what it adds
// to the captures, and whether the config turns it on.
type CompatibilityOption struct {
	// Name names the option in the config's compatibility.
	Name string `json:"name"`
	// Default is whether the option is on in a config whose compatibility does not name it.
	Default bool `json:"default"`
	// Enabled is whether the config turns the option on.
	Enabled bool `json:"enabled"`
	// TUNRules and TPROXYRules come before the rules of the TUN and the TPROXY entries.
	TUNRules    []string `json:"tun_rules,omitempty"`
	TPROXYRules []string `json:"tproxy_rules,omitempty"`
	// Sets are the sets of IPs and CIDRs the option adds to those the rules name.
	Sets map[string][]string `json:"sets,omitempty"`
	// Tunnel is whether the option tells the datagrams of VPN tunnels apart, for their UDP sessions to leave the capture.
	Tunnel bool `json:"tunnel"`
}

// ListCompatibility lists the compatibility options, by name, with whether the config turns each on
// #route:"GET /compatibility"#
func (s *ConfigsService) ListCompatibility() (options []CompatibilityOption, err error) {
	conf, err := s.store.Load()
	if err != nil {
		return nil, err
	}
	enabled := map[string]bool{}
	for _, p := range conf.EnabledPlugins() {
		enabled[p.Name] = true
	}
	options = []CompatibilityOption{}
	for _, p := range plugin.All() {
		options = append(options, CompatibilityOption{
			Name: p.Name, Default: p.Default, Enabled: enabled[p.Name],
			TUNRules: p.TUNRules, TPROXYRules: p.TPROXYRules, Sets: p.Sets, Tunnel: p.Tunnel != nil,
		})
	}
	return options, nil
}

// UpdateCompatibility turns the compatibility options it names on or off, by name; an option it does not name keeps
// its setting, and the config names only those that differ from their default
// #route:"PUT /compatibility"#
func (s *ConfigsService) UpdateCompatibility(switches *map[string]bool) (err error) {
	if switches == nil {
		return errors.New("compatibility is nil")
	}
	if err := plugin.Check(*switches); err != nil {
		return fmt.Errorf("compatibility: %w", err)
	}
	return s.modify(func(conf *config.Config) error {
		conf.Compatibility = mergeSwitches(conf.Compatibility, *switches)
		return nil
	})
}

// mergeSwitches is current with switches set, less the options set to their default; nil when none is left.
func mergeSwitches(current, switches map[string]bool) map[string]bool {
	merged := maps.Clone(current)
	if merged == nil {
		merged = map[string]bool{}
	}
	maps.Copy(merged, switches)
	for _, name := range slices.Collect(maps.Keys(merged)) {
		if p, ok := plugin.Lookup(name); ok && p.Default == merged[name] {
			delete(merged, name)
		}
	}
	if len(merged) == 0 {
		return nil
	}
	return merged
}
