package config

import (
	"encoding/json"
	"net/url"
	"reflect"
	"slices"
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

func TestRuleJSONKeepsHops(t *testing.T) {
	const piped = "cmd:sh -c 'nc %h %p | tee log'"
	rule := Rule{
		Name:    "r",
		Listen:  Listen{Port: 9000, Way: []bridgeconfig.Node{{LB: []string{"ssh://u@h:22"}}}},
		Forward: Forward{Way: []bridgeconfig.Node{{LB: []string{piped}}, {LB: []string{"socks5://a:1", "socks5://b:1"}}}},
	}
	data, err := json.Marshal(rule)
	if err != nil {
		t.Fatal(err)
	}
	// Every hop is an object, even one of a single URL, so the "|" inside it is not read as a separator.
	const want = `{"name":"r","listen":{"host":"","port":9000,"way":[{"lb":["ssh://u@h:22"]}]},"forward":{"way":[{"lb":["cmd:sh -c 'nc %h %p | tee log'"]},{"lb":["socks5://a:1","socks5://b:1"]}]}}`
	if string(data) != want {
		t.Fatalf("json = %s, want %s", data, want)
	}
	var back Rule
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, rule) {
		t.Fatalf("round trip = %#v, want %#v", back, rule)
	}
	// No hops: the field is left out, as before.
	data, err = json.Marshal(Rule{Name: "d", Forward: Forward{Port: 5432}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"name":"d","listen":{"host":"","port":0},"forward":{"port":5432}}`; string(data) != want {
		t.Fatalf("json = %s, want %s", data, want)
	}
}
