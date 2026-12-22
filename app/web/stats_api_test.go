package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wzshiming/jumpway/app/web/services/authorization"
	"github.com/wzshiming/jumpway/app/web/services/configs"
	"github.com/wzshiming/jumpway/app/web/services/diagnostics"
	"github.com/wzshiming/jumpway/app/web/services/geo"
	"github.com/wzshiming/jumpway/app/web/services/processes"
	"github.com/wzshiming/jumpway/app/web/services/stats"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/jumpway/sockowner"
)

func TestStatsGet(t *testing.T) {
	handler, _, _, fake := setupConfigAPI(t)
	fake.snapshot = metrics.Snapshot{
		Since: "2026-09-15T12:00:00Z",
		Rules: []metrics.RuleStats{{
			Name: "a",
			Stats: metrics.Stats{
				Up:           10,
				Down:         20,
				PeakRateUp:   4,
				PeakRateDown: 8,
				LastUp:       "2026-09-15T12:00:02.123Z",
				LastDown:     "2026-09-15T12:00:03.456Z",
				Active:       1,
				Total:        3,
				Dials:        2,
				DialFailures: 1,
				LatencyMs:    1.5,
				AvgLatencyMs: 2.5,
			},
			Listen: []metrics.Hop{},
			Forward: []metrics.Hop{{
				Index:       0,
				ParentIndex: -1,
				URLs:        []metrics.URLStats{{URL: "ssh://u:xxxxx@h:22"}},
			}},
			Targets: []metrics.Target{{Address: "example.com:443", Via: "ssh://u:xxxxx@h:22"}},
			Connections: []metrics.Connection{{
				ID: 42, Network: "tcp", Client: "127.0.0.1:12345", Target: "example.com:443", Via: "ssh://u:xxxxx@h:22",
				Process: &sockowner.Process{PID: 4242, Name: "curl"},
				Path:    []metrics.PathHop{{Index: 0, URL: "ssh://u:xxxxx@h:22", Dialed: true}},
				Started: "2026-09-15T12:00:01.123Z",
				Stats: metrics.Stats{
					Up: 3, Down: 5, RateUp: 1, RateDown: 2, PeakRateUp: 3, PeakRateDown: 5,
					LastUp: "2026-09-15T12:00:02.123Z", LastDown: "2026-09-15T12:00:03.456Z",
				},
			}},
		}},
	}
	response := requestAPI(t, handler, http.MethodGet, "/apis/stats", "", http.StatusOK)
	var snapshot map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot["since"] != fake.snapshot.Since {
		t.Fatalf("since = %#v, want %q", snapshot["since"], fake.snapshot.Since)
	}
	rules, ok := snapshot["rules"].([]any)
	if !ok || len(rules) != 1 {
		t.Fatalf("rules = %#v, want one rule", snapshot["rules"])
	}
	rule, ok := rules[0].(map[string]any)
	if !ok || rule["name"] != "a" {
		t.Fatalf("rule = %#v, want rule a", rules[0])
	}
	counters, ok := rule["stats"].(map[string]any)
	if !ok {
		t.Fatalf("stats = %#v, want an object", rule["stats"])
	}
	for key, want := range map[string]float64{
		"up": 10, "down": 20, "active": 1, "total": 3,
		"peak_rate_up": 4, "peak_rate_down": 8,
		"dials": 2, "dial_failures": 1, "latency_ms": 1.5, "avg_latency_ms": 2.5,
	} {
		if counters[key] != want {
			t.Errorf("stats.%s = %#v, want %v", key, counters[key], want)
		}
	}
	for key, want := range map[string]string{"last_up": fake.snapshot.Rules[0].Stats.LastUp, "last_down": fake.snapshot.Rules[0].Stats.LastDown} {
		if counters[key] != want {
			t.Errorf("stats.%s = %#v, want %q", key, counters[key], want)
		}
	}
	listen, ok := rule["listen"].([]any)
	if !ok || listen == nil || len(listen) != 0 {
		t.Fatalf("listen = %#v, want an empty array", rule["listen"])
	}
	forward, ok := rule["forward"].([]any)
	if !ok || len(forward) != 1 {
		t.Fatalf("forward = %#v, want one hop", rule["forward"])
	}
	hop, ok := forward[0].(map[string]any)
	if !ok || hop["index"] != float64(0) || hop["parent_index"] != float64(-1) {
		t.Fatalf("hop = %#v, want index 0 and parent_index -1", forward[0])
	}
	urls, ok := hop["urls"].([]any)
	if !ok || len(urls) != 1 {
		t.Fatalf("urls = %#v, want one URL", hop["urls"])
	}
	url, ok := urls[0].(map[string]any)
	if !ok || url["url"] != "ssh://u:xxxxx@h:22" {
		t.Fatalf("url = %#v, want the redacted SSH URL", urls[0])
	}
	targets, ok := rule["targets"].([]any)
	if !ok || len(targets) != 1 {
		t.Fatalf("targets = %#v, want one target", rule["targets"])
	}
	target, ok := targets[0].(map[string]any)
	if !ok || target["address"] != "example.com:443" || target["via"] != "ssh://u:xxxxx@h:22" {
		t.Fatalf("target = %#v, want example.com:443 via the redacted SSH URL", targets[0])
	}
	connections, ok := rule["connections"].([]any)
	if !ok || len(connections) != 1 {
		t.Fatalf("connections = %#v, want one connection", rule["connections"])
	}
	want := map[string]any{
		"id": float64(42), "network": "tcp", "client": "127.0.0.1:12345", "target": "example.com:443", "via": "ssh://u:xxxxx@h:22",
		"process": map[string]any{"pid": float64(4242), "name": "curl"},
		"path":    []any{map[string]any{"index": float64(0), "url": "ssh://u:xxxxx@h:22", "dialed": true}},
		"started": "2026-09-15T12:00:01.123Z",
		"stats": map[string]any{
			"up": float64(3), "down": float64(5), "rate_up": float64(1), "rate_down": float64(2),
			"peak_rate_up": float64(3), "peak_rate_down": float64(5),
			"active": float64(0), "total": float64(0), "dials": float64(0), "dial_failures": float64(0),
			"latency_ms": float64(0), "avg_latency_ms": float64(0),
			"last_up": "2026-09-15T12:00:02.123Z", "last_down": "2026-09-15T12:00:03.456Z",
		},
	}
	if !reflect.DeepEqual(connections[0], want) {
		t.Fatalf("connection = %#v, want %#v", connections[0], want)
	}
}

func TestStatsSummary(t *testing.T) {
	handler, _, _, fake := setupConfigAPI(t)
	fake.summary = metrics.Summary{
		Since: "2026-09-15T12:00:00Z",
		Rules: []metrics.RuleSummary{
			{Name: "b", Stats: metrics.Stats{Up: 10, Down: 20, Active: 1, LastUp: "2026-09-15T12:00:02.123Z"}},
			{Name: "a"},
		},
	}
	response := requestAPI(t, handler, http.MethodGet, "/apis/stats/summary", "", http.StatusOK)
	if mediaType := mediaTypeOf(t, response); mediaType != "application/json" {
		t.Fatalf("media type = %q, want application/json", mediaType)
	}
	var summary metrics.Summary
	if err := json.Unmarshal(response.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(summary, fake.summary) {
		t.Fatalf("summary = %+v, want %+v", summary, fake.summary)
	}
	var rules struct {
		Rules []map[string]any `json:"rules"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &rules); err != nil {
		t.Fatal(err)
	}
	for _, rule := range rules.Rules {
		for key := range rule {
			if key != "name" && key != "stats" {
				t.Fatalf("summary rule has %q, want only its name and stats: %s", key, response.Body.Bytes())
			}
		}
	}
}

func TestStatsReset(t *testing.T) {
	handler, _, _, fake := setupConfigAPI(t)
	for want := 1; want <= 2; want++ {
		response := requestAPI(t, handler, http.MethodDelete, "/apis/stats", "", http.StatusOK)
		if strings.TrimSpace(response.Body.String()) != "null" {
			t.Fatalf("body = %q, want null", response.Body.String())
		}
		if fake.resets != want {
			t.Fatalf("resets = %d, want %d", fake.resets, want)
		}
	}
}

func TestStatsDisconnect(t *testing.T) {
	for _, test := range []struct {
		name   string
		path   string
		id     uint64
		err    error
		status int
	}{
		{name: "success", path: "42", id: 42, status: http.StatusOK},
		{name: "max uint64", path: "18446744073709551615", id: ^uint64(0), status: http.StatusOK},
		{name: "source error", path: "42", id: 42, err: errors.New("connection 42 not found"), status: http.StatusBadRequest},
		{name: "invalid", path: "invalid", status: http.StatusBadRequest},
		{name: "negative", path: "-1", status: http.StatusBadRequest},
		{name: "overflow", path: "18446744073709551616", status: http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler, _, _, fake := setupConfigAPI(t)
			fake.disconnectErr = test.err
			response := requestAPI(t, handler, http.MethodDelete, "/apis/stats/connections/"+test.path, "", test.status)
			if test.id != 0 {
				if !slices.Equal(fake.disconnected, []uint64{test.id}) {
					t.Fatalf("disconnected = %v, want [%d]", fake.disconnected, test.id)
				}
			} else if len(fake.disconnected) != 0 {
				t.Fatalf("invalid ID reached source: %v", fake.disconnected)
			}
			if test.err != nil && !strings.Contains(response.Body.String(), test.err.Error()) {
				t.Fatalf("body = %q, want %q", response.Body.String(), test.err.Error())
			}
			if test.status == http.StatusOK && strings.TrimSpace(response.Body.String()) != "null" {
				t.Fatalf("body = %q, want null", response.Body.String())
			}
			if fake.resets != 0 {
				t.Fatal("disconnect reset statistics")
			}
		})
	}
}

func TestMetricsEndpoint(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/metrics", "", http.StatusOK)
	if response.Body.String() != "# stub metrics\n" {
		t.Fatalf("body = %q, want stub metrics", response.Body.String())
	}
	if contentType := response.Header().Get("Content-Type"); contentType != "text/plain" {
		t.Fatalf("Content-Type = %q, want text/plain", contentType)
	}
}

func TestStatsCompression(t *testing.T) {
	handler, _, _, fake := setupConfigAPI(t)
	fake.snapshot = metrics.Snapshot{
		Since: "2026-09-15T12:00:00Z",
		Rules: []metrics.RuleStats{{Name: "a", Stats: metrics.Stats{Up: 10, Down: 20}, Listen: []metrics.Hop{}, Forward: []metrics.Hop{}}},
	}
	plain := requestAPI(t, handler, http.MethodGet, "/apis/stats", "", http.StatusOK)
	compressed := requestEncoded(t, handler, http.MethodGet, "/apis/stats", "", "gzip", http.StatusOK)
	if got, want := compressed.Header().Get("Content-Type"), plain.Header().Get("Content-Type"); got != want || mediaTypeOf(t, plain) != "application/json" {
		t.Fatalf("gzip Content-Type = %q, plain = %q; want identical application/json", got, want)
	}
	body := gunzip(t, compressed)
	if !bytes.Equal(body, plain.Body.Bytes()) {
		t.Fatalf("gunzipped body = %s, want %s", body, plain.Body.Bytes())
	}
	var snapshot map[string]any
	if err := json.Unmarshal(body, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot["since"] != fake.snapshot.Since {
		t.Fatalf("since = %#v, want %q", snapshot["since"], fake.snapshot.Since)
	}
	rules, ok := snapshot["rules"].([]any)
	if !ok || len(rules) != 1 {
		t.Fatalf("rules = %#v, want one rule", snapshot["rules"])
	}
	rule, ok := rules[0].(map[string]any)
	if !ok || rule["name"] != "a" {
		t.Fatalf("rule = %#v, want rule a", rules[0])
	}
	if counters, ok := rule["stats"].(map[string]any); !ok || counters["up"] != float64(10) || counters["down"] != float64(20) {
		t.Fatalf("stats = %#v, want up 10 and down 20", rule["stats"])
	}
}

func TestMetricsCompression(t *testing.T) {
	var acceptEncoding string
	exposition := metrics.NewHandler(metrics.NewRegistry())
	metricsHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		acceptEncoding = r.Header.Get("Accept-Encoding")
		exposition.ServeHTTP(w, r)
	})
	store := config.NewStore(t.TempDir())
	handler := NewHandler(configs.NewConfigsService(store, &fakeRuntime{}), stats.NewStatsService(&fakeSource{}), processes.NewProcessesService(&fakeSource{}), geo.NewGeoService(fakeGeo{}), authorization.NewPrivilegedService(store, &fakePrivileged{}), diagnostics.NewDiagnosticsService(&fakeProber{}), metricsHandler)
	response := requestEncoded(t, handler, http.MethodGet, "/metrics", "", "gzip", http.StatusOK)
	// CompressHandler drops Accept-Encoding before delegating, so promhttp only sees it when nothing wraps /metrics.
	if acceptEncoding != "gzip" {
		t.Fatalf("promhttp saw Accept-Encoding = %q, want gzip", acceptEncoding)
	}
	encoding := response.Header().Values("Content-Encoding")
	if len(encoding) > 1 {
		t.Fatalf("Content-Encoding = %q, want at most one value", encoding)
	}
	body := response.Body.Bytes()
	if slices.Equal(encoding, []string{"gzip"}) {
		body = gunzip(t, response)
	}
	if !strings.Contains(string(body), "jumpway_stats_reset_timestamp_seconds") {
		t.Fatalf("body = %.200q, want jumpway_ metrics", body)
	}
}
