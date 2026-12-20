package config

import (
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wzshiming/jumpway/plugin"
	"github.com/wzshiming/netflow/rule"
)

// TestWithDefaults has an entry without rules of its own take the defaults of the mode, the rule of the fake addresses
// and those of the plugins first, and one with rules of its own take them as they are written.
func TestWithDefaults(t *testing.T) {
	plugins := plugin.Enabled(map[string]bool{"tailscale": true})
	tun := TUN{MTU: 1400}.WithDefaults(CaptureTUN, plugins)
	if want := slices.Concat([]string{FakeIPRule, "pass->@tailscale"}, DefaultTUNRules); !slices.Equal(tun.Rules, want) || tun.MTU != 1400 {
		t.Errorf("TUN.WithDefaults = %+v, want the rules %v", tun, want)
	}
	if want := map[string][]string{"tailscale": plugin.TailscaleNetworks}; !reflect.DeepEqual(tun.Sets, want) {
		t.Errorf("TUN.WithDefaults sets = %v, want %v", tun.Sets, want)
	}
	own := TPROXY{Rules: []string{"tcp"}, Sets: map[string][]string{"tailscale": {"100.100.0.0/16"}}}
	tproxy := own.WithDefaults(CaptureAuto, IP{}, plugins)
	if !slices.Equal(tproxy.Rules, []string{"tcp"}) || !reflect.DeepEqual(tproxy.Sets, own.Sets) {
		t.Errorf("TPROXY.WithDefaults = %+v, want its own rule alone and the set of its own", tproxy)
	}
	tproxy = TPROXY{}.WithDefaults(CaptureTPROXY, IP{}, []plugin.Plugin{{Name: "a", TPROXYRules: []string{"pass:udp->3478"}}})
	if want := slices.Concat([]string{FakeIPRule, "pass:udp->3478"}, DefaultTPROXYRules); !slices.Equal(tproxy.Rules, want) {
		t.Errorf("TPROXY.WithDefaults = %+v, want the rules %v", tproxy, want)
	}
	// auto leaves what comes from the TUN's addresses to the TUN, before every other rule.
	if got, want := TPROXYDefaultRules(CaptureAuto, IP{}, nil), slices.Concat([]string{AutoTUNShareRule, FakeIPRule}, DefaultTPROXYRules); !slices.Equal(got, want) {
		t.Errorf("TPROXYDefaultRules(auto) = %v, want %v", got, want)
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

// TestTPROXYDefaultRulesRejectDisabledFamily has the TPROXY defaults refuse a family ip disables in the packet filter,
// after the DNS queries and the reserved blocks, the machine itself and no_proxy, which it keeps, and before the rules
// that capture the rest; the rules a share writes out as one's own do not.
func TestTPROXYDefaultRulesRejectDisabledFamily(t *testing.T) {
	for _, test := range []struct {
		ip     IP
		reject string
	}{
		{IP{DisableIPv6: true}, "reject->@" + PublicIPv6Set},
		{IP{DisableIPv4: true}, "reject->@" + PublicIPv4Set},
	} {
		for _, mode := range []string{CaptureTPROXY, CaptureAuto} {
			got := TPROXYDefaultRules(mode, test.ip, nil)
			at := slices.Index(got, test.reject)
			if at < 0 || at != slices.Index(got, "pass->@reserved,@local,@"+NoProxySet)+1 || got[at+1] != "tcp" {
				t.Errorf("TPROXYDefaultRules(%s, %+v) = %v, want %q right after the pass of the reserved blocks", mode, test.ip, got, test.reject)
			}
			if slices.Index(got, "udp->53") > at || slices.Index(got, "tcp->53") > at {
				t.Errorf("TPROXYDefaultRules(%s, %+v) = %v, want the DNS queries captured before %q", mode, test.ip, got, test.reject)
			}
			// The preset is still recognized, and a share of its own keeps no reject.
			conf := &Config{Capture: Capture{Mode: mode}, IP: test.ip}
			if got, ok := MatchAssign(conf, nil); !ok || got != CapturePresets[mode] {
				t.Errorf("MatchAssign of the defaults of %s with %+v = %+v, %v; want the preset", mode, test.ip, got, ok)
			}
			split := Assign{TCP4: CaptureTUN, TCP6: CaptureTPROXY, UDP4: CaptureTUN, UDP6: CaptureTPROXY}
			if _, _, tproxy, _ := ComposeRules(split, test.ip, nil); slices.Contains(tproxy, test.reject) {
				t.Errorf("ComposeRules of a share of its own with %+v wrote %q: %v", test.ip, test.reject, tproxy)
			}
		}
	}
	if got := TPROXYDefaultRules(CaptureTPROXY, IP{}, nil); slices.ContainsFunc(got, func(r string) bool { return strings.HasPrefix(r, "reject") }) {
		t.Errorf("TPROXYDefaultRules with both families = %v, want no reject", got)
	}
}
