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

// TestValidateTUN covers the tun settings.
func TestValidateTUN(t *testing.T) {
	runValidateCases(t, []validateCase{
		{name: "tun_settings", conf: &Config{TUN: TUN{
			Name:         "utun9",
			Addresses:    []string{"10.99.0.1/24", "fd00::1/64"},
			MTU:          1400,
			Rules:        append([]string{"office=tcp->@office", "reject:quic", "pass:ssh"}, DefaultTUNRules...),
			Sets:         map[string][]string{"office": {"10.0.0.0/8", "fd00::/8", "192.0.2.1"}},
			StrictRoutes: true,
			Stack:        "mixed",
		}}},
		{name: "tun_gvisor_stack", conf: &Config{TUN: TUN{Stack: "gvisor"}}},
		{name: "tun_default_rules", conf: &Config{TUN: TUN{Rules: DefaultTUNRules}}},
		{name: "tun_mtu_bounds", conf: &Config{TUN: TUN{MTU: 65535}}},
		{name: "tun_name_with_slash", conf: &Config{TUN: TUN{Name: "a/b"}}, wantError: `tun.name "a/b" must not contain slashes nor start or end with whitespace`},
		{name: "tun_name_with_space", conf: &Config{TUN: TUN{Name: " a"}}, wantError: `tun.name " a" must not contain slashes nor start or end with whitespace`},
		{name: "tun_address_without_prefix", conf: &Config{TUN: TUN{Addresses: []string{"10.0.0.1"}}}, wantError: `tun.addresses[0] "10.0.0.1" must be an address with its prefix length, as 198.18.0.1/30`},
		{name: "tun_two_ipv4_addresses", conf: &Config{TUN: TUN{Addresses: []string{"10.0.0.1/24", "fd00::1/64", "10.0.1.1/24"}}}, wantError: `tun.addresses[2] "10.0.1.1/24" is the second address of its family, one per family is allowed`},
		{name: "tun_mtu_too_small", conf: &Config{TUN: TUN{MTU: 576}}, wantError: `tun.mtu 576 is out of range (1280-65535)`},
		{name: "tun_mixed_stack_with_one_peered_family", conf: &Config{TUN: TUN{Stack: "mixed", Addresses: []string{"10.0.0.1/32", "fd00::1/126"}}}},
		{name: "tun_mixed_stack_without_a_peer", conf: &Config{TUN: TUN{Stack: "mixed", Addresses: []string{"10.0.0.1/31", "fd00::1/128"}}}, wantError: `tun.stack "mixed" needs an address of a family ip keeps whose subnet holds another, as an IPv4 one of /30 or wider or an IPv6 one of /126 or wider; stack "gvisor" needs none`},
		{name: "tun_mixed_stack_peered_in_the_disabled_family_only", conf: &Config{IP: IP{DisableIPv4: true}, TUN: TUN{Stack: "mixed", Addresses: []string{"10.0.0.1/30", "fd00::1/128"}}}, wantError: `tun.stack "mixed" needs an address of a family ip keeps whose subnet holds another, as an IPv4 one of /30 or wider or an IPv6 one of /126 or wider; stack "gvisor" needs none`},
		{name: "tun_default_stack_without_a_peer", conf: &Config{TUN: TUN{Addresses: []string{"10.0.0.1/31", "fd00::1/128"}}}},
		{name: "tun_gvisor_stack_without_a_peer", conf: &Config{TUN: TUN{Stack: "gvisor", Addresses: []string{"10.0.0.1/32", "fd00::1/128"}}}},
		{name: "tun_mixed_stack_peered_in_the_kept_family", conf: &Config{IP: IP{DisableIPv4: true}, TUN: TUN{Stack: "mixed", Addresses: []string{"10.0.0.1/32", "fd00::1/64"}}}},
		{name: "tun_addresses_of_the_disabled_family_only", conf: &Config{IP: IP{DisableIPv6: true}, TUN: TUN{Addresses: []string{"fd00::1/64"}}}, wantError: `tun.addresses has no IPv4 address, the one family ip.disable_ipv6 keeps: the TUN would refuse every flow it captures`},
		{name: "tun_addresses_of_ipv4_only_without_ipv4", conf: &Config{IP: IP{DisableIPv4: true}, TUN: TUN{Addresses: []string{"10.0.0.1/30"}}}, wantError: `tun.addresses has no IPv6 address, the one family ip.disable_ipv4 keeps: the TUN would refuse every flow it captures`},
		{name: "tun_addresses_with_one_of_the_kept_family", conf: &Config{IP: IP{DisableIPv6: true}, TUN: TUN{Addresses: []string{"10.0.0.1/30", "fd00::1/64"}}}},
		{name: "tun_default_addresses_without_ipv6", conf: &Config{IP: IP{DisableIPv6: true}, TUN: TUN{Stack: "mixed"}}},
		{name: "tun_gvisor_stack_without_a_peer", conf: &Config{TUN: TUN{Stack: "gvisor", Addresses: []string{"10.0.0.1/32"}}}},
		{name: "tun_unknown_stack", conf: &Config{TUN: TUN{Stack: "system"}}, wantError: `tun.stack "system" is unknown (gvisor or mixed)`},
		{name: "tun_bad_rule", conf: &Config{TUN: TUN{Rules: []string{"tcp->example..com"}}}, wantError: `tun.rules[0]: rule "tcp->example..com": destination "example..com" has an empty label`},
		{name: "tun_unknown_set", conf: &Config{TUN: TUN{Rules: []string{"pass->@office", "tcp"}}}, wantError: `tun.rules[0] "pass->@office" names the set "office", which sets has not`},
		{name: "tun_bad_set_network", conf: &Config{TUN: TUN{Sets: map[string][]string{"office": {"lan"}}}}, wantError: `tun.sets.office[0] "lan" must be an IP or a CIDR`},
		{name: "tun_unreachable_rule", conf: &Config{TUN: TUN{Rules: []string{"tcp", "tcp->443"}}}, wantError: `tun.rules: rule 2 "tcp->443" is never reached, rule 1 "tcp" before it matches all of its traffic`},
		{name: "tun_rules_capture_nothing", conf: &Config{TUN: TUN{Rules: []string{"pass->@no_proxy"}}}, wantError: `tun.rules: no rule captures or rejects any traffic`},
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
		{name: "tproxy_rule_of_the_set_of_a_plugin_off_by_default", conf: &Config{TPROXY: TPROXY{Rules: []string{"tcp->@tailscale"}}}, wantError: `tproxy.rules[0] "tcp->@tailscale" names the set "tailscale", which sets has not`},
		{name: "tproxy_rule_of_a_set_named_as_that_of_a_plugin", conf: &Config{Compatibility: map[string]bool{"tailscale": false}, TPROXY: TPROXY{Rules: []string{"tcp->@tailscale"}, Sets: map[string][]string{"tailscale": {"100.100.0.0/16"}}}}},
		// A rule that a rule of a plugin leaves unreached is left out, as the overlay networks a TUN let through before the plugin did.
		{name: "tun_rule_a_plugin_leaves_unreached", conf: &Config{Compatibility: map[string]bool{"tailscale": true}, TUN: TUN{Rules: []string{"pass->100.64.0.0/10,fd7a:115c:a1e0::/48", "tcp", "udp"}}}},
		// The rules of a plugin are among the defaults; rules of the user's own are taken as written, without them.
		{name: "tun_own_rules_take_no_rule_of_a_plugin", conf: &Config{Compatibility: map[string]bool{"tailscale": true}, TUN: TUN{Rules: []string{"tcp->100.100.0.0/16"}}}},
		{name: "tun_rules_capturing_only_what_a_plugin_off_by_default_lets_through", conf: &Config{TUN: TUN{Rules: []string{"tcp->100.100.0.0/16"}}}},
		{name: "tproxy_unreachable_rule", conf: &Config{TPROXY: TPROXY{Rules: []string{"udp->53", "capture:udp->53"}}}, wantError: `tproxy.rules: rule 2 "udp->53" is never reached, rule 1 "udp->53" before it matches all of its traffic`},
		{name: "tproxy_unknown_backend", conf: &Config{TPROXY: TPROXY{Backend: "nft"}}, wantError: `tproxy.backend "nft" is unknown`},
		{name: "tproxy_bad_rule", conf: &Config{TPROXY: TPROXY{Rules: []string{"tcp", "drop:udp"}}}, wantError: `tproxy.rules[1]: rule "drop:udp": unknown "drop", the head of a rule is the action, capture, pass or reject, then the network, tcp or udp, or the protocol, tls, http, http2, ssh, socks4, socks5, quic, unknown, each optional and in lower case`},
		{name: "tproxy_unknown_set", conf: &Config{TPROXY: TPROXY{Rules: []string{"pass->@office", "tcp"}}}, wantError: `tproxy.rules[0] "pass->@office" names the set "office", which sets has not`},
		{name: "tproxy_unknown_source_set", conf: &Config{TPROXY: TPROXY{Rules: []string{"tcp<-@lan"}}}, wantError: `tproxy.rules[0] "tcp<-@lan" names the set "lan", which sets has not`},
		{name: "tproxy_bad_set_name", conf: &Config{TPROXY: TPROXY{Sets: map[string][]string{"1st": {"10.0.0.0/8"}}}}, wantError: `tproxy.sets: the name "1st" is not made of lower-case letters, digits, "-" and "_", starting with a letter`},
		{name: "tproxy_word_set_name", conf: &Config{TPROXY: TPROXY{Sets: map[string][]string{"local": {"10.0.0.0/8"}}}}, wantError: `tproxy.sets: the name "local" is a word of the rules`},
		{name: "tproxy_no_proxy_set", conf: &Config{TPROXY: TPROXY{Sets: map[string][]string{"no_proxy": {"10.0.0.0/8"}}}}, wantError: `tproxy.sets: "no_proxy" is a word of the rules and cannot be defined`},
		{name: "tproxy_empty_set", conf: &Config{TPROXY: TPROXY{Sets: map[string][]string{"office": nil}}}, wantError: `tproxy.sets.office has no IP or CIDR`},
		{name: "tproxy_bad_set_network", conf: &Config{TPROXY: TPROXY{Sets: map[string][]string{"office": {"lan"}}}}, wantError: `tproxy.sets.office[0] "lan" must be an IP or a CIDR`},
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
			name:      "capture_reserved_set",
			conf:      &Config{TPROXY: TPROXY{Sets: map[string][]string{TUNRoutesSet: {"10.0.0.0/8"}}}},
			wantError: `tproxy.sets: "tun_routes" is a word of the rules and cannot be defined`,
		},
		{
			name:      "capture_fake_ip_is_reserved",
			conf:      &Config{TUN: TUN{Sets: map[string][]string{FakeIPSet: {"10.0.0.0/8"}}}},
			wantError: `tun.sets: "fake_ip" is a word of the rules and cannot be defined`,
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
