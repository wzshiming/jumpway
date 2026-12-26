package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/appapi"
)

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
	// A hop is an object, as the API document says, even with one URL: a bare string would be read back split
	// at "|".
	way, ok := forward["way"].([]any)
	if !ok || len(way) != 1 || !reflect.DeepEqual(way[0], map[string]any{"lb": []any{"socks5://127.0.0.1:1080"}}) {
		t.Fatalf("forward.way = %#v, want one hop of one URL", forward["way"])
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
	request := newRequest(http.MethodPut, "/apis/configs", strings.NewReader(body))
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
			fake.status = appapi.Status{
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
	fake.status = appapi.Status{Address: "127.0.0.1:1088", Running: true}
	otherFake.status = appapi.Status{Address: "127.0.0.1:1089", Error: "not running"}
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
	for candidate, want := range map[http.Handler]appapi.Status{handler: fake.status, otherHandler: otherFake.status} {
		response := requestAPI(t, candidate, http.MethodGet, "/apis/configs/status", "", http.StatusOK)
		var got appapi.Status
		if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("status = %#v, want %#v", got, want)
		}
	}
}
