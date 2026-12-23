package config

import (
	"slices"
	"testing"

	"github.com/wzshiming/netflow/rule"
)

// TestValidateIP covers the ip settings.
func TestValidateIP(t *testing.T) {
	runValidateCases(t, []validateCase{
		{name: "ip_disable_ipv4", conf: &Config{IP: IP{DisableIPv4: true}}},
		{name: "ip_disable_ipv6_with_a_dns_server", conf: &Config{DNS: defaultDNS("tcp://1.1.1.1:53"), IP: IP{DisableIPv6: true}}},
		{
			name:      "ip_disable_both_families",
			conf:      &Config{IP: IP{DisableIPv4: true, DisableIPv6: true}},
			wantError: "ip.disable_ipv4 and ip.disable_ipv6 cannot both be set: no address would be left",
		},
	})
}

// TestValidateTPROXY covers the tproxy settings.
func TestValidateTPROXY(t *testing.T) {
	runValidateCases(t, []validateCase{
		{name: "tproxy_settings", conf: &Config{TPROXY: TPROXY{
			Backend: "pf",
			Rules:   append([]string{"capture:udp->853", "office=tcp->192.168.1.1,@office", "pass:udp->3478", "reject:quic", "pass:tls->example.com:443<-@office"}, DefaultTPROXYRules...),
			Sets:    map[string][]string{"office": {"10.0.0.0/8", "fd00::/8", "192.0.2.1"}},
		}}},
		{name: "tproxy_iptables", conf: &Config{TPROXY: TPROXY{Backend: "iptables"}}},
		{name: "tproxy_nftables", conf: &Config{TPROXY: TPROXY{Backend: "nftables"}}},
		{name: "tproxy_default_rules", conf: &Config{TPROXY: TPROXY{Rules: DefaultTPROXYRules}}},
		{name: "tproxy_windivert", conf: &Config{TPROXY: TPROXY{Backend: "windivert"}}},
		{name: "compatibility_tailscale_on", conf: &Config{Compatibility: map[string]bool{"tailscale": true}}},
		{name: "compatibility_tailscale_off", conf: &Config{Compatibility: map[string]bool{"tailscale": false}}},
		{name: "compatibility_unknown", conf: &Config{Compatibility: map[string]bool{"tailscale": true, "zerotier": false}}, wantError: `compatibility: "zerotier" is unknown, the known ones are [tailscale]`},
		// The rules name the sets of the plugins as their own, and their own sets take precedence.
		{name: "tproxy_rule_of_the_set_of_a_plugin", conf: &Config{Compatibility: map[string]bool{"tailscale": true}, TPROXY: TPROXY{Rules: append([]string{"tcp->@tailscale"}, DefaultTPROXYRules...)}}},
		{name: "tproxy_rule_of_a_set_named_as_that_of_a_plugin", conf: &Config{Compatibility: map[string]bool{"tailscale": false}, TPROXY: TPROXY{Rules: []string{"tcp->@tailscale"}, Sets: map[string][]string{"tailscale": {"100.100.0.0/16"}}}}},
		// A rule that a rule of a plugin leaves unreached is left out, as the overlay networks a TUN let through before the plugin did.
		{name: "tun_rule_a_plugin_leaves_unreached", conf: &Config{Compatibility: map[string]bool{"tailscale": true}, TUN: TUN{Rules: []string{"pass->100.64.0.0/10,fd7a:115c:a1e0::/48", "tcp", "udp"}}}},
		// The rules of a plugin are among the defaults; rules of the user's own are taken as written, without them.
		{name: "tun_own_rules_take_no_rule_of_a_plugin", conf: &Config{Compatibility: map[string]bool{"tailscale": true}, TUN: TUN{Rules: []string{"tcp->100.100.0.0/16"}}}},
		{name: "tun_rules_capturing_only_what_a_plugin_off_by_default_lets_through", conf: &Config{TUN: TUN{Rules: []string{"tcp->100.100.0.0/16"}}}},
	})
}

// TestValidateCapture covers the capture selection.
func TestValidateCapture(t *testing.T) {
	runValidateCases(t, []validateCase{
		{
			name: "capture_tun",
			conf: &Config{Capture: Capture{Mode: CaptureTUN, Rule: "a"}},
		},
		{
			// The rule need not exist: one that cannot carry the entry leaves it off.
			name: "capture_tproxy_of_a_missing_rule",
			conf: &Config{Capture: Capture{Mode: CaptureTPROXY, Rule: "missing"}},
		},
		{
			name:      "capture_unknown_mode",
			conf:      &Config{Capture: Capture{Mode: "redirect", Rule: "a"}},
			wantError: `capture.mode "redirect" is not one of tun, tproxy, auto`,
		},
		{
			name: "capture_off_keeps_the_mode",
			conf: &Config{Capture: Capture{Mode: CaptureAuto}},
		},
		{
			name: "capture_rule_without_mode",
			conf: &Config{Capture: Capture{Rule: "a"}},
		},
		{
			name:      "capture_public_set_is_reserved",
			conf:      &Config{TPROXY: TPROXY{Sets: map[string][]string{PublicIPv4Set: {"10.0.0.0/8"}}}},
			wantError: `tproxy.sets: "public_ipv4" is a word of the rules and cannot be defined`,
		},
		{
			// The rules of the user name the sets of the defaults as the defaults do.
			name: "capture_own_rules_name_fake_ip",
			conf: &Config{TPROXY: TPROXY{Rules: []string{"->@fake_ip", "pass<-198.18.0.1", "udp->53", "tcp"}}, Capture: Capture{Mode: CaptureAuto}},
		},
	})
}

// TestCaptureEntries covers which entries each preset runs.
func TestCaptureEntries(t *testing.T) {
	for mode, want := range map[string][]string{
		"":            {CaptureTUN},
		CaptureTUN:    {CaptureTUN},
		CaptureTPROXY: {CaptureTPROXY},
		CaptureAuto:   {CaptureTPROXY, CaptureTUN},
	} {
		if got := (Capture{Mode: mode}).Entries(); !slices.Equal(got, want) {
			t.Errorf("Capture{Mode: %q}.Entries() = %v, want %v", mode, got, want)
		}
	}
	for _, mode := range CapturePresetNames {
		for _, ip := range []IP{{}, {DisableIPv4: true}, {DisableIPv6: true}} {
			for _, rules := range [][]string{TUNDefaultRules(mode, nil), TPROXYDefaultRules(mode, ip, nil)} {
				for _, text := range rules {
					if _, err := rule.Parse(text); err != nil {
						t.Errorf("default rule %q of %s with %+v: %v", text, mode, ip, err)
					}
				}
			}
		}
	}
}
