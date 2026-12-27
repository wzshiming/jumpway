package settings

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/settings/config"
	"gopkg.in/yaml.v3"
)

func TestValidate(t *testing.T) {
	rules := func(rules ...config.Rule) config.Config { return config.Config{Rules: rules} }
	web := func(host string, port uint32) App { return App{WebUI: config.Address{Host: host, Port: port}} }
	for _, test := range []struct {
		name      string
		conf      *Settings
		wantError string
	}{
		{name: "nil", wantError: "config is nil"},
		{name: "empty", conf: &Settings{}},
		{name: "maximum_ports", conf: &Settings{App: web("", 65535),
			Config: rules(config.Rule{Name: "a", Listen: config.Listen{Host: "::1", Port: 65535}})}},
		{name: "web_ui_port_before_rules", conf: &Settings{App: web("", 70000), Config: rules(config.Rule{})},
			wantError: "web_ui.port 70000 is out of range (0-65535)"},
		{name: "the runtime's", conf: &Settings{Config: rules(config.Rule{Name: "a", Listen: config.Listen{Port: 65536}})},
			wantError: "rules[0].listen.port 65536 is out of range (0-65535)"},
		{name: "duplicate_web_ui_address", conf: &Settings{App: web("127.0.0.1", 1088),
			Config: rules(config.Rule{Name: "a", Listen: config.Listen{Port: 1088}})},
			wantError: "rules[0].listen address 127.0.0.1:1088 is already used by web_ui"},
		{name: "default_web_ui_host", conf: &Settings{App: web("", 1088),
			Config: rules(config.Rule{Name: "a", Listen: config.Listen{Host: "127.0.0.1", Port: 1088}})},
			wantError: "rules[0].listen address 127.0.0.1:1088 is already used by web_ui"},
		{name: "disabled_web_ui_address", conf: &Settings{App: web("", 1088),
			Config: rules(config.Rule{Name: "a", Disabled: true, Listen: config.Listen{Port: 1088}})}},
		{name: "remote_and_web_ui_address", conf: &Settings{App: web("", 1088),
			Config: rules(config.Rule{Name: "a", Listen: config.Listen{Port: 1088, Way: []bridgeconfig.Node{{LB: []string{"ssh://user@host:22"}}}}})}},
		{name: "different_hosts", conf: &Settings{App: web("::1", 9000), Config: rules(
			config.Rule{Name: "a", Listen: config.Listen{Port: 9000}},
			config.Rule{Name: "b", Listen: config.Listen{Host: "localhost", Port: 9000}})}},
		{name: "ports_the_system_picks", conf: &Settings{Config: rules(config.Rule{Name: "a"})}},
		{name: "languages", conf: &Settings{App: App{Language: "zh"}}},
		{name: "unknown_language", conf: &Settings{App: App{Language: "zh-CN"}}, wantError: `language "zh-CN" is unknown`},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := Validate(test.conf)
			if test.wantError == "" && err != nil {
				t.Fatalf("Validate() = %v, want nil", err)
			}
			if test.wantError != "" && (err == nil || !strings.HasPrefix(err.Error(), test.wantError)) {
				t.Fatalf("Validate() = %v, want %q", err, test.wantError)
			}
		})
	}
}

// The settings of the app and the configuration of the runtime stay side by side at the top of the file, as they were
// before the two were told apart, and each is read whatever the other holds.
func TestSettingsAreOneMapping(t *testing.T) {
	in := "web_ui: {port: 1088}\nlanguage: zh\ntray: false\nrules: [{name: a}]\ndns: {fake_ip: {enabled: true}}\n"
	var got Settings
	if err := yaml.Unmarshal([]byte(in), &got); err != nil {
		t.Fatal(err)
	}
	off := false
	want := Settings{
		App:    App{WebUI: config.Address{Port: 1088}, Language: "zh", Tray: &off},
		Config: config.Config{Rules: []config.Rule{{Name: "a"}}, FakeIP: config.FakeIP{Enabled: true}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("settings = %+v, want %+v", got, want)
	}
	for name, marshal := range map[string]func(any) ([]byte, error){"yaml": yaml.Marshal, "json": json.Marshal} {
		out, err := marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		// JSON is YAML too.
		var top map[string]any
		if err := yaml.Unmarshal(out, &top); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"web_ui", "language", "tray", "rules", "no_proxy", "fake_ip"} {
			if _, ok := top[key]; !ok {
				t.Errorf("%s has no top-level %s: %s", name, key, out)
			}
		}
		if slices.ContainsFunc([]string{"App", "Config", "app", "config", "WebUI"}, func(key string) bool { _, ok := top[key]; return ok }) {
			t.Errorf("%s nests a part: %s", name, out)
		}
	}
}
