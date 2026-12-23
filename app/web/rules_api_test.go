package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/settings/config"
)

func TestListRules(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	rules := listRulesAPI(t, handler)
	if len(rules) != 1 || rules[0].Name != "a" || len(rules[0].Forward.Way) != 1 || !slices.Equal(rules[0].Forward.Way[0].LB, []string{"socks5://127.0.0.1:1080"}) {
		t.Fatalf("rules = %#v, want seeded rule a", rules)
	}
}

func TestCreateRule(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	requestAPI(t, handler, http.MethodPost, "/apis/configs/rules", `{"name":"b","listen":{"host":"::1","port":9000,"way":[{"lb":["ssh://user@host:22"]}],"username":"user","password":"secret"},"forward":{"way":[{"lb":["socks5://h:1080"]}]}}`, http.StatusOK)
	rules := listRulesAPI(t, handler)
	if len(rules) != 2 || rules[0].Name != "a" || rules[1].Name != "b" || len(rules[1].Forward.Way) != 1 || !slices.Equal(rules[1].Forward.Way[0].LB, []string{"socks5://h:1080"}) {
		t.Fatalf("rules = %#v, want a and b with the supplied forward.way", rules)
	}
	listen := rules[1].Listen
	if listen.Address() != "[::1]:9000" || !listen.Remote() || !slices.Equal(listen.Way[0].LB, []string{"ssh://user@host:22"}) || listen.Username != "user" || listen.Password != "secret" {
		t.Fatalf("listen = %#v, want the remote listener and credentials", listen)
	}
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(conf.Rules, rules) || conf.WebUI.Port != 1088 || conf.Rules[0].Listen.Port != 1087 {
		t.Fatalf("saved config = %#v, want saved rules with unchanged web UI and rule a", conf)
	}
}

func TestCreatePortForwardRule(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	requestAPI(t, handler, http.MethodPost, "/apis/configs/rules", `{"name":"db","listen":{"port":15432},"forward":{"host":"10.0.0.5","port":5432,"way":[{"lb":["ssh://u@bastion:22"]}]}}`, http.StatusOK)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/rules/db", "", http.StatusOK)
	var rule config.Rule
	if err := json.Unmarshal(response.Body.Bytes(), &rule); err != nil {
		t.Fatal(err)
	}
	if rule.Name != "db" || rule.Listen.Host != "" || rule.Listen.Port != 15432 || rule.Forward.Host != "10.0.0.5" || rule.Forward.Port != 5432 {
		t.Fatalf("rule = %#v, want db forwarding 15432 to 10.0.0.5:5432", rule)
	}
	if len(rule.Forward.Way) != 1 || !slices.Equal(rule.Forward.Way[0].LB, []string{"ssh://u@bastion:22"}) {
		t.Fatalf("forward.way = %#v, want the supplied SSH chain", rule.Forward.Way)
	}
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(conf.Rules) != 2 || !reflect.DeepEqual(conf.Rules[1], rule) || conf.Rules[0].Name != "a" || conf.WebUI.Port != 1088 {
		t.Fatalf("saved config = %#v, want db and unchanged rule a and web UI", conf)
	}
}

func TestCreateVirtualRule(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	requestAPI(t, handler, http.MethodPost, "/apis/configs/rules", `{"name":"entry","listen":{"port":15433},"forward":{"virtual":"x"}}`, http.StatusOK)
	requestAPI(t, handler, http.MethodPost, "/apis/configs/rules", `{"name":"exit","listen":{"virtual":"x"}}`, http.StatusOK)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/rules/entry", "", http.StatusOK)
	if want := `{"name":"entry","listen":{"host":"","port":15433},"forward":{"virtual":"x"}}`; strings.TrimSpace(response.Body.String()) != want {
		t.Fatalf("rule = %s, want %s", response.Body.String(), want)
	}
	if fake.reloads != 2 {
		t.Fatalf("reloads = %d, want 2", fake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(conf.Rules) != 3 || conf.Rules[1].Forward.Virtual != "x" || conf.Rules[2].Listen.Virtual != "x" || !conf.Rules[2].Forward.IsProxy() {
		t.Fatalf("saved config = %#v, want virtual entry and exit rules", conf.Rules)
	}
}

func TestRuleHopWithPipeRoundTrip(t *testing.T) {
	handler, _, store, _ := setupConfigAPI(t)
	const body = `{"name":"piped","listen":{"port":9001},"forward":{"way":[{"lb":["cmd:sh -c 'nc %h %p | tee log'"]}]}}`
	requestAPI(t, handler, http.MethodPost, "/apis/configs/rules", body, http.StatusOK)
	// Read back and written again unchanged, as the overview's switch does: still one URL.
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/rules/piped", "", http.StatusOK)
	if got := strings.TrimSpace(response.Body.String()); got != `{"name":"piped","listen":{"host":"","port":9001},"forward":{"way":[{"lb":["cmd:sh -c 'nc %h %p | tee log'"]}]}}` {
		t.Fatalf("rule = %s", got)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/rules/piped", response.Body.String(), http.StatusOK)
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if way := conf.Rules[1].Forward.Way; len(way) != 1 || !slices.Equal(way[0].LB, []string{"cmd:sh -c 'nc %h %p | tee log'"}) {
		t.Fatalf("saved way = %#v, want the one cmd URL", way)
	}
}

func TestRuleProtocolsRoundTrip(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	const body = `{"name":"multi","listen":{"port":9000,"password":"shared","protocols":[{"type":"http","username":"alice"},{"type":"socks5","username":"bob","password":"bob-secret"},{"type":"ss","cipher":"aes-256-gcm"}]}}`
	requestAPI(t, handler, http.MethodPost, "/apis/configs/rules", body, http.StatusOK)
	want := []config.Protocol{{Type: "http", Username: "alice"}, {Type: "socks5", Username: "bob", Password: "bob-secret"}, {Type: "ss", Cipher: "aes-256-gcm"}}
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/rules/multi", "", http.StatusOK)
	var rule config.Rule
	if err := json.Unmarshal(response.Body.Bytes(), &rule); err != nil {
		t.Fatal(err)
	}
	if rule.Listen.Password != "shared" || !reflect.DeepEqual(rule.Listen.Protocols, want) {
		t.Fatalf("listen = %#v, want shared password and %#v", rule.Listen, want)
	}
	if want := `"protocols":[{"type":"http","username":"alice"},{"type":"socks5","username":"bob","password":"bob-secret"},{"type":"ss","cipher":"aes-256-gcm"}]`; !strings.Contains(response.Body.String(), want) {
		t.Fatalf("rule = %s, want %s", response.Body.String(), want)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(conf.Rules) != 2 || !reflect.DeepEqual(conf.Rules[1], rule) {
		t.Fatalf("saved rule = %#v, want %#v", conf.Rules[1], rule)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/rules/multi", `{"name":"multi","listen":{"port":9000,"protocols":[{"type":"socks4","username":"carol"}]}}`, http.StatusOK)
	response = requestAPI(t, handler, http.MethodGet, "/apis/configs/rules/multi", "", http.StatusOK)
	if want := `{"name":"multi","listen":{"host":"","port":9000,"protocols":[{"type":"socks4","username":"carol"}]},"forward":{}}`; strings.TrimSpace(response.Body.String()) != want {
		t.Fatalf("updated rule = %s, want %s", response.Body.String(), want)
	}
	if fake.reloads != 2 {
		t.Fatalf("reloads = %d, want 2", fake.reloads)
	}
	if rules := listRulesAPI(t, handler); len(rules) != 2 || rules[0].Listen.Protocols != nil {
		t.Fatalf("rules = %#v, want rule a without protocols", rules)
	}
}

func TestRawConfigProtocols(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	const yaml = "rules:\n" +
		"  - name: multi\n" +
		"    listen:\n" +
		"      port: 9000\n" +
		"      username: alice\n" +
		"      password: shared\n" +
		"      protocols:\n" +
		"        - type: http\n" +
		"        - type: ss\n" +
		"          cipher: aes-256-gcm\n" +
		"          password: ss-secret\n"
	data, err := json.Marshal(map[string]string{"yaml": yaml})
	if err != nil {
		t.Fatal(err)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/raw", string(data), http.StatusOK)
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	assertConfigYAML(t, store, yaml)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/rules/multi", "", http.StatusOK)
	var rule config.Rule
	if err := json.Unmarshal(response.Body.Bytes(), &rule); err != nil {
		t.Fatal(err)
	}
	want := []config.Protocol{{Type: "http"}, {Type: "ss", Password: "ss-secret", Cipher: "aes-256-gcm"}}
	if rule.Listen.Username != "alice" || rule.Listen.Password != "shared" || !reflect.DeepEqual(rule.Listen.Protocols, want) {
		t.Fatalf("listen = %#v, want shared credentials and %#v", rule.Listen, want)
	}
	response = requestAPI(t, handler, http.MethodPut, "/apis/configs/raw", `{"yaml":"rules:\n  - name: a\n    listen:\n      protocols:\n        - type: ss\n"}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), "rules[0].listen.protocols[0].cipher is empty") || fake.reloads != 1 {
		t.Fatalf("body = %q, reloads = %d; want cipher error without reload", response.Body.String(), fake.reloads)
	}
	assertConfigYAML(t, store, yaml)
}

func TestCreateFirstRule(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	if err := store.SaveRaw([]byte("web_ui:\n  host: 127.0.0.1\n  port: 1088\n")); err != nil {
		t.Fatal(err)
	}
	if rules := listRulesAPI(t, handler); len(rules) != 0 {
		t.Fatalf("rules = %#v, want empty array", rules)
	}
	requestAPI(t, handler, http.MethodPost, "/apis/configs/rules", `{"name":"b","forward":{"way":[{"lb":["socks5://h:1080"]}]}}`, http.StatusOK)
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(conf.Rules) != 1 || conf.Rules[0].Name != "b" || conf.WebUI.Port != 1088 {
		t.Fatalf("saved config = %#v, want b as the only rule and unchanged web UI", conf)
	}
}

func TestRuleMutationInvalid(t *testing.T) {
	tests := []struct {
		name      string
		method    string
		target    string
		body      string
		wantError string
	}{
		{name: "duplicate", method: http.MethodPost, target: "/rules", body: `{"name":"a"}`, wantError: `rule "a" already exists`},
		{name: "empty_name", method: http.MethodPost, target: "/rules", body: `{}`, wantError: "rule name is empty"},
		{name: "blank_name", method: http.MethodPost, target: "/rules", body: `{"name":"  "}`, wantError: "rule name is empty"},
		{name: "null_create", method: http.MethodPost, target: "/rules", body: `null`, wantError: "rule name is empty"},
		{name: "dot_name", method: http.MethodPost, target: "/rules", body: `{"name":"."}`, wantError: `rule name "." cannot be used in a URL`},
		{name: "dot_dot_name", method: http.MethodPost, target: "/rules", body: `{"name":".."}`, wantError: `rule name ".." cannot be used in a URL`},
		{name: "dot_dot_rename", method: http.MethodPut, target: "/rules/a", body: `{"name":".."}`, wantError: `rule name ".." cannot be used in a URL`},
		{name: "slash_name", method: http.MethodPost, target: "/rules", body: `{"name":"a/b"}`, wantError: `rules[1].name "a/b" must not contain "/"`},
		{name: "empty_create_way", method: http.MethodPost, target: "/rules", body: `{"name":"b","forward":{"way":[{"lb":[]}]}}`, wantError: "rules[1].forward.way[0] has no proxy URL"},
		{name: "invalid_create_way", method: http.MethodPost, target: "/rules", body: `{"name":"b","forward":{"way":[{"lb":["socks5://[::1"]}]}}`, wantError: "rules[1].forward.way[0]: invalid proxy URL"},
		{name: "forward_way_no_scheme", method: http.MethodPost, target: "/rules", body: `{"name":"b","forward":{"way":[{"lb":["x"]}]}}`, wantError: `rules[1].forward.way[0]: "x" is neither a proxy URL`},
		{name: "invalid_listen_way", method: http.MethodPost, target: "/rules", body: `{"name":"b","listen":{"way":[{"lb":["ssh://[::1"]}]}}`, wantError: "rules[1].listen.way[0]: invalid proxy URL"},
		{name: "listen_port", method: http.MethodPost, target: "/rules", body: `{"name":"b","listen":{"port":70000}}`, wantError: "rules[1].listen.port 70000"},
		{name: "forward_port", method: http.MethodPost, target: "/rules", body: `{"name":"db","forward":{"port":70000}}`, wantError: "rules[1].forward.port 70000"},
		{name: "forward_host_without_port", method: http.MethodPost, target: "/rules", body: `{"name":"db","forward":{"host":"10.0.0.5"}}`, wantError: "rules[1].forward.host is set but port is 0"},
		{name: "virtual_listen_with_port", method: http.MethodPost, target: "/rules", body: `{"name":"b","listen":{"virtual":"x","port":1}}`, wantError: "rules[1].listen.virtual must not be combined with port"},
		{name: "virtual_self_loop", method: http.MethodPost, target: "/rules", body: `{"name":"b","listen":{"virtual":"x"},"forward":{"virtual":"x"}}`, wantError: `rules[1].forward.virtual "x" loops back to its own listener`},
		{name: "port_forward_with_username", method: http.MethodPost, target: "/rules", body: `{"name":"db","listen":{"port":15432,"username":"user"},"forward":{"host":"10.0.0.5","port":5432}}`, wantError: "rules[1].listen.username is only used by proxy rules"},
		{name: "password_without_username", method: http.MethodPost, target: "/rules", body: `{"name":"b","listen":{"password":"secret"}}`, wantError: "rules[1].listen.password is set but username is empty"},
		{name: "unknown_protocol", method: http.MethodPost, target: "/rules", body: `{"name":"b","listen":{"protocols":[{"type":"http"},{"type":"quic"}]}}`, wantError: `rules[1].listen.protocols[1].type "quic" is unknown`},
		{name: "protocol_password_without_username", method: http.MethodPut, target: "/rules/a", body: `{"listen":{"protocols":[{"type":"socks5","password":"secret"}]}}`, wantError: "rules[0].listen.protocols[0].password is set but username is empty"},
		{name: "web_ui_collision", method: http.MethodPost, target: "/rules", body: `{"name":"b","listen":{"port":1088}}`, wantError: "rules[1].listen address 127.0.0.1:1088 is already used by web_ui"},
		{name: "rule_collision", method: http.MethodPost, target: "/rules", body: `{"name":"b","listen":{"port":1087}}`, wantError: `rules[1].listen 127.0.0.1:1087 is already used by rules[0]`},
		{name: "unknown_update", method: http.MethodPut, target: "/rules/zzz", body: `{"name":"b"}`, wantError: `rule "zzz" not found`},
		{name: "null_update", method: http.MethodPut, target: "/rules/a", body: `null`, wantError: "rule is nil"},
		{name: "blank_update_name", method: http.MethodPut, target: "/rules/a", body: `{"name":"  "}`, wantError: "rules[0].name is empty"},
		{name: "invalid_update_way", method: http.MethodPut, target: "/rules/a", body: `{"forward":{"way":[{"lb":["/no-scheme"]}]}}`, wantError: `rules[0].forward.way[0]: "/no-scheme" is neither a proxy URL`},
		{name: "unknown_delete", method: http.MethodDelete, target: "/rules/zzz", wantError: `rule "zzz" not found`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler, fake, store, _ := setupConfigAPI(t)
			response := requestAPI(t, handler, test.method, "/apis/configs"+test.target, test.body, http.StatusBadRequest)
			if !strings.Contains(response.Body.String(), test.wantError) {
				t.Fatalf("body = %q, want error containing %q", response.Body.String(), test.wantError)
			}
			if fake.reloads != 0 {
				t.Fatalf("reloads = %d, want 0", fake.reloads)
			}
			assertConfigYAML(t, store, testConfigYAML)
		})
	}
}

func TestGetRule(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/rules/a", "", http.StatusOK)
	var got config.Rule
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Name != "a" || len(got.Forward.Way) != 1 || !slices.Equal(got.Forward.Way[0].LB, []string{"socks5://127.0.0.1:1080"}) {
		t.Fatalf("rule = %#v, want seeded rule a", got)
	}
	if got.Listen.Address() != "127.0.0.1:1087" || got.Disabled {
		t.Fatalf("rule = %#v, want the enabled local listener", got)
	}
	response = requestAPI(t, handler, http.MethodGet, "/apis/configs/rules/zzz", "", http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `rule "zzz" not found`) {
		t.Fatalf("body = %q, want rule not found error", response.Body.String())
	}
}

func TestUpdateRule(t *testing.T) {
	for _, test := range []struct {
		name string
		body string
		want string
	}{
		{name: "replace", body: `{"name":"a","disabled":true,"listen":{"port":9000},"forward":{"way":[{"lb":["socks5://h:1080"]}]}}`, want: "a"},
		{name: "rename", body: `{"name":"a2","disabled":true,"listen":{"port":9000},"forward":{"way":[{"lb":["socks5://h:1080"]}]}}`, want: "a2"},
		{name: "empty_name_keeps_path", body: `{"name":"","disabled":true,"listen":{"port":9000},"forward":{"way":[{"lb":["socks5://h:1080"]}]}}`, want: "a"},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler, fake, store, _ := setupConfigAPI(t)
			requestAPI(t, handler, http.MethodPut, "/apis/configs/rules/a", test.body, http.StatusOK)
			rules := listRulesAPI(t, handler)
			if len(rules) != 1 || rules[0].Name != test.want || len(rules[0].Forward.Way) != 1 || !slices.Equal(rules[0].Forward.Way[0].LB, []string{"socks5://h:1080"}) {
				t.Fatalf("rules = %#v, want %q with replaced forward.way", rules, test.want)
			}
			if !rules[0].Disabled || rules[0].Listen.Address() != "127.0.0.1:9000" {
				t.Fatalf("rule = %#v, want the disabled replacement listener", rules[0])
			}
			if fake.reloads != 1 {
				t.Fatalf("reloads = %d, want 1", fake.reloads)
			}
			conf, err := store.Load()
			if err != nil {
				t.Fatal(err)
			}
			if conf.WebUI.Port != 1088 || !reflect.DeepEqual(conf.Rules, rules) {
				t.Fatalf("saved config = %#v, want replaced rules and unchanged web UI", conf)
			}
			requestAPI(t, handler, http.MethodGet, "/apis/configs/rules/"+test.want, "", http.StatusOK)
			if test.want != "a" {
				requestAPI(t, handler, http.MethodGet, "/apis/configs/rules/a", "", http.StatusBadRequest)
			}
		})
	}
}

// TestRenameRuleCarriesItsReferences checks that a rename also renames the rule where the config names it: the capture's
// rule, which would otherwise stop the TUN or TPROXY entry, the DNS rule, the default download rule and the IP
// location's download rule, which would otherwise refuse the rename.
func TestRenameRuleCarriesItsReferences(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	conf.Rules = append(conf.Rules, config.Rule{Name: "other", Listen: config.Listen{Port: 1089}})
	conf.Capture = config.Capture{Mode: config.CaptureTUN, Rule: "a"}
	conf.DNS.Groups = []config.DNSGroup{{Name: "d", Servers: []string{"1.1.1.1"}, Rule: "a"}}
	conf.IPLocation.DownloadRule = "a"
	conf.Defaults.DownloadRule = "a"
	if err := store.Save(conf); err != nil {
		t.Fatal(err)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/rules/a", `{"name":"b","listen":{"port":1087},"forward":{"way":[{"lb":["socks5://127.0.0.1:1080"]}]}}`, http.StatusOK)
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	conf, err = store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if conf.Capture.Rule != "b" || conf.DNS.Groups[0].Rule != "b" || conf.IPLocation.DownloadRule != "b" || conf.Defaults.DownloadRule != "b" {
		t.Fatalf("capture.rule %q, dns.groups[0].rule %q, ip_location.download_rule %q, defaults.download_rule %q, want each renamed to b", conf.Capture.Rule, conf.DNS.Groups[0].Rule, conf.IPLocation.DownloadRule, conf.Defaults.DownloadRule)
	}

	// Renaming another rule leaves them alone.
	requestAPI(t, handler, http.MethodPut, "/apis/configs/rules/other", `{"name":"other2","listen":{"port":1089}}`, http.StatusOK)
	conf, err = store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if conf.Capture.Rule != "b" || conf.DNS.Groups[0].Rule != "b" || conf.IPLocation.DownloadRule != "b" || conf.Defaults.DownloadRule != "b" {
		t.Fatalf("capture.rule %q, dns.groups[0].rule %q, ip_location.download_rule %q, defaults.download_rule %q, want each still b", conf.Capture.Rule, conf.DNS.Groups[0].Rule, conf.IPLocation.DownloadRule, conf.Defaults.DownloadRule)
	}
}

// The routes of the forward way of a rule are stored with it, with their ways and the routes after them.
func TestRulesKeepTheirRoutes(t *testing.T) {
	handler, _, store, _ := setupConfigAPI(t)
	routes := `[{"match":{"domain":["ads.example","*.ads.example"],"port":443},"action":"reject"},{"match":{"geoip":"private"},"action":"direct"},` +
		`{"match":{"list":"mine"},"way":["socks5://jp.example:1080"],"routes":[{"match":{"protocol":"quic"},"action":"reject"},{"way":[{"lb":["socks5://a.example:1080","socks5://b.example:1080"]}]}]},{}]`
	requestAPI(t, handler, http.MethodPut, "/apis/configs/lists", `[{"name": "mine", "entries": ["example.com"]}]`, http.StatusOK)
	requestAPI(t, handler, http.MethodPost, "/apis/configs/rules", `{"name":"auto","listen":{"port":1089},"forward":{"way":["socks5://gate.example:1080"],"routes":`+routes+`}}`, http.StatusOK)
	hop := func(urls ...string) []bridgeconfig.Node { return []bridgeconfig.Node{{LB: urls}} }
	want := []config.Route{
		{Match: config.Match{Kinds: map[string]config.Values{"domain": {"ads.example", "*.ads.example"}, "port": {"443"}}}, Action: config.RouteReject},
		{Match: config.Match{Kinds: map[string]config.Values{"geoip": {"private"}}}, Action: config.RouteDirect},
		{Match: config.Match{Kinds: map[string]config.Values{"list": {"mine"}}}, Way: hop("socks5://jp.example:1080"), Routes: []config.Route{
			{Match: config.Match{Kinds: map[string]config.Values{"protocol": {"quic"}}}, Action: config.RouteReject},
			{Way: hop("socks5://a.example:1080", "socks5://b.example:1080")},
		}},
		{},
	}
	stored := func() []config.Route {
		t.Helper()
		conf, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		for _, rule := range conf.Rules {
			if rule.Name == "auto" {
				return rule.Forward.Routes
			}
		}
		t.Fatal("no rule auto")
		return nil
	}
	if got := stored(); !reflect.DeepEqual(got, want) {
		t.Fatalf("routes = %+v, want %+v", got, want)
	}
	// Every hop is read back as an object, those of the ways of the routes as those of the way before them.
	body := requestAPI(t, handler, http.MethodGet, "/apis/configs/rules/auto", "", http.StatusOK).Body.String()
	for _, part := range []string{`"way":[{"lb":["socks5://gate.example:1080"]}]`, `"way":[{"lb":["socks5://jp.example:1080"]}]`, `"way":[{"lb":["socks5://a.example:1080","socks5://b.example:1080"]}]`} {
		if !strings.Contains(body, part) {
			t.Fatalf("rule read = %s, want %s in it", body, part)
		}
	}
	var read config.Rule
	if err := json.Unmarshal([]byte(body), &read); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(read.Forward.Routes, want) {
		t.Fatalf("routes read = %+v, want %+v", read.Forward.Routes, want)
	}

	// An action with a way of its own, a kind no one registered, a list the config lacks and a hop without a URL,
	// at any depth, are refused.
	for _, bad := range []string{
		`[{"action":"direct","way":["socks5://jp.example:1080"]}]`,
		`[{"action":"proxy"}]`,
		`[{"match":{"weather":"rain"},"action":"direct"}]`,
		`[{"match":{"list":"missing"},"action":"direct"}]`,
		`[{"routes":[{"routes":[{"match":{"list":"missing"}}]}]}]`,
		`[{"way":[{"lb":[]}]}]`,
	} {
		requestAPI(t, handler, http.MethodPut, "/apis/configs/rules/auto", `{"name":"auto","listen":{"port":1089},"forward":{"routes":`+bad+`}}`, http.StatusBadRequest)
	}
	// A forward to a fixed target has one way.
	requestAPI(t, handler, http.MethodPut, "/apis/configs/rules/auto", `{"name":"auto","listen":{"port":1089},"forward":{"port":22,"routes":[{"action":"direct"}]}}`, http.StatusBadRequest)
	if got := stored(); !reflect.DeepEqual(got, want) {
		t.Fatalf("routes after the refused writes = %+v, want %+v", got, want)
	}
}

func TestRenameRuleConflict(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	conf.Rules = append(conf.Rules, config.Rule{Name: "b"})
	if err := store.Save(conf); err != nil {
		t.Fatal(err)
	}
	before, err := store.LoadRaw()
	if err != nil {
		t.Fatal(err)
	}
	response := requestAPI(t, handler, http.MethodPut, "/apis/configs/rules/a", `{"name":"b"}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `rule "b" already exists`) {
		t.Fatalf("body = %q, want duplicate rule error", response.Body.String())
	}
	if fake.reloads != 0 {
		t.Fatalf("reloads = %d, want 0", fake.reloads)
	}
	assertConfigYAML(t, store, string(before))
}

func TestDeleteRule(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	conf.Rules = append(conf.Rules, config.Rule{Name: "b"})
	if err := store.Save(conf); err != nil {
		t.Fatal(err)
	}
	response := requestAPI(t, handler, http.MethodDelete, "/apis/configs/rules/a", "", http.StatusOK)
	if strings.TrimSpace(response.Body.String()) != "null" {
		t.Fatalf("body = %q, want null", response.Body.String())
	}
	if rules := listRulesAPI(t, handler); len(rules) != 1 || rules[0].Name != "b" {
		t.Fatalf("rules = %#v, want only b", rules)
	}
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	response = requestAPI(t, handler, http.MethodDelete, "/apis/configs/rules/b", "", http.StatusOK)
	if strings.TrimSpace(response.Body.String()) != "null" {
		t.Fatalf("body = %q, want null", response.Body.String())
	}
	if rules := listRulesAPI(t, handler); len(rules) != 0 {
		t.Fatalf("rules = %#v, want empty array", rules)
	}
	response = requestAPI(t, handler, http.MethodGet, "/apis/configs", "", http.StatusOK)
	if err := json.Unmarshal(response.Body.Bytes(), &conf); err != nil {
		t.Fatal(err)
	}
	if len(conf.Rules) != 0 || conf.WebUI.Port != 1088 {
		t.Fatalf("config = %#v, want no rules and unchanged web UI", conf)
	}
	if fake.reloads != 2 {
		t.Fatalf("reloads = %d, want 2", fake.reloads)
	}
	before, err := store.LoadRaw()
	if err != nil {
		t.Fatal(err)
	}
	response = requestAPI(t, handler, http.MethodDelete, "/apis/configs/rules/b", "", http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `rule "b" not found`) || fake.reloads != 2 {
		t.Fatalf("repeated delete = %q, reloads = %d; want not found without reload", response.Body.String(), fake.reloads)
	}
	assertConfigYAML(t, store, string(before))
}

func TestCreateRulesConcurrent(t *testing.T) {
	handler, fake, _, _ := setupConfigAPI(t)
	const count = 20
	responses := make(chan *httptest.ResponseRecorder, count)
	start := make(chan struct{})
	var workers sync.WaitGroup
	for index := 0; index < count; index++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			body := fmt.Sprintf(`{"name":"rule-%d","forward":{"way":[{"lb":["socks5://h:1080"]}]}}`, index)
			request := newRequest(http.MethodPost, "/apis/configs/rules", strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			responses <- response
		}()
	}
	close(start)
	workers.Wait()
	close(responses)
	for response := range responses {
		if response.Code != http.StatusOK {
			t.Fatalf("concurrent POST status = %d, want 200; body = %s", response.Code, response.Body.String())
		}
	}
	rules := listRulesAPI(t, handler)
	if len(rules) != count+1 {
		t.Fatalf("rule count = %d, want %d", len(rules), count+1)
	}
	names := make(map[string]bool, len(rules))
	for _, candidate := range rules {
		names[candidate.Name] = true
	}
	if !names["a"] {
		t.Fatal("seeded rule a was lost")
	}
	for index := 0; index < count; index++ {
		if name := fmt.Sprintf("rule-%d", index); !names[name] {
			t.Errorf("rule %q was lost", name)
		}
	}
	if fake.reloads != count {
		t.Fatalf("reloads = %d, want %d", fake.reloads, count)
	}
}

// TestConfigWritersDoNotUndoEachOther checks that the rule saves and those of the lists, each changing
// the config as it loaded it, take turns: neither saves over what the other saved meanwhile.
func TestConfigWritersDoNotUndoEachOther(t *testing.T) {
	handler, _, store, _ := setupConfigAPI(t)
	const count = 40
	serve := func(method, target, body string) int {
		recorder := httptest.NewRecorder()
		request := newRequest(method, target, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(recorder, request)
		return recorder.Code
	}
	codes := make(chan int, 2*count)
	var writers sync.WaitGroup
	writers.Add(2)
	go func() {
		defer writers.Done()
		for index := range count {
			codes <- serve(http.MethodPost, "/apis/configs/rules", fmt.Sprintf(`{"name":"rule-%d","listen":{"port":%d}}`, index, 20000+index))
		}
	}()
	go func() {
		defer writers.Done()
		for index := range count {
			codes <- serve(http.MethodPut, "/apis/configs/lists", fmt.Sprintf(`[{"name":"mine","entries":["%d.example.com"]}]`, index))
		}
	}()
	writers.Wait()
	close(codes)
	for code := range codes {
		if code != http.StatusOK {
			t.Fatalf("status = %d, want 200", code)
		}
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(conf.Rules) != count+1 {
		t.Fatalf("rules saved = %d, want %d", len(conf.Rules), count+1)
	}
	if want := fmt.Sprintf("%d.example.com", count-1); len(conf.Lists) != 1 || !slices.Contains(conf.Lists[0].Entries, want) {
		t.Fatalf("lists saved = %+v, want the last one, of %s", conf.Lists, want)
	}
}
