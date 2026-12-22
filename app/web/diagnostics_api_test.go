package web

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/wzshiming/jumpway/app/web/services/diagnostics"
	"github.com/wzshiming/jumpway/engine/api"
)

func TestDiagnosticsVias(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/diagnostics/vias", "", http.StatusOK)
	var vias api.ProbeVias
	if err := json.Unmarshal(response.Body.Bytes(), &vias); err != nil {
		t.Fatal(err)
	}
	if want := (api.ProbeVias{Rules: []string{"office"}, Nodes: []string{"hk"}}); !reflect.DeepEqual(vias, want) {
		t.Fatalf("vias = %#v, want %#v", vias, want)
	}
}

// A way that cannot be dialled fails the probe in its answer, not the request.
func TestDiagnosticsLatencyFailure(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodPost, "/apis/diagnostics/latency", `{"via":{"rule":"office"}}`, http.StatusOK)
	var latency diagnostics.Latency
	if err := json.Unmarshal(response.Body.Bytes(), &latency); err != nil {
		t.Fatal(err)
	}
	if latency.URL != diagnostics.DefaultLatencyURL || latency.Error != "rule office: probes are off in tests" {
		t.Fatalf("latency = %#v", latency)
	}
	requestAPI(t, handler, http.MethodPost, "/apis/diagnostics/latency", `{"url":"ftp://example.com"}`, http.StatusBadRequest)
}

// The probes added for the region, exit, UDP and IPv6 tests answer through the API too.
func TestDiagnosticsMoreRoutes(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	for _, path := range []string{"exits", "ipv6", "udp"} {
		response := requestAPI(t, handler, http.MethodPost, "/apis/diagnostics/"+path, `{"via":{"node":"hk"}}`, http.StatusOK)
		var answer struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil {
			t.Fatal(err)
		}
		if answer.Error != "node hk: probes are off in tests" {
			t.Errorf("%s: error = %q", path, answer.Error)
		}
	}
}
