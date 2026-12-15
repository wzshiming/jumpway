package config

import (
	"encoding/json"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"gopkg.in/yaml.v3"
)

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
