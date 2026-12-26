package captureshare

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wzshiming/jumpway/settings/config"
	"github.com/wzshiming/jumpway/settings/plugin"
)

// TestComposeRules writes shares out as rules: a preset as the defaults of its mode, any other as the guards of each
// entry before its defaults, which the entries then take as rules of their own.
func TestComposeRules(t *testing.T) {
	plugins := plugin.Enabled(map[string]bool{"tailscale": true})
	for mode, a := range CapturePresets {
		m, tun, tproxy, defaults := ComposeRules(a, config.IP{}, plugins)
		if m != mode || !defaults {
			t.Errorf("preset %s composes mode %q, defaults %v", mode, m, defaults)
		}
		if a.Uses(config.CaptureTUN) != (tun != nil) || a.Uses(config.CaptureTPROXY) != (tproxy != nil) {
			t.Errorf("preset %s composes rules for the entries it does not run: %v / %v", mode, tun, tproxy)
		}
	}
	// IPv4 through the TUN, IPv6 and every DNS query through TPROXY.
	split := Assign{TCP4: config.CaptureTUN, TCP6: config.CaptureTPROXY, UDP4: config.CaptureTUN, UDP6: config.CaptureTPROXY, DNS: config.CaptureTPROXY}
	mode, tun, tproxy, defaults := ComposeRules(split, config.IP{}, plugins)
	if mode != config.CaptureAuto || defaults {
		t.Fatalf("split composes mode %q, defaults %v", mode, defaults)
	}
	if want := slices.Concat([]string{"pass->::/0", config.FakeIPRule, "pass->@tailscale"}, config.DefaultTUNRules); !slices.Equal(tun, want) {
		t.Errorf("tun rules = %q, want %q", tun, want)
	}
	if want := slices.Concat([]string{"pass->0.0.0.0/0:1..52,0.0.0.0/0:54..65535<-@tun_addresses", config.FakeIPRule}, config.DefaultTPROXYRules); !slices.Equal(tproxy, want) {
		t.Errorf("tproxy rules = %q, want %q", tproxy, want)
	}
	conf := &config.Config{Capture: config.Capture{Mode: mode}, TUN: config.TUN{Rules: tun}, TPROXY: config.TPROXY{Rules: tproxy}, Compatibility: map[string]bool{"tailscale": true}}
	if err := config.Validate(conf); err != nil {
		t.Fatalf("the composed rules do not validate: %v", err)
	}
}

// TestMatchAssignReadsEveryShareBack composes every share and reads it back from the config that holds it.
func TestMatchAssignReadsEveryShareBack(t *testing.T) {
	entries := []string{config.CaptureTUN, config.CaptureTPROXY}
	for _, tcp4 := range entries {
		for _, tcp6 := range entries {
			for _, udp4 := range entries {
				for _, udp6 := range entries {
					for _, dns := range []string{"", config.CaptureTUN, config.CaptureTPROXY} {
						a := Assign{TCP4: tcp4, TCP6: tcp6, UDP4: udp4, UDP6: udp6, DNS: dns}
						mode, tun, tproxy, defaults := ComposeRules(a, config.IP{}, nil)
						conf := &config.Config{Capture: config.Capture{Mode: mode}}
						if !defaults {
							conf.TUN.Rules, conf.TPROXY.Rules = tun, tproxy
						}
						got, ok := MatchAssign(conf, nil)
						if !ok || composeKey(got) != composeKey(a) {
							t.Errorf("share %+v reads back as %+v, %v", a, got, ok)
						}
					}
				}
			}
		}
	}
	// The TPROXY entry behind the TUN is the preset auto, and changes nothing where it takes a part already.
	all := CapturePresets[config.CaptureTUN]
	all.Backstop = true
	if mode, _, tproxy, defaults := ComposeRules(all, config.IP{}, nil); mode != config.CaptureAuto || !defaults || tproxy[0] != config.AutoTUNShareRule {
		t.Errorf("a TUN with a backstop composes mode %q, defaults %v, tproxy %v; want the defaults of auto", mode, defaults, tproxy)
	}
	for _, a := range []Assign{CapturePresets[config.CaptureTPROXY], {TCP4: config.CaptureTPROXY, TCP6: config.CaptureTPROXY, UDP4: config.CaptureTUN, UDP6: config.CaptureTUN}} {
		b := a
		b.Backstop = true
		if composeKey(a) != composeKey(b) {
			t.Errorf("a backstop changes what %+v writes out: %q, want %q", a, composeKey(b), composeKey(a))
		}
	}
	// Rules edited by hand match no share.
	if _, ok := MatchAssign(&config.Config{TUN: config.TUN{Rules: []string{"tcp"}}}, nil); ok {
		t.Error("rules of one's own read back as a share")
	}
}

// composeKey is what a share writes out, which two shares of the same rules share.
func composeKey(a Assign) string {
	mode, tun, tproxy, _ := ComposeRules(a, config.IP{}, nil)
	return mode + "|" + strings.Join(tun, "\n") + "|" + strings.Join(tproxy, "\n")
}

// TestDescribeRules tells which rule decides each part of the traffic first.
func TestDescribeRules(t *testing.T) {
	roles := DescribeRules([]string{"pass->::/0", config.FakeIPRule, "pass->@tailscale", "udp->53", "pass->@reserved", "tcp", "udp"}, plugin.Enabled(map[string]bool{"tailscale": true}))
	want := []RuleRole{
		{Rule: "pass->::/0", Decides: []PartDecision{{"tcp6", "pass"}, {"udp6", "pass"}, {"dns", "pass"}}},
		{Rule: config.FakeIPRule, Source: config.FakeIPSet},
		{Rule: "pass->@tailscale", Source: "tailscale"},
		{Rule: "udp->53", Decides: []PartDecision{{"dns", "capture"}}},
		{Rule: "pass->@reserved"},
		{Rule: "tcp", Decides: []PartDecision{{"tcp4", "capture"}, {"dns", "capture"}}},
		{Rule: "udp", Decides: []PartDecision{{"udp4", "capture"}}},
	}
	if !reflect.DeepEqual(roles, want) {
		t.Errorf("DescribeRules = %+v, want %+v", roles, want)
	}
}

// TestDescribeAutoTPROXYRules has the TPROXY defaults of auto let what comes from the TUN's addresses through to the TUN.
func TestDescribeAutoTPROXYRules(t *testing.T) {
	roles := DescribeRules(slices.Concat([]string{config.AutoTUNShareRule}, config.DefaultTPROXYRules), nil)
	decides := map[string][]PartDecision{}
	for _, role := range roles {
		decides[role.Rule] = role.Decides
	}
	if want := []PartDecision{{"tcp4", "pass"}, {"tcp6", "pass"}, {"udp4", "pass"}, {"udp6", "pass"}, {"dns", "pass"}}; !reflect.DeepEqual(decides[config.AutoTUNShareRule], want) {
		t.Errorf("%s decides %v, want %v", config.AutoTUNShareRule, decides[config.AutoTUNShareRule], want)
	}
	for _, network := range []string{"tcp", "udp"} {
		if got := decides[network]; len(got) != 0 {
			t.Errorf("%s decides %v of the parts, want none: they come from the TUN's addresses", network, got)
		}
	}
	if got, ok := MatchAssign(&config.Config{Capture: config.Capture{Mode: config.CaptureAuto}}, nil); !ok || got != CapturePresets[config.CaptureAuto] {
		t.Errorf("MatchAssign of auto's defaults = %+v, %v; want the preset auto", got, ok)
	}
}

// A family ip disables changes no share: the preset is still recognized, and a share of its own keeps no reject.
func TestSharesWithADisabledFamily(t *testing.T) {
	for reject, ip := range map[string]config.IP{
		"reject->@" + config.PublicIPv6Set: {DisableIPv6: true},
		"reject->@" + config.PublicIPv4Set: {DisableIPv4: true},
	} {
		for _, mode := range []string{config.CaptureTPROXY, config.CaptureAuto} {
			conf := &config.Config{Capture: config.Capture{Mode: mode}, IP: ip}
			if got, ok := MatchAssign(conf, nil); !ok || got != CapturePresets[mode] {
				t.Errorf("MatchAssign of the defaults of %s with %+v = %+v, %v; want the preset", mode, ip, got, ok)
			}
		}
		split := Assign{TCP4: config.CaptureTUN, TCP6: config.CaptureTPROXY, UDP4: config.CaptureTUN, UDP6: config.CaptureTPROXY}
		if _, _, tproxy, _ := ComposeRules(split, ip, nil); slices.Contains(tproxy, reject) {
			t.Errorf("ComposeRules of a share of its own with %+v wrote %q: %v", ip, reject, tproxy)
		}
	}
}
