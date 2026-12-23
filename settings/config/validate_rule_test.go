package config

import (
	"testing"

	bridgeconfig "github.com/wzshiming/bridge/config"
)

// TestValidateRules covers the rules: names, ports, what only proxy rules take and virtual channels.
func TestValidateRules(t *testing.T) {
	withWay := func(nodes ...bridgeconfig.Node) *Config {
		return &Config{Rules: []Rule{{Name: "a", Forward: Forward{Way: nodes}}}}
	}
	runValidateCases(t, []validateCase{
		{
			name: "maximum_ports",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{Host: "::1", Port: 65535}, Forward: Forward{Port: 65535}}}},
		},
		{
			name: "different_hosts",
			conf: &Config{Rules: []Rule{
				{Name: "a", Listen: Listen{Port: 9000}},
				{Name: "b", Listen: Listen{Host: "localhost", Port: 9000}},
			}},
		},
		{
			name:      "empty_name",
			conf:      &Config{Rules: []Rule{{}}},
			wantError: "rules[0].name is empty",
		},
		{
			name:      "whitespace_name",
			conf:      &Config{Rules: []Rule{{Name: "a"}, {Name: " \t\n"}}},
			wantError: "rules[1].name is empty",
		},
		{
			name:      "duplicate_name",
			conf:      &Config{Rules: []Rule{{Name: "a"}, {Name: "a"}}},
			wantError: `duplicate rule name "a"`,
		},
		{
			name:      "slash_in_name",
			conf:      &Config{Rules: []Rule{{Name: "a/b"}}},
			wantError: `rules[0].name "a/b" must not contain "/"`,
		},
		{
			name:      "listen_port_out_of_range",
			conf:      &Config{Rules: []Rule{{Name: "a"}, {Name: "b", Listen: Listen{Port: 70000}}}},
			wantError: "rules[1].listen.port 70000 is out of range (0-65535)",
		},
		{
			name:      "forward_port_out_of_range",
			conf:      &Config{Rules: []Rule{{Name: "a", Forward: Forward{Port: 65536}}}},
			wantError: "rules[0].forward.port 65536 is out of range (0-65535)",
		},
		{
			name:      "forward_host_without_port",
			conf:      &Config{Rules: []Rule{{Name: "a", Forward: Forward{Host: "10.0.0.5"}}}},
			wantError: "rules[0].forward.host is set but port is 0",
		},
		{
			name:      "port_forward_with_username",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Username: "user"}, Forward: Forward{Port: 5432}}}},
			wantError: "rules[0].listen.username is only used by proxy rules",
		},
		{
			name:      "port_forward_with_credentials",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Username: "user", Password: "secret"}, Forward: Forward{Port: 5432}}}},
			wantError: "rules[0].listen.username is only used by proxy rules",
		},
		{
			name:      "port_forward_password_without_username",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Password: "secret"}, Forward: Forward{Port: 5432}}}},
			wantError: "rules[0].listen.password is only used by proxy rules",
		},
		{
			name: "port_forward_without_credentials",
			conf: &Config{Rules: []Rule{{Name: "db", Listen: Listen{Port: 15432}, Forward: Forward{Host: "10.0.0.5", Port: 5432}}}},
		},
		{
			name: "username_and_password",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{Username: "user", Password: "secret"}}}},
		},
		{
			name: "username_only",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{Username: "user"}}}},
		},
		{
			name:      "port_forward_with_cipher",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Password: "secret", Cipher: "aes-256-gcm"}, Forward: Forward{Port: 5432}}}},
			wantError: "rules[0].listen.cipher is only used by proxy rules",
		},
		{
			name:      "virtual_forward_with_cipher",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Port: 1080, Password: "secret", Cipher: "aes-256-gcm"}, Forward: Forward{Virtual: "x"}}}},
			wantError: "rules[0].listen.cipher is only used by proxy rules",
		},
		{
			name: "cipher_and_password",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{Password: "secret", Cipher: "aes-256-gcm"}}}},
		},
		{
			name: "cipher_case_and_underscore",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{Password: "secret", Cipher: "AES_256_GCM"}}}},
		},
		{
			name: "cipher_with_both_credentials",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{Username: "user", Password: "secret", Cipher: "chacha20-ietf-poly1305"}}}},
		},
		{
			name: "explicit_protocols",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{Port: 1080, Protocols: []Protocol{{Type: "http"}, {Type: "socks5"}}}}}},
		},
		{
			name: "ss_only",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{Protocols: []Protocol{{Type: "ss", Cipher: "aes-256-gcm", Password: "secret"}}}}}},
		},
		{
			name: "socks4_username_only",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{Protocols: []Protocol{{Type: "socks4", Username: "alice"}}}}}},
		},
		{
			name: "ss_inherits_shared_password",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{Password: "secret", Protocols: []Protocol{{Type: "ss", Cipher: "aes-256-gcm"}}}}}},
		},
		{
			// The UI migrates a legacy cipher into an ss entry and keeps the password shared.
			name: "shared_password_for_ss_beside_unauthenticated_http",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{Password: "secret", Protocols: []Protocol{{Type: "http"}, {Type: "socks5"}, {Type: "socks4"}, {Type: "ssh"}, {Type: "ss", Cipher: "aes-256-gcm"}}}}}},
		},
		{
			name: "ss_inherits_cipher_and_password",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{Password: "secret", Cipher: "aes-256-gcm", Protocols: []Protocol{{Type: "socks5"}, {Type: "ss"}}}}}},
		},
		{
			name: "protocol_password_with_inherited_username",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{Username: "alice", Protocols: []Protocol{{Type: "http", Password: "secret"}}}}}},
		},
		{
			name: "protocol_usernames_with_shared_password",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{Password: "secret", Protocols: []Protocol{{Type: "http", Username: "alice"}, {Type: "socks5", Username: "bob"}}}}}},
		},
		{
			name:      "port_forward_with_protocols",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Protocols: []Protocol{{Type: "http"}}}, Forward: Forward{Port: 5432}}}},
			wantError: "rules[0].listen.protocols is only used by proxy rules",
		},
		{
			name:      "virtual_forward_with_protocols",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Port: 1080, Protocols: []Protocol{{Type: "socks5"}}}, Forward: Forward{Virtual: "x"}}}},
			wantError: "rules[0].listen.protocols is only used by proxy rules",
		},
		{
			name: "command",
			conf: withWay(bridgeconfig.Node{LB: []string{"cmd:ssh host nc %h %p"}}),
		},
		{
			name: "shadowsocks",
			conf: withWay(bridgeconfig.Node{LB: []string{"ss://aes-256-gcm:pass@host:8388"}}),
		},
		{
			name: "multi_lb",
			conf: withWay(bridgeconfig.Node{LB: []string{"socks5://a:1080", "http://b:8080"}}),
		},
		{
			name: "unknown_opaque_scheme",
			conf: withWay(bridgeconfig.Node{LB: []string{"host:1080"}}),
		},
		{
			name: "no_proxy_not_validated",
			conf: &Config{NoProxy: NoProxy{List: []string{"%zz"}, FromEnv: []string{""}, FromFile: []string{"%zz"}}},
		},
		{
			name:      "disabled_rule_name_error",
			conf:      &Config{Rules: []Rule{{Disabled: true}}},
			wantError: "rules[0].name is empty",
		},
		{
			name:      "disabled_rule_port_error",
			conf:      &Config{Rules: []Rule{{Name: "a", Disabled: true, Listen: Listen{Port: 70000}}}},
			wantError: "rules[0].listen.port 70000 is out of range (0-65535)",
		},
		{
			name: "disabled_duplicate_address",
			conf: &Config{Rules: []Rule{
				{Name: "a", Disabled: true, Listen: Listen{Port: 9000}},
				{Name: "b", Listen: Listen{Port: 9000}},
				{Name: "c", Disabled: true, Listen: Listen{Port: 9000}},
			}},
		},
		{
			name: "remote_and_local_address",
			conf: &Config{Rules: []Rule{
				{Name: "a", Listen: Listen{Port: 9000, Way: []bridgeconfig.Node{{LB: []string{"ssh://user@host:22"}}}}},
				{Name: "b", Listen: Listen{Port: 9000}},
				{Name: "c", Listen: Listen{Port: 9000, Way: []bridgeconfig.Node{{LB: []string{"ssh://user@other:22"}}}}},
			}},
		},
		{
			name: "zero_ports",
			conf: &Config{Rules: []Rule{{Name: "a"}, {Name: "b"}}},
		},
		{
			name: "virtual_pair",
			conf: &Config{Rules: []Rule{
				{Name: "entry", Listen: Listen{Port: 1080}, Forward: Forward{Virtual: "x"}},
				{Name: "exit", Listen: Listen{Virtual: "x", Username: "user", Password: "secret"}},
			}},
		},
		{
			name: "dangling_virtual_forward",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{Port: 1080}, Forward: Forward{Virtual: "nowhere"}}}},
		},
		{
			name:      "virtual_listen_with_host",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Virtual: "x", Host: "127.0.0.1"}}}},
			wantError: "rules[0].listen.virtual must not be combined with host",
		},
		{
			name:      "virtual_listen_with_port",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Virtual: "x", Port: 1080}}}},
			wantError: "rules[0].listen.virtual must not be combined with port",
		},
		{
			name:      "virtual_listen_with_way",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Virtual: "x", Way: []bridgeconfig.Node{{LB: []string{"ssh://user@host:22"}}}}}}},
			wantError: "rules[0].listen.virtual must not be combined with way",
		},
		{
			name:      "virtual_forward_with_host",
			conf:      &Config{Rules: []Rule{{Name: "a", Forward: Forward{Virtual: "x", Host: "10.0.0.5"}}}},
			wantError: "rules[0].forward.virtual must not be combined with host",
		},
		{
			name:      "virtual_forward_with_port",
			conf:      &Config{Rules: []Rule{{Name: "a", Forward: Forward{Virtual: "x", Port: 5432}}}},
			wantError: "rules[0].forward.virtual must not be combined with port",
		},
		{
			name:      "virtual_forward_with_way",
			conf:      &Config{Rules: []Rule{{Name: "a", Forward: Forward{Virtual: "x", Way: []bridgeconfig.Node{{LB: []string{"socks5://host:1080"}}}}}}},
			wantError: "rules[0].forward.virtual must not be combined with way",
		},
		{
			name:      "virtual_forward_with_username",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Port: 1080, Username: "user"}, Forward: Forward{Virtual: "x"}}}},
			wantError: "rules[0].listen.username is only used by proxy rules",
		},
		{
			name:      "virtual_listen_blank",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Virtual: " "}}}},
			wantError: `rules[0].listen.virtual " " must not contain whitespace or "/"`,
		},
		{
			name:      "virtual_listen_whitespace",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Virtual: "a\tb"}}}},
			wantError: `rules[0].listen.virtual "a\tb" must not contain whitespace or "/"`,
		},
		{
			name:      "virtual_forward_slash",
			conf:      &Config{Rules: []Rule{{Name: "a", Forward: Forward{Virtual: "a/b"}}}},
			wantError: `rules[0].forward.virtual "a/b" must not contain whitespace or "/"`,
		},
		{
			name:      "virtual_self_loop",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Virtual: "x"}, Forward: Forward{Virtual: "x"}}}},
			wantError: `rules[0].forward.virtual "x" loops back to its own listener`,
		},
		{
			name: "disabled_duplicate_virtual_listen",
			conf: &Config{Rules: []Rule{
				{Name: "a", Disabled: true, Listen: Listen{Virtual: "x"}},
				{Name: "b", Listen: Listen{Virtual: "x"}},
				{Name: "c", Disabled: true, Listen: Listen{Virtual: "x"}},
			}},
		},
	})
}
