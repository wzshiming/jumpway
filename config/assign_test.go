package config

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wzshiming/jumpway/plugin"
)

// TestComposeRules writes shares out as rules: a preset as the defaults of its mode, any other as the guards of each
// entry before its defaults, which the entries then take as rules of their own.
func TestComposeRules(t *testing.T) {
	plugins := plugin.Enabled(map[string]bool{"tailscale": true})
	for mode, a := range CapturePresets {
		m, tun, tproxy, defaults := ComposeRules(a, IP{}, plugins)
		if m != mode || !defaults {
			t.Errorf("preset %s composes mode %q, defaults %v", mode, m, defaults)
		}
		if a.Uses(CaptureTUN) != (tun != nil) || a.Uses(CaptureTPROXY) != (tproxy != nil) {
			t.Errorf("preset %s composes rules for the entries it does not run: %v / %v", mode, tun, tproxy)
		}
	}
	// IPv4 through the TUN, IPv6 and every DNS query through TPROXY.
	split := Assign{TCP4: CaptureTUN, TCP6: CaptureTPROXY, UDP4: CaptureTUN, UDP6: CaptureTPROXY, DNS: CaptureTPROXY}
	mode, tun, tproxy, defaults := ComposeRules(split, IP{}, plugins)
	if mode != CaptureAuto || defaults {
		t.Fatalf("split composes mode %q, defaults %v", mode, defaults)
	}
	if want := slices.Concat([]string{"pass->::/0", FakeIPRule, "pass->@tailscale"}, DefaultTUNRules); !slices.Equal(tun, want) {
		t.Errorf("tun rules = %q, want %q", tun, want)
	}
	if want := slices.Concat([]string{"pass->0.0.0.0/0:1..52,0.0.0.0/0:54..65535<-@tun_addresses", FakeIPRule}, DefaultTPROXYRules); !slices.Equal(tproxy, want) {
		t.Errorf("tproxy rules = %q, want %q", tproxy, want)
	}
	conf := &Config{Capture: Capture{Mode: mode}, TUN: TUN{Rules: tun}, TPROXY: TPROXY{Rules: tproxy}, Compatibility: map[string]bool{"tailscale": true}}
	if err := Validate(conf); err != nil {
		t.Fatalf("the composed rules do not validate: %v", err)
	}
}

// TestMatchAssignReadsEveryShareBack composes every share and reads it back from the config that holds it.
func TestMatchAssignReadsEveryShareBack(t *testing.T) {
	entries := []string{CaptureTUN, CaptureTPROXY}
	for _, tcp4 := range entries {
		for _, tcp6 := range entries {
			for _, udp4 := range entries {
				for _, udp6 := range entries {
					for _, dns := range []string{"", CaptureTUN, CaptureTPROXY} {
						a := Assign{TCP4: tcp4, TCP6: tcp6, UDP4: udp4, UDP6: udp6, DNS: dns}
						mode, tun, tproxy, defaults := ComposeRules(a, IP{}, nil)
						conf := &Config{Capture: Capture{Mode: mode}}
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
	all := CapturePresets[CaptureTUN]
	all.Backstop = true
	if mode, _, tproxy, defaults := ComposeRules(all, IP{}, nil); mode != CaptureAuto || !defaults || tproxy[0] != AutoTUNShareRule {
		t.Errorf("a TUN with a backstop composes mode %q, defaults %v, tproxy %v; want the defaults of auto", mode, defaults, tproxy)
	}
	for _, a := range []Assign{CapturePresets[CaptureTPROXY], {TCP4: CaptureTPROXY, TCP6: CaptureTPROXY, UDP4: CaptureTUN, UDP6: CaptureTUN}} {
		b := a
		b.Backstop = true
		if composeKey(a) != composeKey(b) {
			t.Errorf("a backstop changes what %+v writes out: %q, want %q", a, composeKey(b), composeKey(a))
		}
	}
	// Rules edited by hand match no share.
	if _, ok := MatchAssign(&Config{TUN: TUN{Rules: []string{"tcp"}}}, nil); ok {
		t.Error("rules of one's own read back as a share")
	}
}

// composeKey is what a share writes out, which two shares of the same rules share.
func composeKey(a Assign) string {
	mode, tun, tproxy, _ := ComposeRules(a, IP{}, nil)
	return mode + "|" + strings.Join(tun, "\n") + "|" + strings.Join(tproxy, "\n")
}

// TestDescribeRules tells which rule decides each part of the traffic first.
func TestDescribeRules(t *testing.T) {
	roles := DescribeRules([]string{"pass->::/0", FakeIPRule, "pass->@tailscale", "udp->53", "pass->@reserved", "tcp", "udp"}, plugin.Enabled(map[string]bool{"tailscale": true}))
	want := []RuleRole{
		{Rule: "pass->::/0", Decides: []PartDecision{{"tcp6", "pass"}, {"udp6", "pass"}, {"dns", "pass"}}},
		{Rule: FakeIPRule, Source: FakeIPSet},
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
	roles := DescribeRules(DefaultAutoTPROXYRules, nil)
	decides := map[string][]PartDecision{}
	for _, role := range roles {
		decides[role.Rule] = role.Decides
	}
	if want := []PartDecision{{"tcp4", "pass"}, {"tcp6", "pass"}, {"udp4", "pass"}, {"udp6", "pass"}, {"dns", "pass"}}; !reflect.DeepEqual(decides[AutoTUNShareRule], want) {
		t.Errorf("%s decides %v, want %v", AutoTUNShareRule, decides[AutoTUNShareRule], want)
	}
	for _, network := range []string{"tcp", "udp"} {
		if got := decides[network]; len(got) != 0 {
			t.Errorf("%s decides %v of the parts, want none: they come from the TUN's addresses", network, got)
		}
	}
	if got, ok := MatchAssign(&Config{Capture: Capture{Mode: CaptureAuto}}, nil); !ok || got != CapturePresets[CaptureAuto] {
		t.Errorf("MatchAssign of auto's defaults = %+v, %v; want the preset auto", got, ok)
	}
}
