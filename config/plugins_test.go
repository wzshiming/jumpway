package config

import (
	"net/netip"
	"reflect"
	"slices"
	"testing"

	"github.com/wzshiming/jumpway/plugin"
	"github.com/wzshiming/netflow/rule"
)

func TestWithPlugins(t *testing.T) {
	plugins := plugin.Enabled(map[string]bool{"tailscale": true})
	tun := TUN{MTU: 1400}.WithPlugins(plugins)
	if want := append([]string{"pass->@tailscale"}, DefaultTUNRules...); !slices.Equal(tun.Rules, want) || tun.MTU != 1400 {
		t.Errorf("TUN.WithPlugins = %+v, want the rules %v", tun, want)
	}
	if want := map[string][]string{"tailscale": plugin.TailscaleNetworks}; !reflect.DeepEqual(tun.Sets, want) {
		t.Errorf("TUN.WithPlugins sets = %v, want %v", tun.Sets, want)
	}
	own := TPROXY{Rules: []string{"tcp"}, Sets: map[string][]string{"tailscale": {"100.100.0.0/16"}}}
	tproxy := own.WithPlugins(plugins)
	if !slices.Equal(tproxy.Rules, []string{"tcp"}) || !reflect.DeepEqual(tproxy.Sets, own.Sets) {
		t.Errorf("TPROXY.WithPlugins = %+v, want its own rule, as tailscale puts none before it, and the set of its own", tproxy)
	}
	tproxy = TPROXY{}.WithPlugins([]plugin.Plugin{{Name: "a", TPROXYRules: []string{"pass:udp->3478"}}})
	if want := append([]string{"pass:udp->3478"}, DefaultTPROXYRules...); !slices.Equal(tproxy.Rules, want) {
		t.Errorf("TPROXY.WithPlugins = %+v, want the rules %v", tproxy, want)
	}
	if off := (TUN{}).WithPlugins(nil); !slices.Equal(off.Rules, DefaultTUNRules) || off.Sets != nil {
		t.Errorf("TUN.WithPlugins without plugins = %+v, want the default rules", off)
	}
}

func TestReachable(t *testing.T) {
	parse := func(texts ...string) []rule.Rule {
		var rules []rule.Rule
		for _, text := range texts {
			r, err := rule.Parse(text)
			if err != nil {
				t.Fatal(err)
			}
			rules = append(rules, r)
		}
		return rules
	}
	sets := rule.Sets{"tailscale": {netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("fd7a:115c:a1e0::/48")}}
	got := Reachable(parse("pass->@tailscale", "pass->100.64.0.0/10,fd7a:115c:a1e0::/48", "tcp->100.100.0.0/16", "pass->100.64.0.0/10,10.0.0.0/8", "tcp", "tcp->443", "udp"), sets)
	if want := parse("pass->@tailscale", "pass->100.64.0.0/10,10.0.0.0/8", "tcp", "udp"); !reflect.DeepEqual(got, want) {
		t.Fatalf("Reachable = %v, want %v", got, want)
	}
}
