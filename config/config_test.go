package config

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/geoip"
	"gopkg.in/yaml.v3"
)

func TestValidate(t *testing.T) {
	withWay := func(nodes ...bridgeconfig.Node) *Config {
		return &Config{Rules: []Rule{{Name: "a", Forward: Forward{Way: nodes}}}}
	}
	tests := []struct {
		name      string
		conf      *Config
		wantError string
	}{
		{
			name: "zero_rules",
			conf: &Config{},
		},
		{
			name: "maximum_ports",
			conf: &Config{WebUI: Address{Port: 65535}, Rules: []Rule{{Name: "a", Listen: Listen{Host: "::1", Port: 65535}, Forward: Forward{Port: 65535}}}},
		},
		{
			name:      "nil_config",
			wantError: "config is nil",
		},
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
		{
			name:      "web_ui_port_out_of_range",
			conf:      &Config{WebUI: Address{Port: 65536}},
			wantError: "web_ui.port 65536 is out of range (0-65535)",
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
		{name: "udp_proxy_full_cone", conf: &Config{UDP: UDP{Mode: "proxy", NAT: "full-cone", Idle: 120}}},
		{name: "udp_direct_symmetric", conf: &Config{UDP: UDP{Mode: "direct", NAT: "symmetric"}}},
		{name: "udp_block_with_a_target_rule", conf: &Config{UDP: UDP{Mode: "block"}, Rules: []Rule{{Name: "c", Forward: Forward{Port: 5432}}}}},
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
		{name: "ip_disable_ipv4", conf: &Config{IP: IP{DisableIPv4: true}}},
		{name: "ip_disable_ipv6_with_dns_in_tcp_mode", conf: &Config{DNS: DNS{Mode: "tcp", Server: "1.1.1.1:53"}, IP: IP{DisableIPv6: true}}},
		// The DNS answers keep both families in udp mode; the captured flows of the other family are refused all the same.
		{name: "ip_disable_ipv6_with_dns_in_udp_mode", conf: &Config{DNS: DNS{Mode: "udp"}, IP: IP{DisableIPv6: true}}},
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
		{name: "tproxy_settings", conf: &Config{TPROXY: TPROXY{
			Backend: "pf",
			Rules:   append([]string{"capture:udp->853", "office=tcp->192.168.1.1,@office", "pass:udp->3478", "reject:quic", "pass:tls->example.com:443<-@office"}, DefaultTPROXYRules...),
			Sets:    map[string][]string{"office": {"10.0.0.0/8", "fd00::/8", "192.0.2.1"}},
		}}},
		{name: "tproxy_iptables", conf: &Config{TPROXY: TPROXY{Backend: "iptables"}}},
		{name: "tproxy_nftables", conf: &Config{TPROXY: TPROXY{Backend: "nftables"}}},
		{name: "tproxy_default_rules", conf: &Config{TPROXY: TPROXY{Rules: DefaultTPROXYRules}}},
		{name: "tproxy_windivert", conf: &Config{TPROXY: TPROXY{Backend: "windivert"}}},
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
		{name: "dns_server_of_the_disabled_family", conf: &Config{IP: IP{DisableIPv6: true}, DNS: DNS{Server: "[2606:4700::1111]:53"}}, wantError: `dns.server "[2606:4700::1111]:53" is an IPv6 address, the family ip.disable_ipv6 leaves out`},
		{name: "dns_mapped_server_without_ipv4", conf: &Config{IP: IP{DisableIPv4: true}, DNS: DNS{Server: "[::ffff:1.1.1.1]:53"}}, wantError: `dns.server "[::ffff:1.1.1.1]:53" is an IPv4 address, the family ip.disable_ipv4 leaves out`},
		{name: "dns_named_server_without_ipv6", conf: &Config{IP: IP{DisableIPv6: true}, DNS: DNS{Server: "dns.example:53"}}},
		{name: "tun_gvisor_stack_without_a_peer", conf: &Config{TUN: TUN{Stack: "gvisor", Addresses: []string{"10.0.0.1/32"}}}},
		{name: "tun_unknown_stack", conf: &Config{TUN: TUN{Stack: "system"}}, wantError: `tun.stack "system" is unknown (gvisor or mixed)`},
		{name: "tun_bad_rule", conf: &Config{TUN: TUN{Rules: []string{"tcp->example..com"}}}, wantError: `tun.rules[0]: rule "tcp->example..com": destination "example..com" has an empty label`},
		{name: "tun_unknown_set", conf: &Config{TUN: TUN{Rules: []string{"pass->@office", "tcp"}}}, wantError: `tun.rules[0] "pass->@office" names the set "office", which sets has not`},
		{name: "tun_bad_set_network", conf: &Config{TUN: TUN{Sets: map[string][]string{"office": {"lan"}}}}, wantError: `tun.sets.office[0] "lan" must be an IP or a CIDR`},
		{name: "tun_unreachable_rule", conf: &Config{TUN: TUN{Rules: []string{"tcp", "tcp->443"}}}, wantError: `tun.rules: rule 2 "tcp->443" is never reached, rule 1 "tcp" before it matches all of its traffic`},
		{name: "tun_rules_capture_nothing", conf: &Config{TUN: TUN{Rules: []string{"pass->@no_proxy"}}}, wantError: `tun.rules: no rule captures or rejects any traffic`},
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
		{
			name:      "ip_disable_both_families",
			conf:      &Config{IP: IP{DisableIPv4: true, DisableIPv6: true}},
			wantError: "ip.disable_ipv4 and ip.disable_ipv6 cannot both be set: no address would be left",
		},
	}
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

func TestDefaultConfig(t *testing.T) {
	var conf Config
	if err := yaml.Unmarshal([]byte(defaultConfig), &conf); err != nil {
		t.Fatal(err)
	}
	if want := (Address{Host: "127.0.0.1", Port: 1088}); conf.WebUI != want {
		t.Fatalf("embedded web_ui = %#v, want %#v", conf.WebUI, want)
	}
	if len(conf.Rules) != 1 || conf.Rules[0].Name != "default" || len(conf.Rules[0].Forward.Way) != 2 {
		t.Fatalf("embedded default must contain the default rule with two nodes: %#v", conf.Rules)
	}
	if conf.Rules[0].Listen.Host != "127.0.0.1" || conf.Rules[0].Listen.Port != 1087 {
		t.Fatalf("embedded listen = %#v, want 127.0.0.1:1087", conf.Rules[0].Listen)
	}
	if err := Validate(&conf); err != nil {
		t.Fatalf("embedded default is invalid: %v", err)
	}
}

func TestForwardTarget(t *testing.T) {
	for _, test := range []struct {
		name    string
		forward Forward
		want    string
	}{
		{name: "default_host", forward: Forward{Port: 5432}, want: "127.0.0.1:5432"},
		{name: "ipv4", forward: Forward{Host: "10.0.0.5", Port: 5432}, want: "10.0.0.5:5432"},
		{name: "ipv6", forward: Forward{Host: "::1", Port: 5432}, want: "[::1]:5432"},
		{name: "proxy"},
		{name: "proxy_ignores_host", forward: Forward{Host: "10.0.0.5"}},
		{name: "virtual", forward: Forward{Virtual: "x"}, want: "virtual://x"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.forward.Target(); got != test.want {
				t.Fatalf("Target() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestForwardIsProxy(t *testing.T) {
	for _, test := range []struct {
		name    string
		forward Forward
		want    bool
	}{
		{name: "direct_proxy", want: true},
		{name: "chained_proxy", forward: Forward{Way: []bridgeconfig.Node{{LB: []string{"socks5://host:1080"}}}}, want: true},
		{name: "port_forward", forward: Forward{Port: 5432}},
		{name: "virtual_target", forward: Forward{Virtual: "x"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.forward.IsProxy(); got != test.want {
				t.Fatalf("IsProxy() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestVirtualSchema(t *testing.T) {
	rule := Rule{Name: "a", Listen: Listen{Virtual: "in"}, Forward: Forward{Virtual: "out"}}
	yamlOut, err := yaml.Marshal(rule)
	if err != nil {
		t.Fatal(err)
	}
	wantYAML := "name: a\nlisten:\n    port: 0\n    virtual: in\nforward:\n    virtual: out\n"
	if string(yamlOut) != wantYAML {
		t.Fatalf("yaml = %q, want %q", yamlOut, wantYAML)
	}
	var fromYAML Rule
	if err := yaml.Unmarshal([]byte("name: a\nlisten:\n  virtual: in\nforward:\n  virtual: out\n"), &fromYAML); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromYAML, rule) {
		t.Fatalf("yaml roundtrip = %#v, want %#v", fromYAML, rule)
	}
	jsonOut, err := json.Marshal(rule)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON := `{"name":"a","listen":{"host":"","port":0,"virtual":"in"},"forward":{"virtual":"out"}}`
	if string(jsonOut) != wantJSON {
		t.Fatalf("json = %s, want %s", jsonOut, wantJSON)
	}
	var fromJSON Rule
	if err := json.Unmarshal([]byte(wantJSON), &fromJSON); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromJSON, rule) {
		t.Fatalf("json roundtrip = %#v, want %#v", fromJSON, rule)
	}
	plain, err := json.Marshal(Rule{Name: "b", Listen: Listen{Port: 1080}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"name":"b","listen":{"host":"","port":1080},"forward":{}}`; string(plain) != want {
		t.Fatalf("plain json = %s, want %s", plain, want)
	}
}

func TestConfigSectionsSerialiseAtTopLevel(t *testing.T) {
	zero, err := yaml.Marshal(Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"udp", "dns", "ip", "tun", "tproxy", "capture"} {
		if strings.Contains(string(zero), "\n"+key+":") || strings.HasPrefix(string(zero), key+":") {
			t.Errorf("zero config yaml = %q, want no %s", zero, key)
		}
	}
	for _, testCase := range []struct {
		name, in string
		want     Config
		// out is the yaml of want's section, whole: its unset keys are left out.
		out string
	}{
		{
			name: "udp",
			in:   "udp: {mode: direct, nat: symmetric, idle: 120}\n",
			want: Config{UDP: UDP{Mode: UDPModeDirect, NAT: NATSymmetric, Idle: 120}},
			out:  "udp:\n    mode: direct\n    nat: symmetric\n    idle: 120\n",
		},
		{
			name: "dns",
			in:   "dns: {idle: 5}\n",
			want: Config{DNS: DNS{Idle: 5}},
			out:  "dns:\n    idle: 5\n",
		},
		{
			name: "ip",
			in:   "ip:\n  disable_ipv4: true\n  disable_ipv6: false\n",
			want: Config{IP: IP{DisableIPv4: true}},
			out:  "ip:\n    disable_ipv4: true\n",
		},
		{
			name: "tun_and_tproxy",
			in:   "tun:\n  name: utun9\n  mtu: 1400\n  addresses:\n    - 10.99.0.1/24\ntproxy:\n  backend: pf\n  rules:\n    - tcp@office\n  sets:\n    office: [10.0.0.0/8]\n",
			want: Config{
				TUN:    TUN{Name: "utun9", MTU: 1400, Addresses: []string{"10.99.0.1/24"}},
				TPROXY: TPROXY{Backend: "pf", Rules: []string{"tcp@office"}, Sets: map[string][]string{"office": {"10.0.0.0/8"}}},
			},
			out: "tun:\n    name: utun9\n    addresses:\n        - 10.99.0.1/24\n    mtu: 1400\ntproxy:\n    backend: pf\n    rules:\n        - tcp@office\n    sets:\n        office:\n            - 10.0.0.0/8\n",
		},
		{
			name: "capture",
			in:   "capture: {mode: tproxy, rule: home}\n",
			want: Config{Capture: Capture{Mode: CaptureTPROXY, Rule: "home"}},
			out:  "capture:\n    mode: tproxy\n    rule: home\n",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			var loaded Config
			if err := yaml.Unmarshal([]byte(testCase.in), &loaded); err != nil || !reflect.DeepEqual(loaded, testCase.want) {
				t.Fatalf("loaded %+v, %v; want %+v", loaded, err, testCase.want)
			}
			out, err := yaml.Marshal(testCase.want)
			if err != nil {
				t.Fatal(err)
			}
			_, rest, found := strings.Cut(string(out), "\n"+testCase.out)
			if !found || strings.HasPrefix(rest, " ") {
				t.Fatalf("config yaml = %q, want the top-level section %q", out, testCase.out)
			}
		})
	}
	// A rule's forward.udp from an older config is ignored rather than refused.
	var old Rule
	if err := yaml.Unmarshal([]byte("name: a\nforward: {port: 5432, udp: {mode: block}}\n"), &old); err != nil || !reflect.DeepEqual(old.Forward, Forward{Port: 5432}) {
		t.Fatalf("old rule = %#v, %v; want the forward without udp", old.Forward, err)
	}
}

func TestListenCipherSchema(t *testing.T) {
	listen := Listen{Port: 1080, Password: "secret", Cipher: "aes-256-gcm"}
	yamlOut, err := yaml.Marshal(listen)
	if err != nil {
		t.Fatal(err)
	}
	if want := "port: 1080\npassword: secret\ncipher: aes-256-gcm\n"; string(yamlOut) != want {
		t.Fatalf("yaml = %q, want %q", yamlOut, want)
	}
	var fromYAML Listen
	if err := yaml.Unmarshal(yamlOut, &fromYAML); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromYAML, listen) {
		t.Fatalf("yaml roundtrip = %#v, want %#v", fromYAML, listen)
	}
	jsonOut, err := json.Marshal(listen)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"host":"","port":1080,"password":"secret","cipher":"aes-256-gcm"}`; string(jsonOut) != want {
		t.Fatalf("json = %s, want %s", jsonOut, want)
	}
}

func TestListenAddress(t *testing.T) {
	for _, test := range []struct {
		name string
		host string
		port uint32
		want string
	}{
		{name: "default_host", port: 1088, want: "127.0.0.1:1088"},
		{name: "ipv4", host: "0.0.0.0", port: 1087, want: "0.0.0.0:1087"},
		{name: "ipv6", host: "::1", port: 1087, want: "[::1]:1087"},
		{name: "hostname", host: "localhost", port: 65535, want: "localhost:65535"},
		{name: "zero_port", want: "127.0.0.1:0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			address := Address{Host: test.host, Port: test.port}
			if got := address.String(); got != test.want {
				t.Fatalf("String() = %q, want %q", got, test.want)
			}
			listen := Listen{Host: test.host, Port: test.port}
			if got := listen.Address(); got != test.want {
				t.Fatalf("Address() = %q, want %q", got, test.want)
			}
		})
	}
	if got := (Listen{Virtual: "x"}).Address(); got != "virtual://x" {
		t.Fatalf("virtual Address() = %q, want %q", got, "virtual://x")
	}
}

func TestListenRemote(t *testing.T) {
	for _, way := range [][]bridgeconfig.Node{nil, {}, {{LB: []string{"ssh://user@host:22"}}}} {
		listen := Listen{Way: way}
		if got, want := listen.Remote(), len(way) > 0; got != want {
			t.Fatalf("Remote() with way %v = %v, want %v", way, got, want)
		}
	}
}

func TestListenSchemes(t *testing.T) {
	legacy := []Protocol{{Type: "http"}, {Type: "socks5"}, {Type: "socks4"}, {Type: "ssh"}}
	withShared := func(username, password string, protocols ...Protocol) []Protocol {
		for index := range protocols {
			protocols[index].Username, protocols[index].Password = username, password
		}
		return protocols
	}
	for _, test := range []struct {
		name   string
		listen Listen
		want   []Protocol
	}{
		{name: "empty", want: legacy},
		{name: "legacy_credentials", listen: Listen{Username: "user", Password: "secret"}, want: withShared("user", "secret", slices.Clone(legacy)...)},
		{
			name:   "legacy_cipher",
			listen: Listen{Password: "secret", Cipher: "aes-256-gcm"},
			want:   append(withShared("", "secret", slices.Clone(legacy)...), Protocol{Type: "ss", Password: "secret", Cipher: "aes-256-gcm"}),
		},
		{name: "explicit_only", listen: Listen{Cipher: "aes-256-gcm", Protocols: []Protocol{{Type: "socks5"}}}, want: []Protocol{{Type: "socks5"}}},
		{
			name:   "inherit_shared",
			listen: Listen{Username: "user", Password: "secret", Cipher: "aes-256-gcm", Protocols: []Protocol{{Type: "http"}, {Type: "ss"}, {Type: "socks4", Username: "bob"}}},
			want: []Protocol{
				{Type: "http", Username: "user", Password: "secret"},
				{Type: "ss", Username: "user", Password: "secret", Cipher: "aes-256-gcm"},
				{Type: "socks4", Username: "bob", Password: "secret"},
			},
		},
		{
			name:   "override_shared",
			listen: Listen{Username: "user", Password: "secret", Cipher: "aes-256-gcm", Protocols: []Protocol{{Type: "ss", Password: "other", Cipher: "chacha20-ietf-poly1305"}, {Type: "http", Username: "alice", Password: "pw"}}},
			want: []Protocol{
				{Type: "ss", Username: "user", Password: "other", Cipher: "chacha20-ietf-poly1305"},
				{Type: "http", Username: "alice", Password: "pw"},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := slices.Clone(test.listen.Protocols)
			got := test.listen.Schemes()
			// An empty result may be nil or not.
			if (len(got) != 0 || len(test.want) != 0) && !reflect.DeepEqual(got, test.want) {
				t.Fatalf("Schemes() = %#v, want %#v", got, test.want)
			}
			if !reflect.DeepEqual(test.listen.Protocols, before) {
				t.Fatalf("Schemes() mutated Protocols: %#v", test.listen.Protocols)
			}
			if len(test.listen.Protocols) != 0 && len(got) != 0 {
				got[0].Type = "mutated"
				if test.listen.Protocols[0].Type == "mutated" {
					t.Fatal("Schemes() shares its backing array with Protocols")
				}
			}
		})
	}
	if !slices.Equal(DefaultProtocols, []string{"http", "socks5", "socks4", "ssh"}) {
		t.Fatalf("DefaultProtocols = %v", DefaultProtocols)
	}
}

func TestProtocolUser(t *testing.T) {
	for _, test := range []struct {
		name     string
		protocol Protocol
		want     string
	}{
		{name: "unauthenticated", protocol: Protocol{Type: "http"}},
		{name: "password_only", protocol: Protocol{Type: "socks5", Password: "secret"}},
		{name: "username_only", protocol: Protocol{Type: "ssh", Username: "user"}, want: "user"},
		{name: "username_and_password", protocol: Protocol{Type: "http", Username: "user@host", Password: "p:a/ss"}, want: url.UserPassword("user@host", "p:a/ss").String()},
		{name: "socks4_drops_password", protocol: Protocol{Type: "socks4", Username: "user", Password: "secret"}, want: "user"},
		{name: "ss", protocol: Protocol{Type: "ss", Username: "user", Password: "p:a/ss", Cipher: "aes-256-gcm"}, want: url.UserPassword("aes-256-gcm", "p:a/ss").String()},
		{name: "ss_without_cipher", protocol: Protocol{Type: "ss", Password: "secret"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			user := test.protocol.User()
			if test.want == "" {
				if user != nil {
					t.Fatalf("User() = %v, want nil", user)
				}
				return
			}
			if user == nil || user.String() != test.want {
				t.Fatalf("User() = %v, want %q", user, test.want)
			}
		})
	}
}

func TestListenProtocolsSchema(t *testing.T) {
	listen := Listen{Port: 1080, Password: "secret", Protocols: []Protocol{{Type: "http", Username: "alice"}, {Type: "ss", Cipher: "aes-256-gcm", Password: "other"}}}
	yamlOut, err := yaml.Marshal(listen)
	if err != nil {
		t.Fatal(err)
	}
	wantYAML := "port: 1080\npassword: secret\nprotocols:\n    - type: http\n      username: alice\n    - type: ss\n      password: other\n      cipher: aes-256-gcm\n"
	if string(yamlOut) != wantYAML {
		t.Fatalf("yaml = %q, want %q", yamlOut, wantYAML)
	}
	var fromYAML Listen
	if err := yaml.Unmarshal(yamlOut, &fromYAML); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromYAML, listen) {
		t.Fatalf("yaml roundtrip = %#v, want %#v", fromYAML, listen)
	}
	jsonOut, err := json.Marshal(listen)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON := `{"host":"","port":1080,"password":"secret","protocols":[{"type":"http","username":"alice"},{"type":"ss","password":"other","cipher":"aes-256-gcm"}]}`
	if string(jsonOut) != wantJSON {
		t.Fatalf("json = %s, want %s", jsonOut, wantJSON)
	}
	var fromJSON Listen
	if err := json.Unmarshal(jsonOut, &fromJSON); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromJSON, listen) {
		t.Fatalf("json roundtrip = %#v, want %#v", fromJSON, listen)
	}
}

func TestDefaultDir(t *testing.T) {
	homeEnv := "HOME"
	if runtime.GOOS == "windows" {
		homeEnv = "USERPROFILE"
	}
	home := t.TempDir()
	t.Setenv(homeEnv, home)
	dir, err := DefaultDir()
	if want := filepath.Join(home, ".jumpway"); err != nil || dir != want {
		t.Fatalf("DefaultDir() = %q, %v; want %q, nil", dir, err, want)
	}
	t.Setenv(homeEnv, "")
	if _, err := DefaultDir(); err == nil {
		t.Fatal("DefaultDir() succeeded without a home directory")
	}
}

func TestStoreIsolation(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	other := NewStore(t.TempDir())
	if got := store.Dir(); got != dir {
		t.Fatalf("Dir() = %q, want %q", got, dir)
	}
	if got, want := store.Path(), filepath.Join(dir, "config.yaml"); got != want {
		t.Fatalf("Path() = %q, want %q", got, want)
	}
	const content = "web_ui:\n  port: 1088\n"
	if err := store.SaveRaw([]byte(content)); err != nil {
		t.Fatal(err)
	}
	const otherContent = "web_ui:\n  port: 1089\n"
	if err := other.SaveRaw([]byte(otherContent)); err != nil {
		t.Fatal(err)
	}
	for candidate, want := range map[*Store]string{store: content, other: otherContent} {
		data, err := candidate.LoadRaw()
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != want {
			t.Fatalf("LoadRaw() = %q, want %q", data, want)
		}
	}
}

func TestStoreInit(t *testing.T) {
	for _, name := range []string{"missing", "empty", "existing"} {
		t.Run(name, func(t *testing.T) {
			store := NewStore(filepath.Join(t.TempDir(), ".jumpway"))
			want := defaultConfig
			if name != "missing" {
				content := ""
				if name == "existing" {
					content = "# keep this\nweb_ui:\n  port: 1088\n"
					want = content
				}
				if err := store.SaveRaw([]byte(content)); err != nil {
					t.Fatal(err)
				}
			}
			if err := store.Init(); err != nil {
				t.Fatal(err)
			}
			data, err := store.LoadRaw()
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != want {
				t.Fatalf("LoadRaw() after Init() = %q, want %q", data, want)
			}
		})
	}
}

func TestNoProxyGetListFromFiles(t *testing.T) {
	home := t.TempDir()
	homeEnv := "HOME"
	if runtime.GOOS == "windows" {
		homeEnv = "USERPROFILE"
	}
	t.Setenv(homeEnv, home)
	if err := os.WriteFile(filepath.Join(home, "no_proxy.txt"), []byte("home.example\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, hostname := range []string{"first.example", "second.example"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "no_proxy.txt"), []byte(hostname+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		noProxy := NoProxy{FromFile: []string{"./no_proxy.txt", "~/no_proxy.txt"}}
		want := []string{"home.example", hostname}
		slices.Sort(want)
		if got := noProxy.GetList(dir); !reflect.DeepEqual(got, want) {
			t.Fatalf("GetList(%q) = %v, want %v", dir, got, want)
		}
	}
}

func TestNoProxyHTTPCacheIsolation(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		io.WriteString(writer, "cached.example\n")
	}))
	t.Cleanup(server.Close)
	noProxy := NoProxy{FromFile: []string{server.URL + "/no_proxy.txt"}}
	dirs := []string{t.TempDir(), t.TempDir()}
	for _, dir := range dirs {
		if got := noProxy.GetList(dir); !slices.Equal(got, []string{"cached.example"}) {
			t.Fatalf("GetList(%q) = %v, want [cached.example]", dir, got)
		}
	}
	server.Close()
	if requests != len(dirs) {
		t.Fatalf("HTTP requests = %d, want %d independent cache fills", requests, len(dirs))
	}
	for _, dir := range dirs {
		if got := noProxy.GetList(dir); !slices.Equal(got, []string{"cached.example"}) {
			t.Fatalf("cached GetList(%q) = %v, want [cached.example]", dir, got)
		}
	}
}

func TestStoreSaveRawAtomic(t *testing.T) {
	t.Run("replace", func(t *testing.T) {
		store := NewStore(t.TempDir())
		for _, content := range []string{"# first\nweb_ui:\n  port: 1088\n", "# latest\nweb_ui:\n  port: 0\n"} {
			if err := store.SaveRaw([]byte(content)); err != nil {
				t.Fatal(err)
			}
			data, err := store.LoadRaw()
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != content {
				t.Fatalf("LoadRaw() = %q, want %q", data, content)
			}
		}
		entries, err := os.ReadDir(store.Dir())
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "config.yaml" {
			t.Fatalf("unexpected config directory entries: %v", entries)
		}
		info, err := os.Stat(store.Path())
		if err != nil {
			t.Fatal(err)
		}
		// Windows has no Unix permission bits: Chmod(0644) only clears the
		// read-only attribute, and a writable file reports as 0666.
		wantMode := os.FileMode(0o644)
		if runtime.GOOS == "windows" {
			wantMode = 0o666
		}
		if info.Mode().Perm() != wantMode {
			t.Fatalf("config mode = %04o, want %04o", info.Mode().Perm(), wantMode)
		}
	})
	t.Run("concurrent", func(t *testing.T) {
		store := NewStore(t.TempDir())
		const saveCount = 16
		contents := make([][]byte, saveCount)
		for index := range contents {
			contents[index] = bytes.Repeat([]byte{byte('a' + index)}, 64*1024)
		}
		if err := store.SaveRaw(contents[0]); err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var saves sync.WaitGroup
		for _, content := range contents {
			saves.Add(1)
			go func() {
				defer saves.Done()
				<-start
				if err := store.SaveRaw(content); err != nil {
					t.Errorf("concurrent SaveRaw() failed: %v", err)
				}
			}()
		}
		close(start)
		for range saveCount {
			data, err := store.LoadRaw()
			if err != nil {
				t.Errorf("concurrent LoadRaw() failed: %v", err)
				continue
			}
			matched := false
			for _, content := range contents {
				if bytes.Equal(data, content) {
					matched = true
					break
				}
			}
			if !matched {
				t.Errorf("concurrent read returned partial or mixed content (%d bytes)", len(data))
			}
		}
		saves.Wait()
		entries, err := os.ReadDir(store.Dir())
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "config.yaml" {
			t.Fatalf("unexpected config directory entries after concurrent saves: %v", entries)
		}
	})
	t.Run("rename_failure", func(t *testing.T) {
		store := NewStore(t.TempDir())
		if err := os.MkdirAll(store.Path(), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := store.SaveRaw([]byte("replacement")); err == nil {
			t.Fatal("SaveRaw() succeeded with a directory as the destination")
		}
		entries, err := os.ReadDir(store.Dir())
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "config.yaml" || !entries[0].IsDir() {
			t.Fatalf("failed save changed the destination or left temporary files: %v", entries)
		}
	})
}

func TestStoreSaveRoundTrip(t *testing.T) {
	store := NewStore(t.TempDir())
	want := &Config{
		WebUI: Address{Host: "127.0.0.1", Port: 1088},
		Rules: []Rule{{Name: "a", Disabled: true, Listen: Listen{
			Host:     "::1",
			Port:     1087,
			Way:      []bridgeconfig.Node{{LB: []string{"ssh://user@host:22"}}},
			Username: "user",
			Password: "secret",
		}, Forward: Forward{Way: []bridgeconfig.Node{
			{LB: []string{"socks5://a:1080"}},
			{LB: []string{"http://b:8080", "cmd:ssh host nc %h %p"}},
		}}}},
		NoProxy: NoProxy{
			List:     []string{"localhost", "127.0.0.0/8"},
			FromEnv:  []string{"NO_PROXY"},
			FromFile: []string{"./no_proxy.txt"},
		},
	}
	if err := store.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Load() = %#v, want %#v", got, want)
	}
	if !reflect.DeepEqual(got.Rules[0].Forward.Way[0].LB, want.Rules[0].Forward.Way[0].LB) {
		t.Fatalf("single-node LB = %v, want %v", got.Rules[0].Forward.Way[0].LB, want.Rules[0].Forward.Way[0].LB)
	}
	data, err := store.LoadRaw()
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Rules []struct {
			Listen struct {
				Way []map[string][]string `yaml:"way"`
			} `yaml:"listen"`
			Forward struct {
				Way []map[string][]string `yaml:"way"`
			} `yaml:"forward"`
		} `yaml:"rules"`
	}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		t.Fatalf("node did not marshal as a YAML mapping: %v", err)
	}
	if len(raw.Rules) == 0 || len(raw.Rules[0].Forward.Way) == 0 || !reflect.DeepEqual(raw.Rules[0].Forward.Way[0]["lb"], want.Rules[0].Forward.Way[0].LB) {
		t.Fatalf("single-LB node did not marshal as an lb list: %s", data)
	}
	if len(raw.Rules[0].Listen.Way) == 0 || !reflect.DeepEqual(raw.Rules[0].Listen.Way[0]["lb"], want.Rules[0].Listen.Way[0].LB) {
		t.Fatalf("listen node did not marshal as an lb list: %s", data)
	}
}

func TestStoreSaveForwardRoundTrip(t *testing.T) {
	for _, test := range []struct {
		name string
		yaml string
	}{
		{
			name: "port_forward",
			yaml: "rules:\n  - name: db\n    listen: {port: 15432}\n    forward: {host: 10.0.0.5, port: 5432}\n",
		},
		{
			name: "proxy",
			yaml: "rules:\n  - name: proxy\n    listen: {port: 9000}\n    forward: {way: [{lb: [socks5://host:1080]}]}\n",
		},
		{
			name: "zero_listen_and_forward",
			yaml: "rules:\n  - name: direct\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := NewStore(t.TempDir())
			if err := store.SaveRaw([]byte(test.yaml)); err != nil {
				t.Fatal(err)
			}
			conf, err := store.Load()
			if err != nil {
				t.Fatal(err)
			}
			if err := store.Save(conf); err != nil {
				t.Fatal(err)
			}
			got, err := store.Load()
			if err != nil {
				t.Fatal(err)
			}
			data, err := store.LoadRaw()
			if err != nil {
				t.Fatal(err)
			}
			var actual, want struct {
				Rules []map[string]any `yaml:"rules"`
			}
			if err := yaml.Unmarshal(data, &actual); err != nil {
				t.Fatal(err)
			}
			if err := yaml.Unmarshal([]byte(test.yaml), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(actual.Rules, want.Rules) {
				t.Fatalf("saved rules = %#v, want %#v", actual.Rules, want.Rules)
			}
			if !reflect.DeepEqual(got.Rules, conf.Rules) {
				t.Fatalf("loaded rules = %#v, want %#v", got.Rules, conf.Rules)
			}
		})
	}
}

func TestJSONTags(t *testing.T) {
	tests := []struct {
		name    string
		value   any
		keys    []string
		omitted []string
	}{
		{
			name:    "config",
			value:   Config{},
			keys:    []string{"web_ui", "rules", "no_proxy"},
			omitted: []string{"current_context", "contexts", "proxy", "WebUI", "Rules", "NoProxy", "dns", "DNS"},
		},
		{
			name:  "config_with_dns",
			value: Config{DNS: DNS{Server: "1.1.1.1:53"}},
			keys:  []string{"web_ui", "rules", "no_proxy", "dns"},
		},
		{
			name:  "config_with_udp",
			value: Config{UDP: UDP{Idle: 1}},
			keys:  []string{"web_ui", "rules", "no_proxy", "udp"},
		},
		{
			name:  "config_with_capture",
			value: Config{Capture: Capture{Mode: CaptureTUN, Rule: "a"}},
			keys:  []string{"web_ui", "rules", "no_proxy", "capture"},
		},
		{
			name:  "config_with_tun_and_tproxy",
			value: Config{TUN: TUN{MTU: 1400}, TPROXY: TPROXY{Backend: "pf"}},
			keys:  []string{"web_ui", "rules", "no_proxy", "tun", "tproxy"},
		},
		{
			name:  "tun",
			value: TUN{Name: "a", Addresses: []string{"x"}, MTU: 1, Rules: []string{"x"}, Sets: map[string][]string{"a": {"x"}}, StrictRoutes: true, Stack: "mixed"},
			keys:  []string{"name", "addresses", "mtu", "rules", "sets", "strict_routes", "stack"},
		},
		{
			name:  "tproxy",
			value: TPROXY{Backend: "pf", Rules: []string{"x"}, Sets: map[string][]string{"a": {"x"}}},
			keys:  []string{"backend", "rules", "sets"},
		},
		{
			name:    "enabled_rule",
			value:   Rule{},
			keys:    []string{"name", "listen", "forward"},
			omitted: []string{"disabled", "way"},
		},
		{
			name:    "disabled_rule",
			value:   Rule{Disabled: true},
			keys:    []string{"name", "disabled", "listen", "forward"},
			omitted: []string{"way"},
		},
		{
			name:    "direct_proxy_forward",
			value:   Forward{},
			omitted: []string{"host", "port", "way", "udp", "dns"},
		},
		{
			name:    "empty_udp",
			value:   UDP{},
			omitted: []string{"mode", "nat", "idle"},
		},
		{
			name:  "udp",
			value: UDP{Mode: UDPModeDirect, NAT: NATSymmetric, Idle: 120},
			keys:  []string{"mode", "nat", "idle"},
		},
		{
			name:    "empty_dns",
			value:   DNS{},
			omitted: []string{"mode", "server", "idle"},
		},
		{
			name:  "dns",
			value: DNS{Mode: DNSModeTCP, Server: "1.1.1.1:53", Idle: 30},
			keys:  []string{"mode", "server", "idle"},
		},
		{
			name:    "chained_proxy_forward",
			value:   Forward{Way: []bridgeconfig.Node{{LB: []string{"socks5://host:1080"}}}},
			keys:    []string{"way"},
			omitted: []string{"host", "port"},
		},
		{
			name:  "port_forward",
			value: Forward{Host: "10.0.0.5", Port: 5432, Way: []bridgeconfig.Node{{LB: []string{"ssh://u@bastion:22"}}}},
			keys:  []string{"host", "port", "way"},
		},
		{
			name:  "address",
			value: Address{},
			keys:  []string{"host", "port"},
		},
		{
			name:    "local_listen",
			value:   Listen{},
			keys:    []string{"host", "port"},
			omitted: []string{"way", "username", "password", "cipher", "protocols"},
		},
		{
			name:    "protocol",
			value:   Protocol{Type: "http"},
			keys:    []string{"type"},
			omitted: []string{"username", "password", "cipher"},
		},
		{
			name: "remote_listen_with_credentials",
			value: Listen{
				Way:      []bridgeconfig.Node{{LB: []string{"ssh://user@host:22"}}},
				Username: "user",
				Password: "secret",
			},
			keys: []string{"host", "port", "way", "username", "password"},
		},
		{
			name:  "no_proxy",
			value: NoProxy{},
			keys:  []string{"list", "from_env", "from_file"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data, err := json.Marshal(test.value)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Fatal(err)
			}
			for _, key := range test.keys {
				if _, ok := fields[key]; !ok {
					t.Errorf("JSON %s is missing key %q", data, key)
				}
			}
			for _, key := range test.omitted {
				if _, ok := fields[key]; ok {
					t.Errorf("JSON %s should omit key %q", data, key)
				}
			}
		})
	}
}

func TestIPLocationSettings(t *testing.T) {
	got, err := IPLocation{UpdateInterval: "48h"}.Settings("/conf")
	if err != nil {
		t.Fatal(err)
	}
	want := geoip.Settings{
		CountrySource:  geoip.DefaultCountrySource,
		ASNSource:      geoip.DefaultASNSource,
		UpdateInterval: 48 * time.Hour,
		CachePath:      filepath.Join("/conf", "cache", "iplocation"),
		// Unset means on.
		ResolveNames:      true,
		ResolveProxyHosts: true,
	}
	if got != want {
		t.Fatalf("Settings = %+v, want %+v", got, want)
	}
	off := false
	got, err = IPLocation{ResolveProxyHosts: &off}.Settings("/conf")
	if err != nil || got.ResolveProxyHosts || !got.ResolveNames {
		t.Fatalf("resolve_proxy_hosts: false gave %+v, %v", got, err)
	}
	got, err = IPLocation{ResolveDomains: &off}.Settings("/conf")
	if err != nil || got.ResolveNames || !got.ResolveProxyHosts {
		t.Fatalf("resolve_domains: false gave %+v, %v", got, err)
	}
}

func TestProxyHosts(t *testing.T) {
	node := func(urls ...string) bridgeconfig.Node { return bridgeconfig.Node{LB: urls} }
	conf := &Config{Rules: []Rule{
		{Name: "a", Forward: Forward{Way: []bridgeconfig.Node{
			node("socks5://Proxy.Example.com:1080", "http://user:pass@backup.example.net:8080"),
			node("ssh://203.0.113.7:22", "ssh://[2001:db8::1]:22"),
			node("cmd:nc %h %p"),
		}}},
		{Name: "b", Listen: Listen{Way: []bridgeconfig.Node{node("ssh://bastion.example.org")}},
			Forward: Forward{Way: []bridgeconfig.Node{node("socks5://proxy.example.com:1081")}}},
	}}
	want := []string{"backup.example.net", "bastion.example.org", "proxy.example.com"}
	if got := conf.ProxyHosts(); !slices.Equal(got, want) {
		t.Fatalf("ProxyHosts = %q, want %q", got, want)
	}
}

func TestParseNetwork(t *testing.T) {
	for entry, want := range map[string]string{
		"192.168.1.1":    "192.168.1.1/32",
		"10.1.2.3/8":     "10.0.0.0/8",
		"2001:db8::1":    "2001:db8::1/128",
		"2001:db8::1/32": "2001:db8::/32",
	} {
		got, err := ParseNetwork(entry)
		if err != nil || got.String() != want {
			t.Errorf("ParseNetwork(%q) = %v, %v, want %s", entry, got, err, want)
		}
	}
	for _, entry := range []string{"", "lan", "1.2.3.4/33", "fe80::1%eth0"} {
		if _, err := ParseNetwork(entry); err == nil {
			t.Errorf("ParseNetwork(%q) succeeded, want an error", entry)
		}
	}
}

func TestStoreSaveCapture(t *testing.T) {
	store := NewStore(t.TempDir())
	original := "# my proxies\nweb_ui: {host: 127.0.0.1, port: 1088} # the UI\nrules:\n  - name: home # at home\n    listen: {port: 1080}\n"
	if err := store.SaveRaw([]byte(original)); err != nil {
		t.Fatal(err)
	}
	load := func() (*Config, string) {
		t.Helper()
		conf, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := store.LoadRaw()
		if err != nil {
			t.Fatal(err)
		}
		return conf, string(raw)
	}
	selected := Capture{Mode: CaptureTUN, Rule: "home"}
	if err := store.SaveCapture(selected); err != nil {
		t.Fatal(err)
	}
	conf, raw := load()
	if conf.Capture != selected || conf.WebUI.Port != 1088 || len(conf.Rules) != 1 || conf.Rules[0].Name != "home" {
		t.Fatalf("config after selecting = %+v", conf)
	}
	for _, comment := range []string{"# my proxies", "# the UI", "# at home"} {
		if !strings.Contains(raw, comment) {
			t.Fatalf("selecting dropped the comment %q: %q", comment, raw)
		}
	}
	// Selecting again replaces the section rather than adding one.
	selected = Capture{Mode: CaptureTPROXY, Rule: "home"}
	if err := store.SaveCapture(selected); err != nil {
		t.Fatal(err)
	}
	if conf, raw = load(); conf.Capture != selected || strings.Count(raw, "capture:") != 1 {
		t.Fatalf("config after reselecting = %+v, %q", conf.Capture, raw)
	}
	if err := store.SaveCapture(Capture{}); err != nil {
		t.Fatal(err)
	}
	if conf, raw = load(); conf.Capture != (Capture{}) || strings.Contains(raw, "capture") || !strings.Contains(raw, "# at home") {
		t.Fatalf("config after turning the capture off = %+v, %q", conf.Capture, raw)
	}
	// A selection the config refuses is not written.
	if err := store.SaveCapture(Capture{Mode: CaptureTUN}); err == nil {
		t.Fatal("saved a capture without a rule")
	}
	if _, after := load(); after != raw {
		t.Fatalf("a refused selection changed the config: %q", after)
	}
	// An empty file takes the section too.
	if err := store.SaveRaw(nil); err != nil {
		t.Fatal(err)
	}
	selected = Capture{Mode: CaptureTUN, Rule: "home"}
	if err := store.SaveCapture(selected); err != nil {
		t.Fatal(err)
	}
	if conf, _ = load(); conf.Capture != selected {
		t.Fatalf("capture saved into an empty config = %+v", conf.Capture)
	}
}

func TestParseDNSServer(t *testing.T) {
	for _, test := range []struct {
		server    string
		want      DNSServer
		wantError string
	}{
		{server: "1.1.1.1:53", want: DNSServer{Address: "1.1.1.1:53", Protocol: "udp"}},
		{server: "[2606:4700::1111]:53", want: DNSServer{Address: "[2606:4700::1111]:53", Protocol: "udp"}},
		{server: "dns.example:5353", wantError: "is a UDP server, whose host must be an IP: ask a name over tcp:// or tls://"},
		{server: "udp://1.1.1.1", want: DNSServer{Address: "1.1.1.1:53", Protocol: "udp"}},
		{server: "udp://[2606:4700::1111]:5353", want: DNSServer{Address: "[2606:4700::1111]:5353", Protocol: "udp"}},
		{server: "udp://dns.example", wantError: "is a UDP server, whose host must be an IP: ask a name over tcp:// or tls://"},
		{server: "tcp://1.1.1.1", want: DNSServer{Address: "1.1.1.1:53", Protocol: "tcp"}},
		{server: "tcp://[2606:4700::1111]", want: DNSServer{Address: "[2606:4700::1111]:53", Protocol: "tcp"}},
		{server: "tcp://dns.example:5353", want: DNSServer{Address: "dns.example:5353", Protocol: "tcp"}},
		{server: "tls://dns.google", want: DNSServer{Address: "dns.google:853", Protocol: "tls"}},
		{server: "tls://1.1.1.1:8853", want: DNSServer{Address: "1.1.1.1:8853", Protocol: "tls"}},
		{server: "tls://[2606:4700::1111]?sni=one.one.one.one", want: DNSServer{Address: "[2606:4700::1111]:853", Protocol: "tls", ServerName: "one.one.one.one"}},
		{server: "udp://1.1.1.1?sni=x", wantError: `has an unknown parameter "sni"`},
		{server: "1.1.1.1", wantError: "must be host:port"},
		{server: "tcp://", wantError: "must be host or host:port"},
		{server: "tls://2606:4700::1111", wantError: "must be host or host:port"},
		{server: "tls://[1.1.1.1]", wantError: "must be host or host:port"},
		{server: "tls://[::1", wantError: "must be host or host:port"},
		{server: "tls://dns.google:", wantError: "port must be a number from 1 to 65535"},
		{server: "tls://dns.google:0", wantError: "port must be a number from 1 to 65535"},
		{server: "tls://dns.google/dns-query", wantError: "must be tls://host[:port]"},
		{server: "tls://user@dns.google", wantError: "must be tls://host[:port]"},
		{server: "tls://dns.google?sni=", wantError: "must give sni one name"},
		{server: "tls://dns.google?sni=a&sni=b", wantError: "must give sni one name"},
		{server: "tls://dns.google?insecure=1", wantError: `has an unknown parameter "insecure"`},
		{server: "tcp://dns.google?sni=dns.google", wantError: `has an unknown parameter "sni"`},
		{server: "quic://1.1.1.1", wantError: `scheme "quic" is unknown, use udp://, tcp:// or tls://`},
		{server: "tls://dns.google ", wantError: "must not start or end with whitespace"},
	} {
		t.Run(test.server, func(t *testing.T) {
			got, err := ParseDNSServer(test.server)
			if test.wantError != "" {
				if err == nil || err.Error() != test.wantError {
					t.Fatalf("ParseDNSServer(%q) = %+v, %v; want the error %q", test.server, got, err, test.wantError)
				}
				return
			}
			if err != nil || got != test.want {
				t.Fatalf("ParseDNSServer(%q) = %+v, %v; want %+v", test.server, got, err, test.want)
			}
		})
	}
}

func TestDNSServers(t *testing.T) {
	for _, test := range []struct {
		dns  DNS
		want []DNSServer
	}{
		{dns: DNS{}, want: []DNSServer{}},
		// The server of earlier configurations is asked over TCP, as it was.
		{dns: DNS{Server: "1.1.1.1:53"}, want: []DNSServer{{Address: "1.1.1.1:53", Protocol: "tcp"}}},
		{dns: DNS{Server: "dns.example:53"}, want: []DNSServer{{Address: "dns.example:53", Protocol: "tcp"}}},
		{dns: DNS{Servers: []string{"1.1.1.1:53", "tls://dns.google"}}, want: []DNSServer{{Address: "1.1.1.1:53", Protocol: "udp"}, {Address: "dns.google:853", Protocol: "tls"}}},
	} {
		if got := test.dns.DNSServers(); !slices.Equal(got, test.want) {
			t.Errorf("%+v.DNSServers() = %+v, want %+v", test.dns, got, test.want)
		}
	}
}

func TestValidateRoute(t *testing.T) {
	way := []bridgeconfig.Node{{LB: []string{"socks5://127.0.0.1:1080"}}}
	valid := func() *Config {
		return &Config{
			Rules: []Rule{
				{Name: "default", Listen: Listen{Port: 1087}, Forward: Forward{Way: way}},
				{Name: "jp", Disabled: true, Listen: Listen{Port: 1089}, Forward: Forward{Way: way}},
				{Name: "ssh", Listen: Listen{Port: 2222}, Forward: Forward{Host: "10.0.0.1", Port: 22}},
			},
			Route: Route{
				Rules: []string{"reject->*.ads.example", "direct->@reserved,@no_proxy,@lan,geo:cn,*.cn", "jp->geo:jp", "us:tcp->asn:7018", "proxy"},
				Sets:  map[string][]string{"lan": {"192.168.0.0/16"}},
				Outbounds: map[string]Outbound{
					"jp": {Rule: "jp"},
					"us": {Way: way},
				},
			},
		}
	}
	if err := Validate(valid()); err != nil {
		t.Fatal(err)
	}
	for name, scenario := range map[string]struct {
		change func(*Config)
		want   string
	}{
		"unparsable route":      {func(c *Config) { c.Route.Rules = []string{"direct->geo:china"} }, "route.rules[0]"},
		"unknown outbound":      {func(c *Config) { c.Route.Rules = []string{"eu->geo:de"} }, "not defined"},
		"unknown set":           {func(c *Config) { c.Route.Rules = []string{"direct->@home"} }, "@home"},
		"builtin outbound":      {func(c *Config) { c.Route.Outbounds["direct"] = Outbound{Way: way} }, "built in"},
		"outbound name":         {func(c *Config) { c.Route.Outbounds["JP"] = Outbound{Way: way} }, "lower-case"},
		"empty outbound":        {func(c *Config) { c.Route.Outbounds["eu"] = Outbound{} }, "neither"},
		"rule and way":          {func(c *Config) { c.Route.Outbounds["eu"] = Outbound{Rule: "jp", Way: way} }, "both"},
		"missing rule":          {func(c *Config) { c.Route.Outbounds["eu"] = Outbound{Rule: "eu"} }, "not a rule"},
		"fixed target rule":     {func(c *Config) { c.Route.Outbounds["eu"] = Outbound{Rule: "ssh"} }, "fixed target"},
		"bad way":               {func(c *Config) { c.Route.Outbounds["eu"] = Outbound{Way: []bridgeconfig.Node{{LB: []string{"bogus"}}}} }, "route.outbounds.eu.way"},
		"bad set":               {func(c *Config) { c.Route.Sets["lan"] = []string{"lan"} }, "route.sets.lan"},
		"routes of a forward":   {func(c *Config) { c.Rules[2].Forward.Routes = []string{"direct"} }, "only used by proxy rules"},
		"bad rule routes":       {func(c *Config) { c.Rules[0].Forward.Routes = []string{"eu"} }, "rules[0].forward.routes[0]"},
		"geo without databases": {func(c *Config) { c.IPLocation.Disabled = true }, "ip_location.disabled"},
	} {
		t.Run(name, func(t *testing.T) {
			conf := valid()
			scenario.change(conf)
			err := Validate(conf)
			if err == nil || !strings.Contains(err.Error(), scenario.want) {
				t.Fatalf("Validate = %v, want an error about %q", err, scenario.want)
			}
		})
	}
	conf := valid()
	conf.IPLocation.Disabled = true
	conf.Route.Rules = []string{"direct->@reserved"}
	conf.Rules[0].Forward.Routes = []string{"proxy"}
	if err := Validate(conf); err != nil {
		t.Fatalf("routes without geo need no databases: %v", err)
	}
}

func TestRouteRulesOf(t *testing.T) {
	route := Route{Rules: []string{"direct"}}
	if got := route.RulesOf(Forward{}); !slices.Equal(got, []string{"direct"}) {
		t.Fatal(got)
	}
	if got := route.RulesOf(Forward{Routes: []string{"proxy"}}); !slices.Equal(got, []string{"proxy"}) {
		t.Fatal(got)
	}
	if !route.Resolves() {
		t.Fatal("an unset resolve_domains does not resolve")
	}
	no := false
	if (Route{ResolveDomains: &no}).Resolves() {
		t.Fatal("resolve_domains: false resolves")
	}
}
