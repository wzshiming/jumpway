package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/wzshiming/jumpway/engine/api"
)

func TestUpdateMode(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/modes/system-proxy", `{"rule":"a"}`, http.StatusOK)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/modes/tun", `{"rule":""}`, http.StatusOK)
	if want := []string{"system-proxy=a", "tun="}; !reflect.DeepEqual(fake.selected, want) {
		t.Fatalf("selections = %q, want %q", fake.selected, want)
	}
	// The runtime saves what it selects; the service writes nothing itself, nor reloads.
	assertConfigYAML(t, store, testConfigYAML)
	if fake.reloads != 0 {
		t.Fatalf("reloads = %d, want 0", fake.reloads)
	}
	fake.selectErr = errors.New(`mode "tun" cannot run from rule "b"`)
	response := requestAPI(t, handler, http.MethodPut, "/apis/configs/modes/tun", `{"rule":"b"}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `cannot run from rule "b"`) {
		t.Fatalf("refused selection = %q, want the runtime's error", response.Body.String())
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/modes/tun", "null", http.StatusBadRequest)
}

func TestUpdateLanguage(t *testing.T) {
	handler, fake, _, _ := setupConfigAPI(t)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/language", `{"language":"zh"}`, http.StatusOK)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/language", `{"language":""}`, http.StatusOK)
	if want := []string{"language=zh", "language="}; !reflect.DeepEqual(fake.selected, want) {
		t.Fatalf("selections = %q, want %q", fake.selected, want)
	}
	fake.selectErr = errors.New(`language "fr" is unknown`)
	response := requestAPI(t, handler, http.MethodPut, "/apis/configs/language", `{"language":"fr"}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `language "fr" is unknown`) {
		t.Fatalf("refused language = %q, want the runtime's error", response.Body.String())
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/language", "null", http.StatusBadRequest)
}

func TestStatusModesAndLanguage(t *testing.T) {
	handler, fake, _, _ := setupConfigAPI(t)
	fake.status = api.Status{
		Address:  "127.0.0.1:1088",
		Running:  true,
		Language: api.Language{Current: "zh", System: "zh"},
		Modes: api.Modes{
			SystemProxy: api.Mode{Supported: true, Rule: "a", Rules: []string{"a"}},
			TUN:         api.Mode{Supported: true, Rules: []string{"a"}},
			TPROXY:      api.Mode{Rules: []string{}},
		},
		Rules: []api.RuleStatus{},
	}
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/status", "", http.StatusOK)
	var status struct {
		Language map[string]any `json:"language"`
		Modes    map[string]any `json:"modes"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	// A language that follows the system has no setting.
	if want := map[string]any{"current": "zh", "system": "zh"}; !reflect.DeepEqual(status.Language, want) {
		t.Fatalf("language = %#v, want %#v", status.Language, want)
	}
	want := map[string]any{
		"system_proxy": map[string]any{"supported": true, "rule": "a", "rules": []any{"a"}},
		"tun":          map[string]any{"supported": true, "rules": []any{"a"}},
		"tproxy":       map[string]any{"supported": false, "rules": []any{}},
	}
	if !reflect.DeepEqual(status.Modes, want) {
		t.Fatalf("modes = %#v, want %#v", status.Modes, want)
	}
}

func TestUpdateKillSwitch(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/kill-switch", `{"enabled":true}`, http.StatusOK)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/kill-switch", `{"enabled":false}`, http.StatusOK)
	if want := []string{"kill_switch=true", "kill_switch=false"}; !reflect.DeepEqual(fake.selected, want) {
		t.Fatalf("selections = %q, want %q", fake.selected, want)
	}
	// The runtime saves it; the service writes nothing itself.
	assertConfigYAML(t, store, testConfigYAML)
	fake.selectErr = errors.New("the kill switch is not offered here")
	response := requestAPI(t, handler, http.MethodPut, "/apis/configs/kill-switch", `{"enabled":true}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), "not offered here") {
		t.Fatalf("refused kill switch = %q, want the runtime's error", response.Body.String())
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/kill-switch", "null", http.StatusBadRequest)
}

func TestStatusKillSwitch(t *testing.T) {
	handler, fake, _, _ := setupConfigAPI(t)
	fake.status = api.Status{KillSwitch: api.KillSwitch{Supported: true, Enabled: true, Blocking: true}, Rules: []api.RuleStatus{}}
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/status", "", http.StatusOK)
	var status struct {
		KillSwitch map[string]any `json:"kill_switch"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"supported": true, "enabled": true, "blocking": true}; !reflect.DeepEqual(status.KillSwitch, want) {
		t.Fatalf("kill switch = %#v, want %#v", status.KillSwitch, want)
	}
}
