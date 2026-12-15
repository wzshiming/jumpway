package config

import (
	"testing"

	bridgeconfig "github.com/wzshiming/bridge/config"
)

// validateCase is a config and the error Validate returns for it, none when wantError is empty.
type validateCase struct {
	name      string
	conf      *Config
	wantError string
}

// runValidateCases runs Validate on each case as a subtest.
func runValidateCases(t *testing.T, tests []validateCase) {
	t.Helper()
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := Validate(test.conf)
			if test.wantError == "" {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
			} else if err == nil || err.Error() != test.wantError {
				t.Fatalf("Validate() = %v, want %q", err, test.wantError)
			}
		})
	}
}

// TestValidate covers the checks of the config as a whole.
func TestValidate(t *testing.T) {
	runValidateCases(t, []validateCase{
		{
			name: "zero_rules",
			conf: &Config{},
		},
		{
			name:      "nil_config",
			wantError: "config is nil",
		},
		{
			name:      "web_ui_port_out_of_range",
			conf:      &Config{WebUI: Address{Port: 65536}},
			wantError: "web_ui.port 65536 is out of range (0-65535)",
		},
	})
}

// TestValidateRules covers the rules: names, ports, listener credentials and protocols, ways, virtual channels
// and listen addresses.
func TestValidateRules(t *testing.T) {
	withWay := func(nodes ...bridgeconfig.Node) *Config {
		return &Config{Rules: []Rule{{Name: "a", Forward: Forward{Way: nodes}}}}
	}
	runValidateCases(t, []validateCase{
		{
			name: "maximum_ports",
			conf: &Config{WebUI: Address{Port: 65535}, Rules: []Rule{{Name: "a", Listen: Listen{Host: "::1", Port: 65535}, Forward: Forward{Port: 65535}}}},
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
			wantError: "rules[0].listen.password is set but username is empty",
		},
		{
			name: "port_forward_without_credentials",
			conf: &Config{Rules: []Rule{{Name: "db", Listen: Listen{Port: 15432}, Forward: Forward{Host: "10.0.0.5", Port: 5432}}}},
		},
		{
			name:      "password_without_username",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Password: "secret"}}}},
			wantError: "rules[0].listen.password is set but username is empty",
		},
		{
			name:      "username_with_colon",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Username: "us:er", Password: "secret"}}}},
			wantError: "rules[0].listen.username \"us:er\" must not contain \":\"",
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
			name:      "cipher_without_password",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Cipher: "aes-256-gcm"}}}},
			wantError: "rules[0].listen.cipher is set but password is empty",
		},
		{
			name:      "cipher_with_username_without_password",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Username: "user", Cipher: "aes-256-gcm"}}}},
			wantError: "rules[0].listen.cipher is set but password is empty",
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
			name:      "unsupported_cipher",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Password: "secret", Cipher: "rot13"}}}},
			wantError: `rules[0].listen.cipher "rot13" is unsupported`,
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
			name:      "unknown_protocol",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Protocols: []Protocol{{Type: "http"}, {Type: "quic"}}}}}},
			wantError: `rules[0].listen.protocols[1].type "quic" is unknown`,
		},
		{
			name:      "empty_protocol_type",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Protocols: []Protocol{{Username: "alice"}}}}}},
			wantError: `rules[0].listen.protocols[0].type "" is unknown`,
		},
		{
			name:      "duplicate_protocol",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Protocols: []Protocol{{Type: "http"}, {Type: "socks5"}, {Type: "http"}}}}}},
			wantError: `rules[0].listen.protocols[2].type "http" is duplicated`,
		},
		{
			name:      "protocol_username_with_colon",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Protocols: []Protocol{{Type: "http", Username: "a:b", Password: "secret"}}}}}},
			wantError: `rules[0].listen.protocols[0].username "a:b" must not contain ":"`,
		},
		{
			name:      "protocol_cipher_on_http",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Protocols: []Protocol{{Type: "http", Cipher: "aes-256-gcm"}}}}}},
			wantError: "rules[0].listen.protocols[0].cipher is only used by ss",
		},
		{
			name:      "protocol_unsupported_cipher",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Protocols: []Protocol{{Type: "ss", Cipher: "rot13", Password: "secret"}}}}}},
			wantError: `rules[0].listen.protocols[0].cipher "rot13" is unsupported`,
		},
		{
			name:      "ss_without_cipher",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Protocols: []Protocol{{Type: "ss", Password: "secret"}}}}}},
			wantError: "rules[0].listen.protocols[0].cipher is empty",
		},
		{
			name:      "ss_without_password",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Username: "user", Protocols: []Protocol{{Type: "http"}, {Type: "ss", Cipher: "aes-256-gcm"}}}}}},
			wantError: "rules[0].listen.protocols[1].cipher is set but password is empty",
		},
		{
			name:      "ss_inherits_cipher_without_password",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Cipher: "aes-256-gcm", Protocols: []Protocol{{Type: "ss"}}}}}},
			wantError: "rules[0].listen.cipher is set but password is empty",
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
			name:      "protocol_password_without_username",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Protocols: []Protocol{{Type: "http", Password: "secret"}}}}}},
			wantError: "rules[0].listen.protocols[0].password is set but username is empty",
		},
		{
			name:      "protocol_password_without_username_beside_ss",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Password: "shared", Protocols: []Protocol{{Type: "ss", Cipher: "aes-256-gcm"}, {Type: "socks5", Password: "secret"}}}}}},
			wantError: "rules[0].listen.protocols[1].password is set but username is empty",
		},
		{
			name:      "shared_password_without_ss",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Password: "secret", Protocols: []Protocol{{Type: "http"}}}}}},
			wantError: "rules[0].listen.password is set but username is empty",
		},
		{
			name:      "shared_password_unused_by_ss",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Password: "secret", Protocols: []Protocol{{Type: "http"}, {Type: "ss", Cipher: "aes-256-gcm", Password: "other"}}}}}},
			wantError: "rules[0].listen.password is set but username is empty",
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
			name:      "cipher_without_ss_selected",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Password: "secret", Cipher: "aes-256-gcm", Protocols: []Protocol{{Type: "http"}}}}}},
			wantError: "rules[0].listen.cipher is set but protocols has no ss",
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
			name:      "tun_protocol_is_unknown",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Protocols: []Protocol{{Type: "tun"}}}}}},
			wantError: `rules[0].listen.protocols[0].type "tun" is unknown`,
		},
		{
			name:      "tun_protocol_beside_http_is_unknown",
			conf:      &Config{Rules: []Rule{{Name: "a", Listen: Listen{Protocols: []Protocol{{Type: "http"}, {Type: "tun"}}}}}},
			wantError: `rules[0].listen.protocols[1].type "tun" is unknown`,
		},
		{
			name:      "no_lb",
			conf:      withWay(bridgeconfig.Node{}),
			wantError: "rules[0].forward.way[0] has no proxy URL",
		},
		{
			name:      "empty_lb",
			conf:      withWay(bridgeconfig.Node{LB: []string{""}}),
			wantError: "rules[0].forward.way[0] contains an empty proxy URL",
		},
		{
			name:      "whitespace_lb",
			conf:      withWay(bridgeconfig.Node{LB: []string{" \t\n"}}),
			wantError: "rules[0].forward.way[0] contains an empty proxy URL",
		},
		{
			name:      "invalid_url",
			conf:      withWay(bridgeconfig.Node{LB: []string{"socks5://[::1"}}),
			wantError: `rules[0].forward.way[0]: invalid proxy URL "socks5://[::1": parse "socks5://[::1": missing ']' in host (e.g. socks5://host:1080)`,
		},
		{
			name:      "ip_without_scheme",
			conf:      withWay(bridgeconfig.Node{LB: []string{"127.0.0.1:1080"}}),
			wantError: `rules[0].forward.way[0]: invalid proxy URL "127.0.0.1:1080": parse "127.0.0.1:1080": first path segment in URL cannot contain colon (e.g. socks5://host:1080)`,
		},
		{
			name:      "no_scheme",
			conf:      withWay(bridgeconfig.Node{LB: []string{"/just/a/path"}}),
			wantError: `rules[0].forward.way[0]: proxy URL "/just/a/path" has no scheme (e.g. socks5://host:1080)`,
		},
		{
			name:      "forward_way_no_scheme",
			conf:      withWay(bridgeconfig.Node{LB: []string{"x"}}),
			wantError: `rules[0].forward.way[0]: proxy URL "x" has no scheme (e.g. socks5://host:1080)`,
		},
		{
			name: "remote_listen_no_lb",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{
				Way: []bridgeconfig.Node{{}},
			}}}},
			wantError: "rules[0].listen.way[0] has no proxy URL",
		},
		{
			name: "remote_listen_empty_lb",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{
				Way: []bridgeconfig.Node{{LB: []string{""}}},
			}}}},
			wantError: "rules[0].listen.way[0] contains an empty proxy URL",
		},
		{
			name: "remote_listen_invalid_url",
			conf: &Config{Rules: []Rule{{Name: "a"}, {Name: "b", Listen: Listen{
				Way: []bridgeconfig.Node{{LB: []string{"ssh://[::1"}}},
			}}}},
			wantError: `rules[1].listen.way[0]: invalid proxy URL "ssh://[::1": parse "ssh://[::1": missing ']' in host (e.g. socks5://host:1080)`,
		},
		{
			name: "remote_listen_no_scheme",
			conf: &Config{Rules: []Rule{{Name: "a", Listen: Listen{
				Way: []bridgeconfig.Node{{LB: []string{"/just/a/path"}}},
			}}}},
			wantError: `rules[0].listen.way[0]: proxy URL "/just/a/path" has no scheme (e.g. socks5://host:1080)`,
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
			name:      "second_node_error",
			conf:      withWay(bridgeconfig.Node{LB: []string{"socks5://a:1080"}}, bridgeconfig.Node{}),
			wantError: "rules[0].forward.way[1] has no proxy URL",
		},
		{
			name:      "second_lb_error",
			conf:      withWay(bridgeconfig.Node{LB: []string{"socks5://a:1080", ""}}),
			wantError: "rules[0].forward.way[0] contains an empty proxy URL",
		},
		{
			name: "disabled_rule_url_error",
			conf: &Config{Rules: []Rule{
				{Name: "a"},
				{Name: "b", Disabled: true, Forward: Forward{Way: []bridgeconfig.Node{{}}}},
			}},
			wantError: "rules[1].forward.way[0] has no proxy URL",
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
			name:      "web_ui_port_before_rules",
			conf:      &Config{WebUI: Address{Port: 70000}, Rules: []Rule{{}}},
			wantError: "web_ui.port 70000 is out of range (0-65535)",
		},
		{
			name: "duplicate_local_address",
			conf: &Config{Rules: []Rule{
				{Name: "a", Listen: Listen{Host: "127.0.0.1", Port: 9000}},
				{Name: "b", Listen: Listen{Port: 9000}},
			}},
			wantError: `rules[1].listen address 127.0.0.1:9000 is already used by rule "a"`,
		},
		{
			name: "duplicate_web_ui_address",
			conf: &Config{WebUI: Address{Host: "127.0.0.1", Port: 1088}, Rules: []Rule{
				{Name: "a", Listen: Listen{Port: 1088}},
			}},
			wantError: "rules[0].listen address 127.0.0.1:1088 is already used by web_ui",
		},
		{
			name: "default_web_ui_host",
			conf: &Config{WebUI: Address{Port: 1088}, Rules: []Rule{
				{Name: "a", Listen: Listen{Host: "127.0.0.1", Port: 1088}},
			}},
			wantError: "rules[0].listen address 127.0.0.1:1088 is already used by web_ui",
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
			name: "disabled_web_ui_address",
			conf: &Config{WebUI: Address{Port: 1088}, Rules: []Rule{
				{Name: "a", Disabled: true, Listen: Listen{Port: 1088}},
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
			name: "remote_and_web_ui_address",
			conf: &Config{WebUI: Address{Port: 1088}, Rules: []Rule{
				{Name: "a", Listen: Listen{Port: 1088, Way: []bridgeconfig.Node{{LB: []string{"ssh://user@host:22"}}}}},
			}},
		},
		{
			name: "zero_ports",
			conf: &Config{Rules: []Rule{{Name: "a"}, {Name: "b"}}},
		},
		{
			name: "different_hosts",
			conf: &Config{WebUI: Address{Host: "::1", Port: 9000}, Rules: []Rule{
				{Name: "a", Listen: Listen{Port: 9000}},
				{Name: "b", Listen: Listen{Host: "localhost", Port: 9000}},
			}},
		},
		{
			name: "ipv6_collision",
			conf: &Config{Rules: []Rule{
				{Name: "a", Listen: Listen{Host: "::1", Port: 9000}},
				{Name: "b", Listen: Listen{Host: "::1", Port: 9000}},
			}},
			wantError: `rules[1].listen address [::1]:9000 is already used by rule "a"`,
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
			name: "duplicate_virtual_listen",
			conf: &Config{Rules: []Rule{
				{Name: "a", Listen: Listen{Virtual: "x"}},
				{Name: "b", Listen: Listen{Virtual: "x"}},
			}},
			wantError: `rules[1].listen address virtual://x is already used by rule "a"`,
		},
		{
			name: "disabled_duplicate_virtual_listen",
			conf: &Config{Rules: []Rule{
				{Name: "a", Disabled: true, Listen: Listen{Virtual: "x"}},
				{Name: "b", Listen: Listen{Virtual: "x"}},
				{Name: "c", Disabled: true, Listen: Listen{Virtual: "x"}},
			}},
		},
		{
			name:      "unknown_udp_mode",
			conf:      &Config{UDP: UDP{Mode: "x"}},
			wantError: `udp.mode "x" is unknown`,
		},
		{
			name:      "unknown_udp_nat",
			conf:      &Config{UDP: UDP{NAT: "cone"}},
			wantError: `udp.nat "cone" is unknown`,
		},
		{
			name:      "unknown_dns_mode",
			conf:      &Config{DNS: DNS{Mode: "doh"}},
			wantError: `dns.mode "doh" is unknown`,
		},
	})
}

// TestValidateIPLocation covers the ip_location settings.
func TestValidateIPLocation(t *testing.T) {
	runValidateCases(t, []validateCase{
		{
			name: "ip_location_choices",
			conf: &Config{IPLocation: IPLocation{CountrySource: "sapics-dbip-city", ASNSource: "iptoasn-ip2asn-asn", UpdateInterval: "12h"}},
		},
		{
			name:      "ip_location_unknown_source",
			conf:      &Config{IPLocation: IPLocation{CountrySource: "nope"}},
			wantError: `ip_location: unknown country source "nope"`,
		},
		{
			name:      "ip_location_bad_interval",
			conf:      &Config{IPLocation: IPLocation{UpdateInterval: "daily"}},
			wantError: `ip_location.update_interval "daily" is not a duration such as "24h"`,
		},
		{
			name:      "ip_location_short_interval",
			conf:      &Config{IPLocation: IPLocation{UpdateInterval: "5m"}},
			wantError: "ip_location: update interval 5m0s is shorter than 1h0m0s",
		},
	})
}

// TestValidateUDP covers the udp settings.
func TestValidateUDP(t *testing.T) {
	runValidateCases(t, []validateCase{
		{name: "udp_proxy_full_cone", conf: &Config{UDP: UDP{Mode: "proxy", NAT: "full-cone", Idle: 120}}},
		{name: "udp_direct_symmetric", conf: &Config{UDP: UDP{Mode: "direct", NAT: "symmetric"}}},
		{name: "udp_block_with_a_target_rule", conf: &Config{UDP: UDP{Mode: "block"}, Rules: []Rule{{Name: "c", Forward: Forward{Port: 5432}}}}},
		{
			name:      "udp_mode_upper_case",
			conf:      &Config{UDP: UDP{Mode: "PROXY"}},
			wantError: `udp.mode "PROXY" is unknown`,
		},
		{
			name:      "udp_mode_leading_space",
			conf:      &Config{UDP: UDP{Mode: " proxy"}},
			wantError: `udp.mode " proxy" is unknown`,
		},
		{
			name:      "udp_mode_auto",
			conf:      &Config{UDP: UDP{Mode: "auto"}},
			wantError: `udp.mode "auto" is unknown`,
		},
		{
			name:      "udp_nat_underscore",
			conf:      &Config{UDP: UDP{NAT: "full_cone"}},
			wantError: `udp.nat "full_cone" is unknown`,
		},
	})
}

// TestValidateDNS covers the dns settings, the servers among them.
func TestValidateDNS(t *testing.T) {
	runValidateCases(t, []validateCase{
		{name: "dns_options", conf: &Config{DNS: DNS{Mode: "tcp", Server: "1.1.1.1:53", Idle: 30}}},
		{name: "dns_ipv6_server", conf: &Config{DNS: DNS{Server: "[2606:4700::1111]:65535"}}},
		{name: "dns_udp_mode", conf: &Config{DNS: DNS{Mode: "udp"}}},
		{name: "dns_named_server", conf: &Config{DNS: DNS{Server: "dns.example:1"}}},
		{name: "dns_servers", conf: &Config{DNS: DNS{Servers: []string{"1.1.1.1:53", "udp://[2606:4700::1111]", "tcp://8.8.8.8", "tcp://dns.example", "tls://dns.google", "tls://[2606:4700::1111]:853?sni=one.one.one.one"}}}},
		{name: "dns_rule", conf: &Config{DNS: DNS{Servers: []string{"tls://dns.google"}, Rule: "p"}, Rules: []Rule{{Name: "p", Disabled: true}}}},
		{name: "dns_direct", conf: &Config{DNS: DNS{Servers: []string{"8.8.8.8:53"}, Direct: true}}},
		// The servers keep the same protocol and address: those of udp:// and of host:port are one, those of tcp:// another.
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
			name:      "dns_servers_in_udp_mode",
			conf:      &Config{DNS: DNS{Mode: "udp", Servers: []string{"8.8.8.8:53"}}},
			wantError: `dns.mode udp leaves the queries alone and takes no other dns setting: remove it to have JumpWay answer them`,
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
			name:      "dns_server_in_udp_mode",
			conf:      &Config{DNS: DNS{Mode: "udp", Server: "1.1.1.1:53"}},
			wantError: `dns.mode udp leaves the queries alone and takes no other dns setting: remove it to have JumpWay answer them`,
		},
		{
			name:      "dns_idle_in_udp_mode",
			conf:      &Config{DNS: DNS{Mode: "udp", Idle: 5}},
			wantError: `dns.mode udp leaves the queries alone and takes no other dns setting: remove it to have JumpWay answer them`,
		},
		{
			name:      "dns_rule_in_udp_mode",
			conf:      &Config{DNS: DNS{Mode: "udp", Direct: true}},
			wantError: `dns.mode udp leaves the queries alone and takes no other dns setting: remove it to have JumpWay answer them`,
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
	})
}

// TestValidateIP covers the ip settings.
func TestValidateIP(t *testing.T) {
	runValidateCases(t, []validateCase{
		{name: "ip_disable_ipv4", conf: &Config{IP: IP{DisableIPv4: true}}},
		{name: "ip_disable_ipv6_with_dns_in_tcp_mode", conf: &Config{DNS: DNS{Mode: "tcp", Server: "1.1.1.1:53"}, IP: IP{DisableIPv6: true}}},
		// The DNS answers keep both families in udp mode; the captured flows of the other family are refused all the same.
		{name: "ip_disable_ipv6_with_dns_in_udp_mode", conf: &Config{DNS: DNS{Mode: "udp"}, IP: IP{DisableIPv6: true}}},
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
		{name: "tun_mixed_stack_without_a_peer", conf: &Config{TUN: TUN{Stack: "mixed", Addresses: []string{"10.0.0.1/31", "fd00::1/128"}}}, wantError: `tun.stack "mixed" needs an address of a family ip keeps whose subnet holds another, as an IPv4 one of /30 or wider or an IPv6 one of /126 or wider`},
		{name: "tun_mixed_stack_peered_in_the_disabled_family_only", conf: &Config{IP: IP{DisableIPv4: true}, TUN: TUN{Stack: "mixed", Addresses: []string{"10.0.0.1/30", "fd00::1/128"}}}, wantError: `tun.stack "mixed" needs an address of a family ip keeps whose subnet holds another, as an IPv4 one of /30 or wider or an IPv6 one of /126 or wider`},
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
			wantError: `capture.mode "redirect" is unknown (tun or tproxy)`,
		},
		{
			name:      "capture_without_rule",
			conf:      &Config{Capture: Capture{Mode: CaptureTUN}},
			wantError: "capture.rule is empty",
		},
		{
			name:      "capture_rule_without_mode",
			conf:      &Config{Capture: Capture{Rule: "a"}},
			wantError: "capture.rule is set but mode is empty",
		},
	})
}
