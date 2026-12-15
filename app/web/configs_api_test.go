package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
)

func TestWebUICompression(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	response := requestEncoded(t, handler, http.MethodPut, "/apis/configs/web-ui", `{"host":"127.0.0.1","port":70000}`, "gzip", http.StatusBadRequest)
	if mediaType := mediaTypeOf(t, response); mediaType != "text/plain" {
		t.Fatalf("Content-Type = %q, want text/plain", response.Header().Get("Content-Type"))
	}
	if body := gunzip(t, response); !strings.Contains(string(body), "web_ui.port") {
		t.Fatalf("body = %q, want invalid web_ui.port error", body)
	}
	if fake.reloads != 0 {
		t.Fatalf("reloads = %d, want 0", fake.reloads)
	}
	assertConfigYAML(t, store, testConfigYAML)
	response = requestEncoded(t, handler, http.MethodPut, "/apis/configs/web-ui", `{"host":"localhost","port":1098}`, "gzip", http.StatusOK)
	if body := gunzip(t, response); strings.TrimSpace(string(body)) != "null" {
		t.Fatalf("body = %q, want null", body)
	}
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if conf.WebUI.Host != "localhost" || conf.WebUI.Port != 1098 {
		t.Fatalf("saved web_ui = %#v, want localhost:1098", conf.WebUI)
	}
}

func TestGetConfig(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs", "", http.StatusOK)
	var conf map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &conf); err != nil {
		t.Fatal(err)
	}
	address, ok := conf["web_ui"].(map[string]any)
	if !ok || address["host"] != "127.0.0.1" || address["port"] != float64(1088) {
		t.Fatalf("web_ui = %#v, want the default web UI address", conf["web_ui"])
	}
	rules, ok := conf["rules"].([]any)
	if !ok || len(rules) != 1 {
		t.Fatalf("rules = %#v, want one rule", conf["rules"])
	}
	rule, ok := rules[0].(map[string]any)
	if !ok || rule["name"] != "a" {
		t.Fatalf("rule = %#v, want rule a", rules[0])
	}
	listen, ok := rule["listen"].(map[string]any)
	if !ok || listen["host"] != "127.0.0.1" || listen["port"] != float64(1087) {
		t.Fatalf("listen = %#v, want the seeded rule address", rule["listen"])
	}
	forward, ok := rule["forward"].(map[string]any)
	if !ok {
		t.Fatalf("forward = %#v, want an object", rule["forward"])
	}
	way, ok := forward["way"].([]any)
	if !ok || len(way) != 1 || way[0] != "socks5://127.0.0.1:1080" {
		t.Fatalf("forward.way = %#v, want a single string node", forward["way"])
	}
	if _, ok := rule["way"]; ok {
		t.Fatalf("rule contains removed way key: %#v", rule)
	}
	for _, key := range []string{"host", "port"} {
		if _, ok := forward[key]; ok {
			t.Errorf("proxy forward contains %q: %#v", key, forward)
		}
	}
	if _, ok := conf["no_proxy"].(map[string]any); !ok {
		t.Fatalf("no_proxy = %#v, want an object", conf["no_proxy"])
	}
	for _, key := range []string{"current_context", "contexts", "proxy"} {
		if _, ok := conf[key]; ok {
			t.Errorf("config contains removed key %q", key)
		}
	}
}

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
		{name: "slash_name", method: http.MethodPost, target: "/rules", body: `{"name":"a/b"}`, wantError: `rules[1].name "a/b" must not contain "/"`},
		{name: "empty_create_way", method: http.MethodPost, target: "/rules", body: `{"name":"b","forward":{"way":[{"lb":[]}]}}`, wantError: "rules[1].forward.way[0] has no proxy URL"},
		{name: "invalid_create_way", method: http.MethodPost, target: "/rules", body: `{"name":"b","forward":{"way":[{"lb":["socks5://[::1"]}]}}`, wantError: "rules[1].forward.way[0]: invalid proxy URL"},
		{name: "forward_way_no_scheme", method: http.MethodPost, target: "/rules", body: `{"name":"b","forward":{"way":[{"lb":["x"]}]}}`, wantError: `rules[1].forward.way[0]: proxy URL "x" has no scheme`},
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
		{name: "rule_collision", method: http.MethodPost, target: "/rules", body: `{"name":"b","listen":{"port":1087}}`, wantError: `rules[1].listen address 127.0.0.1:1087 is already used by rule "a"`},
		{name: "unknown_update", method: http.MethodPut, target: "/rules/zzz", body: `{"name":"b"}`, wantError: `rule "zzz" not found`},
		{name: "null_update", method: http.MethodPut, target: "/rules/a", body: `null`, wantError: "rule is nil"},
		{name: "blank_update_name", method: http.MethodPut, target: "/rules/a", body: `{"name":"  "}`, wantError: "rules[0].name is empty"},
		{name: "invalid_update_way", method: http.MethodPut, target: "/rules/a", body: `{"forward":{"way":[{"lb":["/no-scheme"]}]}}`, wantError: "rules[0].forward.way[0]: proxy URL"},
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
			request := httptest.NewRequest(http.MethodPost, "/apis/configs/rules", strings.NewReader(body))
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

func TestWebUI(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/web-ui", "", http.StatusOK)
	var address config.Address
	if err := json.Unmarshal(response.Body.Bytes(), &address); err != nil {
		t.Fatal(err)
	}
	if address.Host != "127.0.0.1" || address.Port != 1088 {
		t.Fatalf("web_ui = %#v, want the default web UI address", address)
	}
	response = requestAPI(t, handler, http.MethodPut, "/apis/configs/web-ui", `{"host":"127.0.0.1","port":70000}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), "web_ui.port") {
		t.Fatalf("body = %q, want invalid web_ui.port error", response.Body.String())
	}
	if fake.reloads != 0 {
		t.Fatalf("reloads = %d, want 0", fake.reloads)
	}
	assertConfigYAML(t, store, testConfigYAML)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/web-ui", `{"host":"localhost","port":1098}`, http.StatusOK)
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if conf.WebUI.Host != "localhost" || conf.WebUI.Port != 1098 || len(conf.Rules) != 1 || conf.Rules[0].Name != "a" || conf.Rules[0].Listen.Port != 1087 {
		t.Fatalf("saved config = %#v, want updated web UI address and unchanged rule", conf)
	}
	response = requestAPI(t, handler, http.MethodGet, "/apis/configs/web-ui", "", http.StatusOK)
	if err := json.Unmarshal(response.Body.Bytes(), &address); err != nil {
		t.Fatal(err)
	}
	if address != conf.WebUI {
		t.Fatalf("web_ui = %#v, want saved %#v", address, conf.WebUI)
	}
}

func TestNoProxy(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	const seeded = testConfigYAML + `no_proxy:
  list: [old.example]
  from_env: [NO_PROXY]
  from_file: [./no_proxy.txt]
`
	if err := store.SaveRaw([]byte(seeded)); err != nil {
		t.Fatal(err)
	}
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/no-proxy", "", http.StatusOK)
	var noProxy config.NoProxy
	if err := json.Unmarshal(response.Body.Bytes(), &noProxy); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(noProxy.List, []string{"old.example"}) || !slices.Equal(noProxy.FromEnv, []string{"NO_PROXY"}) || !slices.Equal(noProxy.FromFile, []string{"./no_proxy.txt"}) {
		t.Fatalf("no-proxy = %#v, want seeded bypass lists", noProxy)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/no-proxy", `{"list":["a","b"],"from_env":[],"from_file":[]}`, http.StatusOK)
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(conf.NoProxy.List, []string{"a", "b"}) || len(conf.NoProxy.FromEnv) != 0 || len(conf.NoProxy.FromFile) != 0 {
		t.Fatalf("saved no-proxy = %#v, want replaced bypass lists", conf.NoProxy)
	}
	if len(conf.Rules) != 1 || conf.Rules[0].Name != "a" || conf.Rules[0].Listen.Port != 1087 || conf.WebUI.Port != 1088 {
		t.Fatalf("saved config = %#v, want unchanged rules and web UI", conf)
	}
}

func TestTopLevelSections(t *testing.T) {
	for _, testCase := range []struct {
		key, seed, get, put, invalid, invalidError string
		saved                                      func(config.Config) any
	}{
		{
			key: "dns", seed: "server: 1.1.1.1:53", get: `{"server":"1.1.1.1:53"}`, put: `{"servers":["tls://dns.google","8.8.8.8:53"],"direct":true,"idle":30}`,
			invalid: `{"rule":"a","direct":true}`, invalidError: "dns.rule and dns.direct cannot both be set",
			saved: func(conf config.Config) any { return conf.DNS },
		},
		{
			key: "ip", seed: "disable_ipv6: true", get: `{"disable_ipv6":true}`, put: `{"disable_ipv4":true}`,
			invalid: `{"disable_ipv4":true,"disable_ipv6":true}`, invalidError: "ip.disable_ipv4 and ip.disable_ipv6 cannot both be set",
			saved: func(conf config.Config) any { return conf.IP },
		},
		{
			key: "udp", seed: "nat: symmetric", get: `{"nat":"symmetric"}`, put: `{"mode":"direct","idle":30}`,
			invalid: `{"mode":"auto"}`, invalidError: `udp.mode "auto" is unknown`,
			saved: func(conf config.Config) any { return conf.UDP },
		},
		{
			key: "capture", seed: "mode: tun\n  rule: a", get: `{"mode":"tun","rule":"a"}`, put: `{"mode":"tproxy","rule":"a"}`,
			invalid: `{"mode":"tproxy"}`, invalidError: "capture.rule is empty",
			saved: func(conf config.Config) any { return conf.Capture },
		},
	} {
		t.Run(testCase.key, func(t *testing.T) {
			handler, fake, store, _ := setupConfigAPI(t)
			if err := store.SaveRaw([]byte(testConfigYAML + testCase.key + ":\n  " + testCase.seed + "\n")); err != nil {
				t.Fatal(err)
			}
			path := "/apis/configs/" + testCase.key
			response := requestAPI(t, handler, http.MethodGet, path, "", http.StatusOK)
			if got := strings.TrimSpace(response.Body.String()); got != testCase.get {
				t.Fatalf("GET = %s, want the seeded %s", got, testCase.get)
			}
			requestAPI(t, handler, http.MethodPut, path, testCase.put, http.StatusOK)
			if fake.reloads != 1 {
				t.Fatalf("reloads = %d, want 1", fake.reloads)
			}
			conf, err := store.Load()
			if err != nil {
				t.Fatal(err)
			}
			if saved, err := json.Marshal(testCase.saved(*conf)); err != nil || string(saved) != testCase.put {
				t.Fatalf("saved %s = %s, %v; want the replaced settings %s", testCase.key, saved, err, testCase.put)
			}
			if len(conf.Rules) != 1 || conf.Rules[0].Name != "a" || conf.WebUI.Port != 1088 {
				t.Fatalf("saved config = %#v, want unchanged rules and web UI", conf)
			}
			response = requestAPI(t, handler, http.MethodPut, path, testCase.invalid, http.StatusBadRequest)
			if !strings.Contains(response.Body.String(), testCase.invalidError) || fake.reloads != 1 {
				t.Fatalf("invalid %s = %q with %d reloads, want the validation error and no reload", testCase.key, response.Body.String(), fake.reloads)
			}
			requestAPI(t, handler, http.MethodPut, path, `{}`, http.StatusOK)
			raw, err := store.LoadRaw()
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), testCase.key+":") {
				t.Fatalf("config.yaml after clearing %s = %q, want no %s key", testCase.key, raw, testCase.key)
			}
		})
	}
}

func TestDefaults(t *testing.T) {
	handler, fake, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/defaults", "", http.StatusOK)
	want := `{"udp":{"idle":60},"dns":{"idle":10},"ip":{},"tun":{"name":"jumpway","addresses":["198.18.0.1/30"],"mtu":1500},"tproxy":{"backend":"iptables"}}`
	if got := strings.TrimSpace(response.Body.String()); got != want {
		t.Fatalf("defaults = %s, want %s", got, want)
	}
	if fake.reloads != 0 {
		t.Fatalf("reloads = %d, want 0", fake.reloads)
	}
}

func TestTUNAndTPROXY(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	if err := store.SaveRaw([]byte(testConfigYAML + "tun:\n  mtu: 1400\ntproxy:\n  backend: pf\n")); err != nil {
		t.Fatal(err)
	}
	var tunSettings config.TUN
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/tun", "", http.StatusOK)
	if err := json.Unmarshal(response.Body.Bytes(), &tunSettings); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tunSettings, config.TUN{MTU: 1400}) {
		t.Fatalf("tun = %#v, want the seeded mtu", tunSettings)
	}
	var tproxySettings config.TPROXY
	response = requestAPI(t, handler, http.MethodGet, "/apis/configs/tproxy", "", http.StatusOK)
	if err := json.Unmarshal(response.Body.Bytes(), &tproxySettings); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tproxySettings, config.TPROXY{Backend: config.TPROXYBackendPF}) {
		t.Fatalf("tproxy = %#v, want the seeded backend", tproxySettings)
	}

	requestAPI(t, handler, http.MethodPut, "/apis/configs/tun", `{"name":"utun9","addresses":["10.99.0.1/24"],"rules":["pass->@office","tcp"],"sets":{"office":["10.0.0.0/8"]}}`, http.StatusOK)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/tproxy", `{"rules":["tcp->192.168.1.1","tcp"],"sets":{"office":["10.0.0.0/8"]}}`, http.StatusOK)
	if fake.reloads != 2 {
		t.Fatalf("reloads = %d, want 2", fake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if want := (config.TUN{Name: "utun9", Addresses: []string{"10.99.0.1/24"}, Rules: []string{"pass->@office", "tcp"}, Sets: map[string][]string{"office": {"10.0.0.0/8"}}}); !reflect.DeepEqual(conf.TUN, want) {
		t.Fatalf("saved tun = %#v, want %#v", conf.TUN, want)
	}
	if want := (config.TPROXY{Rules: []string{"tcp->192.168.1.1", "tcp"}, Sets: map[string][]string{"office": {"10.0.0.0/8"}}}); !reflect.DeepEqual(conf.TPROXY, want) {
		t.Fatalf("saved tproxy = %#v, want %#v", conf.TPROXY, want)
	}
	if len(conf.Rules) != 1 || conf.Rules[0].Name != "a" || conf.WebUI.Port != 1088 {
		t.Fatalf("saved config = %#v, want unchanged rules and web UI", conf)
	}

	response = requestAPI(t, handler, http.MethodPut, "/apis/configs/tun", `{"mtu":100}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `tun.mtu 100 is out of range (1280-65535)`) {
		t.Fatalf("invalid tun = %q, want the validation error", response.Body.String())
	}
	response = requestAPI(t, handler, http.MethodPut, "/apis/configs/tproxy", `{"rules":["tcp->@lan"]}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `tproxy.rules[0] "tcp->@lan" names the set "lan", which sets has not`) || fake.reloads != 2 {
		t.Fatalf("invalid tproxy = %q with %d reloads, want the validation error and no reload", response.Body.String(), fake.reloads)
	}

	requestAPI(t, handler, http.MethodPut, "/apis/configs/tun", `{}`, http.StatusOK)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/tproxy", `{}`, http.StatusOK)
	raw, err := store.LoadRaw()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "tun") || strings.Contains(string(raw), "tproxy") {
		t.Fatalf("config.yaml after clearing = %q, want no tun nor tproxy key", raw)
	}
}

func TestIPLocation(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/ip-location", "", http.StatusOK)
	if body := strings.TrimSpace(response.Body.String()); body != "{}" {
		t.Fatalf("default ip-location = %s, want {}", body)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/ip-location",
		`{"country_source":"sapics-dbip-country","asn_source":"iptoasn-ip2asn-asn","update_interval":"12h"}`, http.StatusOK)
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	want := config.IPLocation{CountrySource: "sapics-dbip-country", ASNSource: "iptoasn-ip2asn-asn", UpdateInterval: "12h"}
	if conf.IPLocation != want || len(conf.Rules) != 1 {
		t.Fatalf("saved config = %#v", conf)
	}
	response = requestAPI(t, handler, http.MethodPut, "/apis/configs/ip-location", `{"update_interval":"1m"}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), "shorter than") {
		t.Fatalf("body = %q", response.Body.String())
	}
}

func TestConfigResourceNullBody(t *testing.T) {
	for _, test := range []struct {
		target    string
		wantError string
	}{
		{target: "", wantError: "config is nil"},
		{target: "/web-ui", wantError: "web_ui is nil"},
		{target: "/no-proxy", wantError: "no-proxy is nil"},
		{target: "/ip-location", wantError: "ip-location is nil"},
		{target: "/dns", wantError: "dns is nil"},
		{target: "/ip", wantError: "ip is nil"},
		{target: "/udp", wantError: "udp is nil"},
		{target: "/tun", wantError: "tun is nil"},
		{target: "/tproxy", wantError: "tproxy is nil"},
		{target: "/capture", wantError: "capture is nil"},
	} {
		t.Run(test.target, func(t *testing.T) {
			handler, fake, store, _ := setupConfigAPI(t)
			response := requestAPI(t, handler, http.MethodPut, "/apis/configs"+test.target, `null`, http.StatusBadRequest)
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

func TestUpdateConfig(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		reloadError error
		wantStatus  int
		wantError   string
		wantReloads int
		wantPort    uint32
	}{
		{
			name:       "invalid_port",
			body:       `{"web_ui":{"port":70000}}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "web_ui.port",
			wantPort:   1088,
		},
		{
			name:        "valid",
			wantStatus:  http.StatusOK,
			wantReloads: 1,
			wantPort:    1098,
		},
		{
			name:        "reload_failure_keeps_saved_config",
			reloadError: errors.New("listen tcp: address already in use"),
			wantStatus:  http.StatusBadRequest,
			wantError:   "saved, but listen tcp: address already in use",
			wantReloads: 1,
			wantPort:    1098,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler, fake, store, _ := setupConfigAPI(t)
			fake.err = test.reloadError
			body := test.body
			if body == "" {
				response := requestAPI(t, handler, http.MethodGet, "/apis/configs", "", http.StatusOK)
				var conf map[string]any
				if err := json.Unmarshal(response.Body.Bytes(), &conf); err != nil {
					t.Fatal(err)
				}
				address, ok := conf["web_ui"].(map[string]any)
				if !ok {
					t.Fatalf("web_ui = %#v, want an object", conf["web_ui"])
				}
				address["port"] = test.wantPort
				data, err := json.Marshal(conf)
				if err != nil {
					t.Fatal(err)
				}
				body = string(data)
			}
			response := requestAPI(t, handler, http.MethodPut, "/apis/configs", body, test.wantStatus)
			if test.wantError != "" && !strings.Contains(response.Body.String(), test.wantError) {
				t.Fatalf("body = %q, want error containing %q", response.Body.String(), test.wantError)
			}
			if fake.reloads != test.wantReloads {
				t.Fatalf("reloads = %d, want %d", fake.reloads, test.wantReloads)
			}
			conf, err := store.Load()
			if err != nil {
				t.Fatal(err)
			}
			if conf.WebUI.Port != test.wantPort || len(conf.Rules) != 1 || conf.Rules[0].Name != "a" || len(conf.Rules[0].Forward.Way) != 1 {
				t.Fatalf("saved config = %#v, want web_ui.port %d and unchanged rule", conf, test.wantPort)
			}
			if test.wantReloads == 0 {
				assertConfigYAML(t, store, testConfigYAML)
			}
		})
	}
}

func TestUpdateConfigBodyTooLarge(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	body := `{"web_ui":{"port":1098}}`
	body += strings.Repeat(" ", (2<<20)-len(body))
	request := httptest.NewRequest(http.MethodPut, "/apis/configs", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code < http.StatusBadRequest {
		t.Errorf("status = %d, want >= 400", response.Code)
	}
	if fake.reloads != 0 {
		t.Errorf("reloads = %d, want 0", fake.reloads)
	}
	assertConfigYAML(t, store, testConfigYAML)
}

func TestRawConfig(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/raw", "", http.StatusOK)
	var raw struct {
		YAML string `json:"yaml"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if raw.YAML != testConfigYAML {
		t.Fatalf("yaml = %q, want %q", raw.YAML, testConfigYAML)
	}
	raw.YAML += "# added"
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/raw", string(data), http.StatusOK)
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	assertConfigYAML(t, store, raw.YAML)
}

func TestUpdateRawConfigInvalid(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantError string
	}{
		{name: "malformed_yaml", body: `{"yaml":"rules: [oops"}`, wantError: "yaml:"},
		{name: "blank_yaml", body: `{"yaml":"   "}`, wantError: "config is empty"},
		{name: "null", body: `null`, wantError: "config is empty"},
		{name: "invalid_port", body: `{"yaml":"web_ui:\n  port: 70000\n"}`, wantError: "web_ui.port"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler, fake, store, _ := setupConfigAPI(t)
			response := requestAPI(t, handler, http.MethodPut, "/apis/configs/raw", test.body, http.StatusBadRequest)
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

func TestConfigStatus(t *testing.T) {
	for _, test := range []struct {
		name    string
		err     string
		target  string
		attempt int
		remote  bool
		running bool
	}{
		{name: "running", running: true},
		{name: "retrying", err: "boom", attempt: 2, remote: true},
		{name: "port_forward", target: "10.0.0.5:5432", running: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler, fake, _, _ := setupConfigAPI(t)
			fake.status = api.Status{
				Address: "127.0.0.1:1088",
				Running: true,
				Error:   test.err,
				Rules: []api.RuleStatus{{
					Name:    "a",
					Address: "127.0.0.1:1087",
					Target:  test.target,
					Remote:  test.remote,
					Running: test.running,
					Attempt: test.attempt,
					Error:   test.err,
				}},
			}
			response := requestAPI(t, handler, http.MethodGet, "/apis/configs/status", "", http.StatusOK)
			var status map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil {
				t.Fatal(err)
			}
			if status["address"] != fake.status.Address || status["running"] != fake.status.Running {
				t.Fatalf("status = %#v, want %#v", status, fake.status)
			}
			rules, ok := status["rules"].([]any)
			if !ok || len(rules) != 1 {
				t.Fatalf("rules = %#v, want one rule status", status["rules"])
			}
			rule, ok := rules[0].(map[string]any)
			if !ok || rule["name"] != "a" || rule["address"] != "127.0.0.1:1087" || rule["remote"] != test.remote || rule["running"] != test.running {
				t.Fatalf("rule status = %#v, want %#v", rules[0], fake.status.Rules[0])
			}
			target, present := rule["target"]
			if test.target == "" {
				if present {
					t.Fatalf("rule status contains empty target: %#v", rule)
				}
			} else if target != test.target {
				t.Fatalf("target = %#v, want %q", target, test.target)
			}
			for _, fields := range []map[string]any{status, rule} {
				gotError, present := fields["error"]
				if test.err == "" {
					if present {
						t.Fatalf("status contains error: %#v", fields)
					}
				} else if gotError != test.err {
					t.Fatalf("error = %#v, want %q", gotError, test.err)
				}
			}
			attempt, present := rule["attempt"]
			if test.attempt == 0 {
				if present {
					t.Fatalf("rule status contains zero attempt: %#v", rule)
				}
			} else if attempt != float64(test.attempt) {
				t.Fatalf("attempt = %#v, want %d", attempt, test.attempt)
			}
		})
	}
}

func TestUnknownAPIRoute(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	for _, target := range []string{"/apis/nope", "/apis/configs/current-context", "/apis/configs/contexts", "/apis/configs/proxy"} {
		requestAPI(t, handler, http.MethodGet, target, "", http.StatusNotFound)
	}
}

func TestConfigAPIIsolation(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	otherHandler, otherFake, otherStore, _ := setupConfigAPI(t)
	fake.status = api.Status{Address: "127.0.0.1:1088", Running: true}
	otherFake.status = api.Status{Address: "127.0.0.1:1089", Error: "not running"}
	requestAPI(t, handler, http.MethodPut, "/apis/configs", `{"web_ui":{"port":1098}}`, http.StatusOK)
	if fake.reloads != 1 || otherFake.reloads != 0 {
		t.Fatalf("reloads = %d, %d; want 1, 0", fake.reloads, otherFake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if conf.WebUI.Port != 1098 {
		t.Fatalf("saved web_ui.port = %d, want 1098", conf.WebUI.Port)
	}
	assertConfigYAML(t, otherStore, testConfigYAML)
	for candidate, want := range map[http.Handler]api.Status{handler: fake.status, otherHandler: otherFake.status} {
		response := requestAPI(t, candidate, http.MethodGet, "/apis/configs/status", "", http.StatusOK)
		var got api.Status
		if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("status = %#v, want %#v", got, want)
		}
	}
}

func TestTUNAndTPROXYExplainTheDraftWithoutSavingIt(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	if err := store.SaveRaw([]byte(testConfigYAML)); err != nil {
		t.Fatal(err)
	}
	before, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	response := requestAPI(t, handler, http.MethodPost, "/apis/configs/tun/explain", `{"rules":["pass->@office","tcp"],"sets":{"office":["10.0.0.0/8"]}}`, http.StatusOK)
	if got, want := strings.TrimSpace(response.Body.String()), `{"routes":["0.0.0.0/0"],"process":{"rules":[{"rule":"udp-\u003e53","action":"capture","network":"udp","ports":["53"]}],"sets":[]}}`; got != want {
		t.Fatalf("tun explanation = %s, want %s", got, want)
	}
	response = requestAPI(t, handler, http.MethodPost, "/apis/configs/tproxy/explain", `{"backend":"pf","rules":["tcp"]}`, http.StatusOK)
	if got, want := strings.TrimSpace(response.Body.String()), `{"backend":"pf","sockets":[{"network":"tcp","port":65001,"families":["IPv4"]}],"rules":[{"rule":{"rule":"tcp","action":"capture","network":"tcp"},"networks":["tcp"],"action":"capture","port":65001,"families":["IPv4"]}],"sets":[],"process":[{"families":["IPv4"],"rules":{"rules":[],"sets":[]}}],"families":[{"family":"IPv4","system":[{"command":"pfctl","text":"rdr"}]}]}`; got != want {
		t.Fatalf("tproxy explanation = %s, want %s", got, want)
	}
	want := []any{
		config.TUN{Rules: []string{"pass->@office", "tcp"}, Sets: map[string][]string{"office": {"10.0.0.0/8"}}},
		config.TPROXY{Backend: "pf", Rules: []string{"tcp"}},
	}
	if !reflect.DeepEqual(fake.explained, want) {
		t.Fatalf("explained %#v, want %#v", fake.explained, want)
	}
	// Invalid settings are refused before the runtime is asked, and nothing is saved or reloaded.
	response = requestAPI(t, handler, http.MethodPost, "/apis/configs/tun/explain", `{"rules":["tcp","tcp->443"]}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `tun.rules: rule 2 "tcp->443" is never reached`) {
		t.Fatalf("invalid tun explain = %s", response.Body.String())
	}
	requestAPI(t, handler, http.MethodPost, "/apis/configs/tproxy/explain", `{"backend":"nft"}`, http.StatusBadRequest)
	after, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.explained) != 2 || fake.reloads != 0 || !reflect.DeepEqual(before, after) {
		t.Fatalf("explained %d, reloads %d, config %#v, want nothing more asked, reloaded or saved", len(fake.explained), fake.reloads, after)
	}
}
