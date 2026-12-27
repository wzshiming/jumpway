package config

import (
	"github.com/wzshiming/jumpway/settings/plugin"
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
