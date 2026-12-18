package config

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"gopkg.in/yaml.v3"
)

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
			// The mode of earlier configurations, removed, is left out: the file still loads, and is not written back.
			name: "dns_with_the_removed_mode",
			in:   "dns: {mode: udp, idle: 5}\n",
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
			name:    "dns",
			value:   DNS{Server: "1.1.1.1:53", Idle: 30},
			keys:    []string{"server", "idle"},
			omitted: []string{"mode"},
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
