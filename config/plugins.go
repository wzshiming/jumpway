package config

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/wzshiming/jumpway/plugin"
	"github.com/wzshiming/netflow/rule"
)

// WithPlugins is the TUN that plugins make of t: the rules of plugins before t's rules, or before DefaultTUNRules when t
// has none, and the sets of plugins beside t's own, which keep theirs over a set of the same name, see plugin.Sets.
func (t TUN) WithPlugins(plugins []plugin.Plugin) TUN {
	t.Rules = slices.Concat(plugin.TUNRules(plugins), orDefault(t.Rules, DefaultTUNRules))
	t.Sets = plugin.Sets(t.Sets, plugins)
	return t
}

// WithPlugins is the TPROXY capture that plugins make of t: the rules of plugins before t's rules, or before
// DefaultTPROXYRules when t has none, and the sets of plugins beside t's own, see TUN.WithPlugins.
func (t TPROXY) WithPlugins(plugins []plugin.Plugin) TPROXY {
	t.Rules = slices.Concat(plugin.TPROXYRules(plugins), orDefault(t.Rules, DefaultTPROXYRules))
	t.Sets = plugin.Sets(t.Sets, plugins)
	return t
}

// WithFakeIP is the TUN that captures the connections to the fake addresses of ranges before t's rules, or before
// DefaultTUNRules when t has none, see FakeIP: the TUN routes them, and the flows to them are decided by their domain.
// No range leaves t as it is.
func (t TUN) WithFakeIP(ranges []netip.Prefix) TUN {
	if len(ranges) != 0 {
		t.Rules = slices.Concat([]string{FakeIPRule(ranges)}, orDefault(t.Rules, DefaultTUNRules))
	}
	return t
}

// WithFakeIP is the TPROXY capture that captures the connections to the fake addresses of ranges before t's rules, or
// before DefaultTPROXYRules when t has none, see TUN.WithFakeIP.
func (t TPROXY) WithFakeIP(ranges []netip.Prefix) TPROXY {
	if len(ranges) != 0 {
		t.Rules = slices.Concat([]string{FakeIPRule(ranges)}, orDefault(t.Rules, DefaultTPROXYRules))
	}
	return t
}

// FakeIPRule is the rule that captures the connections and datagrams to the fake addresses of ranges, which are none.
func FakeIPRule(ranges []netip.Prefix) string {
	texts := make([]string, 0, len(ranges))
	for _, network := range ranges {
		texts = append(texts, network.String())
	}
	return "->" + strings.Join(texts, ",")
}

// orDefault is list, or defaults when list is empty.
func orDefault(list, defaults []string) []string {
	if len(list) == 0 {
		return defaults
	}
	return list
}

// Reachable is rules less each rule that one before it leaves unreached, matching all of its traffic, as rule.Check
// finds it: such as a rule of the entry's own that a rule of a plugin before it already decides, or one that the
// networks of an empty no_proxy no longer set apart. Such a rule matches nothing, and would keep the rules from being installed.
func Reachable(rules []rule.Rule, sets rule.Sets) []rule.Rule {
	kept := make([]rule.Rule, 0, len(rules))
	for _, r := range rules {
		candidate := append(slices.Clone(kept), r)
		if err := rule.Check(candidate, sets); err != nil &&
			strings.HasPrefix(err.Error(), fmt.Sprintf("rule %d ", len(candidate))) && strings.Contains(err.Error(), " is never reached, ") {
			continue
		}
		kept = append(kept, r)
	}
	return kept
}
