package config

import (
	"fmt"
	"slices"
	"strings"

	"github.com/wzshiming/jumpway/settings/plugin"
	"github.com/wzshiming/netflow/rule"
)

// WithDefaults is t as the TUN of the transparent proxy of mode takes it: its rules, or TUNDefaultRules when it has
// none, and its sets beside those of plugins, which keep theirs over a set of the same name, see plugin.Sets.
func (t TUN) WithDefaults(mode string, plugins []plugin.Plugin) TUN {
	t.Rules = orDefault(t.Rules, TUNDefaultRules(mode, plugins))
	t.Sets = plugin.Sets(t.Sets, plugins)
	return t
}

// WithDefaults is t as the TPROXY capture of the transparent proxy of mode and of the families of ip takes it: its
// rules, or TPROXYDefaultRules when it has none, and its sets beside those of plugins, see TUN.WithDefaults.
func (t TPROXY) WithDefaults(mode string, ip IP, plugins []plugin.Plugin) TPROXY {
	t.Rules = orDefault(t.Rules, TPROXYDefaultRules(mode, ip, plugins))
	t.Sets = plugin.Sets(t.Sets, plugins)
	return t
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
