package config

import (
	"testing"
)

// TestValidateDNS covers the dns settings, the servers among them.
func TestValidateDNS(t *testing.T) {
	runValidateCases(t, []validateCase{
		{name: "dns_options", conf: &Config{DNS: DNS{Mode: "tcp", Server: "1.1.1.1:53", Idle: 30}}},
		{name: "dns_ipv6_server", conf: &Config{DNS: DNS{Server: "[2606:4700::1111]:65535"}}},
		{name: "dns_udp_mode", conf: &Config{DNS: DNS{Mode: "udp"}}},
		{name: "dns_pass_mode", conf: &Config{DNS: DNS{Mode: "pass"}}},
		// In udp mode JumpWay answers the queries, so the settings of how it asks take effect: the servers keep their
		// own protocol, and the server each query was sent to, asked over UDP, goes through dns.rule or from this machine.
		{name: "dns_udp_mode_with_servers", conf: &Config{DNS: DNS{Mode: "udp", Servers: []string{"tcp://8.8.8.8", "1.1.1.1"}}}},
		{name: "dns_udp_mode_with_rule_and_idle", conf: &Config{DNS: DNS{Mode: "udp", Rule: "p", Idle: 5}, Rules: []Rule{{Name: "p"}}}},
		{name: "dns_udp_mode_direct", conf: &Config{DNS: DNS{Mode: "udp", Direct: true}}},
		{name: "dns_named_server", conf: &Config{DNS: DNS{Server: "dns.example:1"}}},
		{name: "dns_servers", conf: &Config{DNS: DNS{Servers: []string{"1.1.1.1:53", "udp://[2606:4700::1111]", "tcp://8.8.8.8", "tcp://dns.example", "tls://dns.google", "tls://[2606:4700::1111]:853?sni=one.one.one.one"}}}},
		{name: "dns_rule", conf: &Config{DNS: DNS{Servers: []string{"tls://dns.google"}, Rule: "p"}, Rules: []Rule{{Name: "p", Disabled: true}}}},
		{name: "dns_direct", conf: &Config{DNS: DNS{Servers: []string{"8.8.8.8:53"}, Direct: true}}},
		// The servers keep the same protocol and address: those of udp:// and of host[:port] are one, those of tcp:// another.
		{name: "dns_servers_of_another_protocol", conf: &Config{DNS: DNS{Servers: []string{"8.8.8.8:53", "tcp://8.8.8.8"}}}},
		{name: "dns_tls_server_of_a_name_without_ipv6", conf: &Config{IP: IP{DisableIPv6: true}, DNS: DNS{Servers: []string{"tls://dns.google"}}}},
		{name: "dns_server_of_the_disabled_family", conf: &Config{IP: IP{DisableIPv6: true}, DNS: DNS{Server: "[2606:4700::1111]:53"}}, wantError: `dns.server "[2606:4700::1111]:53" is an IPv6 address, the family ip.disable_ipv6 leaves out`},
		{name: "dns_mapped_server_without_ipv4", conf: &Config{IP: IP{DisableIPv4: true}, DNS: DNS{Server: "[::ffff:1.1.1.1]:53"}}, wantError: `dns.server "[::ffff:1.1.1.1]:53" is an IPv4 address, the family ip.disable_ipv4 leaves out`},
		{name: "dns_named_server_without_ipv6", conf: &Config{IP: IP{DisableIPv6: true}, DNS: DNS{Server: "dns.example:53"}}},
		{
			name:      "dns_server_and_servers",
			conf:      &Config{DNS: DNS{Server: "1.1.1.1:53", Servers: []string{"8.8.8.8:53"}}},
			wantError: `dns.server and dns.servers cannot both be set, list the server in dns.servers`,
		},
		{
			name:      "dns_servers_in_pass_mode",
			conf:      &Config{DNS: DNS{Mode: "pass", Servers: []string{"8.8.8.8:53"}}},
			wantError: `dns.mode pass leaves the queries alone and takes no other dns setting: remove it to have JumpWay answer them`,
		},
		{
			name:      "dns_servers_repeated",
			conf:      &Config{DNS: DNS{Servers: []string{"tls://1.1.1.1", "8.8.8.8:53", "tls://1.1.1.1:853"}}},
			wantError: `dns.servers[2] "tls://1.1.1.1:853" repeats dns.servers[0]`,
		},
		{
			name:      "dns_servers_unknown_scheme",
			conf:      &Config{DNS: DNS{Servers: []string{"8.8.8.8:53", "https://dns.google/dns-query"}}},
			wantError: `dns.servers[1] "https://dns.google/dns-query" scheme "https" is unknown, use udp://, tcp:// or tls://`,
		},
		{
			name:      "dns_servers_of_the_disabled_family",
			conf:      &Config{IP: IP{DisableIPv4: true}, DNS: DNS{Servers: []string{"tls://1.1.1.1"}}},
			wantError: `dns.servers[0] "tls://1.1.1.1" is an IPv4 address, the family ip.disable_ipv4 leaves out`,
		},
		{
			name:      "dns_server_without_port",
			conf:      &Config{DNS: DNS{Server: "1.1.1.1"}},
			wantError: `dns.server "1.1.1.1" must be host:port`,
		},
		{
			name:      "dns_server_without_host",
			conf:      &Config{DNS: DNS{Server: ":53"}},
			wantError: `dns.server ":53" must be host:port`,
		},
		{
			name:      "dns_server_port_zero",
			conf:      &Config{DNS: DNS{Server: "1.1.1.1:0"}},
			wantError: `dns.server "1.1.1.1:0" port must be a number from 1 to 65535`,
		},
		{
			name:      "dns_server_port_too_large",
			conf:      &Config{DNS: DNS{Server: "1.1.1.1:65536"}},
			wantError: `dns.server "1.1.1.1:65536" port must be a number from 1 to 65535`,
		},
		{
			name:      "dns_server_named_port",
			conf:      &Config{DNS: DNS{Server: "1.1.1.1:domain"}},
			wantError: `dns.server "1.1.1.1:domain" port must be a number from 1 to 65535`,
		},
		{
			name:      "dns_server_empty_port",
			conf:      &Config{DNS: DNS{Server: "host:"}},
			wantError: `dns.server "host:" port must be a number from 1 to 65535`,
		},
		{
			name:      "dns_server_port_with_letters",
			conf:      &Config{DNS: DNS{Server: "host:53x"}},
			wantError: `dns.server "host:53x" port must be a number from 1 to 65535`,
		},
		{
			name:      "dns_server_unbracketed_ipv6",
			conf:      &Config{DNS: DNS{Server: "::1:53"}},
			wantError: `dns.server "::1:53" must be host:port`,
		},
		{
			name:      "dns_server_leading_space",
			conf:      &Config{DNS: DNS{Server: " 1.1.1.1:53"}},
			wantError: `dns.server " 1.1.1.1:53" must not start or end with whitespace`,
		},
		{
			name:      "dns_server_trailing_newline",
			conf:      &Config{DNS: DNS{Server: "1.1.1.1:53\n"}},
			wantError: `dns.server "1.1.1.1:53\n" must not start or end with whitespace`,
		},
		{
			name: "dns_server_bracketed_ipv6",
			conf: &Config{DNS: DNS{Server: "[::1]:53"}},
		},
		{
			name:      "dns_server_in_pass_mode",
			conf:      &Config{DNS: DNS{Mode: "pass", Server: "1.1.1.1:53"}},
			wantError: `dns.mode pass leaves the queries alone and takes no other dns setting: remove it to have JumpWay answer them`,
		},
		{
			name:      "dns_idle_in_pass_mode",
			conf:      &Config{DNS: DNS{Mode: "pass", Idle: 5}},
			wantError: `dns.mode pass leaves the queries alone and takes no other dns setting: remove it to have JumpWay answer them`,
		},
		{
			name:      "dns_direct_in_pass_mode",
			conf:      &Config{DNS: DNS{Mode: "pass", Direct: true}},
			wantError: `dns.mode pass leaves the queries alone and takes no other dns setting: remove it to have JumpWay answer them`,
		},
		{
			name:      "dns_rule_in_pass_mode",
			conf:      &Config{DNS: DNS{Mode: "pass", Rule: "p"}, Rules: []Rule{{Name: "p"}}},
			wantError: `dns.mode pass leaves the queries alone and takes no other dns setting: remove it to have JumpWay answer them`,
		},
		{
			// The one server of earlier configurations is asked over TCP: mode udp would not change that.
			name:      "dns_server_in_udp_mode",
			conf:      &Config{DNS: DNS{Mode: "udp", Server: "1.1.1.1:53"}},
			wantError: `dns.server is asked over TCP whatever dns.mode says: list it in dns.servers as udp://1.1.1.1:53 to ask it over UDP`,
		},
		{
			name:      "dns_rule_and_direct",
			conf:      &Config{DNS: DNS{Rule: "p", Direct: true}, Rules: []Rule{{Name: "p"}}},
			wantError: `dns.rule and dns.direct cannot both be set`,
		},
		{
			name:      "dns_rule_missing",
			conf:      &Config{DNS: DNS{Rule: "p"}},
			wantError: `dns.rule "p" is not a rule`,
		},
		{
			name:      "dns_rule_of_a_target",
			conf:      &Config{DNS: DNS{Rule: "p"}, Rules: []Rule{{Name: "p", Forward: Forward{Port: 53}}}},
			wantError: `dns.rule "p" forwards to a fixed target, not a proxy rule`,
		},
		{
			name:      "dns_udp_server_of_a_name",
			conf:      &Config{DNS: DNS{Servers: []string{"dns.example:53"}}},
			wantError: `dns.servers[0] "dns.example:53" is a UDP server, whose host must be an IP: ask a name over tcp:// or tls://`,
		},
		{
			name:      "dns_servers_repeated_as_udp",
			conf:      &Config{DNS: DNS{Servers: []string{"8.8.8.8:53", "udp://8.8.8.8"}}},
			wantError: `dns.servers[1] "udp://8.8.8.8" repeats dns.servers[0]`,
		},
		{
			name:      "dns_servers_repeated_without_the_port",
			conf:      &Config{DNS: DNS{Servers: []string{"8.8.8.8:53", "8.8.8.8"}}},
			wantError: `dns.servers[1] "8.8.8.8" repeats dns.servers[0]`,
		},
	})
}
