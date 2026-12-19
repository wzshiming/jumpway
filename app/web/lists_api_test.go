package web

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/app/web/services/configs"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/lists"
)

// A format with an option, as one registered later would be: the API carries the options of a list without knowing
// them, and tells the interfaces which a format takes.
func init() {
	lists.RegisterFormat(lists.Format{Name: "test_tagged", Options: []string{"tag"}, New: func(lists.Options) (lists.Decoder, error) {
		return func(io.Reader, *lists.Builder) error { return nil }, nil
	}})
}

// The lists are read and replaced as a whole, in their order, each with its name, and checked as the config is.
func TestLists(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/lists", "", http.StatusOK)
	if got := strings.TrimSpace(response.Body.String()); got != "[]" {
		t.Fatalf("lists of a config without any = %s, want []", got)
	}

	const body = `[
		{"name": "mine", "entries": ["example.com", "keyword:ads", "10.0.0.0/8"]},
		{"name": "gfw", "entries": ["extra.example"], "sources": [{"url": "https://lists.example/gfwlist.txt", "format": "autoproxy", "update_interval": "12h"}, {"file": "./more.txt"}]},
		{"name": "geo", "sources": [{"file": "./geo.dat", "format": "test_tagged", "options": {"tag": ["cn", "work"]}}]}
	]`
	requestAPI(t, handler, http.MethodPut, "/apis/configs/lists", body, http.StatusOK)
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	want := []config.List{
		{Name: "mine", Entries: []string{"example.com", "keyword:ads", "10.0.0.0/8"}},
		{Name: "gfw", Entries: []string{"extra.example"}, Sources: []config.ListSource{{URL: "https://lists.example/gfwlist.txt", Format: "autoproxy", UpdateInterval: "12h"}, {File: "./more.txt"}}},
		{Name: "geo", Sources: []config.ListSource{{File: "./geo.dat", Format: "test_tagged", Options: map[string]config.Values{"tag": {"cn", "work"}}}}},
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(conf.Lists, want) {
		t.Fatalf("saved lists = %#v, want %#v", conf.Lists, want)
	}
	if len(conf.Rules) != 1 || conf.Rules[0].Name != "a" {
		t.Fatalf("rules = %#v, want them as they were", conf.Rules)
	}
	response = requestAPI(t, handler, http.MethodGet, "/apis/configs/lists", "", http.StatusOK)
	var got []config.List
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("lists = %#v, want %#v", got, want)
	}

	// What the config refuses is not saved.
	saved, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct{ body, want string }{
		"two sources":    {`[{"name": "both", "sources": [{"file": "./a.txt", "url": "https://lists.example/a.txt"}]}]`, "file and url cannot both be set"},
		"no source":      {`[{"name": "none"}]`, "has neither entries nor sources"},
		"unknown format": {`[{"name": "odd", "sources": [{"url": "https://lists.example/a.txt", "format": "nope"}]}]`, `format "nope" is not a format`},
		"unknown option": {`[{"name": "odd", "sources": [{"url": "https://lists.example/a.txt", "format": "abp", "options": {"result": "proxy"}}]}]`, `option "result" is unknown`},
		"bad entry":      {`[{"name": "odd", "entries": ["not a domain!"]}]`, "is no address, CIDR or domain"},
		"bad name":       {`[{"name": "Not A Name", "entries": ["example.com"]}]`, "lists[0].name"},
		"no name":        {`[{"entries": ["example.com"]}]`, "lists[0].name"},
		"same name":      {`[{"name": "odd", "entries": ["a.example"]}, {"name": "odd", "entries": ["b.example"]}]`, `lists[1].name: duplicate list name "odd"`},
		"null":           {`null`, "lists is nil"},
	} {
		response := requestAPI(t, handler, http.MethodPut, "/apis/configs/lists", test.body, http.StatusBadRequest)
		if !strings.Contains(response.Body.String(), test.want) {
			t.Errorf("%s: body = %q, want it to hold %q", name, response.Body.String(), test.want)
		}
	}
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1: a refused write reloaded", fake.reloads)
	}
	assertConfigYAML(t, store, string(saved))

	// None left takes the key out of the config.
	requestAPI(t, handler, http.MethodPut, "/apis/configs/lists", `[]`, http.StatusOK)
	if conf, err = store.Load(); err != nil || conf.Lists != nil {
		t.Fatalf("lists = %#v, %v, want none", conf.Lists, err)
	}
}

// A list a route matches by cannot be dropped: the route would match by nothing.
func TestListsARouteMatchesByStay(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/lists", `[{"name": "mine", "entries": ["example.com"]}, {"name": "other", "entries": ["example.org"]}]`, http.StatusOK)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/rules/a", `{
		"name": "a",
		"listen": {"host": "127.0.0.1", "port": 1087},
		"forward": {"way": [{"lb": ["socks5://127.0.0.1:1080"]}], "routes": [
			{"match": {"port": 443}, "way": ["socks5://127.0.0.2:1080"], "routes": [{"match": {"list": ["mine"]}, "action": "direct"}]}
		]}
	}`, http.StatusOK)
	reloads := fake.reloads
	response := requestAPI(t, handler, http.MethodPut, "/apis/configs/lists", `[{"name": "other", "entries": ["example.org"]}]`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `"mine"`) {
		t.Fatalf("body = %q, want it to name the list the route matches by", response.Body.String())
	}
	if fake.reloads != reloads {
		t.Fatal("a refused write reloaded")
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/lists", `[{"name": "mine", "entries": ["example.net"]}]`, http.StatusOK)
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(conf.Lists) != 1 || conf.Lists[0].Name != "mine" || !slices.Equal(conf.Lists[0].Entries, []string{"example.net"}) {
		t.Fatalf("lists = %#v, want the one the route matches by, changed", conf.Lists)
	}
}

// The state of the lists is the runtime's, and so is loading one again.
func TestListStatusAndRefresh(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/lists/status", "", http.StatusOK)
	if got := strings.TrimSpace(response.Body.String()); got != "[]" {
		t.Fatalf("status without lists = %s, want []", got)
	}
	updated := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)
	fake.lists = []lists.Status{
		{Name: "gfw", Entries: 4473, Sources: []lists.SourceStatus{{Entries: 4472, Ignored: 3, Skipped: 1, Format: "autoproxy", Updated: updated}}},
		{Name: "mine", Entries: 3},
		{Name: "slow", Sources: []lists.SourceStatus{{Error: "unexpected status 404 Not Found", Loading: true}}},
	}
	response = requestAPI(t, handler, http.MethodGet, "/apis/configs/lists/status", "", http.StatusOK)
	var got []lists.Status
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, fake.lists) {
		t.Fatalf("status = %#v, want %#v", got, fake.lists)
	}
	// A list that was never read says so by having no time at all.
	if body := response.Body.String(); strings.Count(body, `"updated"`) != 1 {
		t.Fatalf("body = %s, want the time of the one list that was read", body)
	}

	requestAPI(t, handler, http.MethodPost, "/apis/configs/lists/gfw/refresh", "", http.StatusOK)
	if !slices.Equal(fake.refreshed, []string{"gfw"}) {
		t.Fatalf("refreshed = %v, want gfw", fake.refreshed)
	}
	response = requestAPI(t, handler, http.MethodPost, "/apis/configs/lists/unknown/refresh", "", http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `list "unknown" not found`) {
		t.Fatalf("body = %q, want the list not found", response.Body.String())
	}
	if fake.reloads != 0 {
		t.Fatalf("reloads = %d, want 0: reading the state changes nothing", fake.reloads)
	}
	assertConfigYAML(t, store, testConfigYAML)
}

// What the routes and the lists can be made of is what the packages have registered.
func TestRouting(t *testing.T) {
	handler, _, store, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/routing", "", http.StatusOK)
	var routing configs.Routing
	if err := json.Unmarshal(response.Body.Bytes(), &routing); err != nil {
		t.Fatal(err)
	}
	kinds := map[string]configs.RouteKind{}
	for _, kind := range routing.Kinds {
		kinds[kind.Name] = kind
	}
	for _, name := range []string{"domain", "ip", "geoip", "asn", "list", "protocol", "network", "port", "source", "process"} {
		if _, ok := kinds[name]; !ok {
			t.Errorf("kinds = %v, want %s among them", routing.Kinds, name)
		}
	}
	if !slices.Equal(kinds["network"].Values, []string{"tcp", "udp"}) || !slices.Contains(kinds["protocol"].Values, "tls") || kinds["domain"].Values != nil {
		t.Errorf("kinds = %+v, want the values of network and protocol, and none of domain", routing.Kinds)
	}
	// The countries are chosen, not written: every code of ISO 3166-1, and the addresses of no country.
	if countries := kinds["geoip"].Values; len(countries) != 250 || countries[0] != "private" || !slices.Contains(countries, "cn") || !slices.Contains(countries, "zw") {
		t.Errorf("the values of geoip = %v, want private and the 249 country codes", countries)
	}
	if !kinds["protocol"].Sniffs || !kinds["domain"].Sniffs || kinds["port"].Sniffs {
		t.Errorf("kinds = %+v, want protocol and domain to sniff, not port", routing.Kinds)
	}
	if !slices.Equal(routing.Actions, []string{"direct", "reject"}) {
		t.Errorf("actions = %v", routing.Actions)
	}
	formats := map[string][]string{}
	for _, format := range routing.Formats {
		formats[format.Name] = format.Options
	}
	for _, name := range []string{"text", "abp", "autoproxy"} {
		if _, ok := formats[name]; !ok {
			t.Errorf("formats = %v, want %s among them", routing.Formats, name)
		}
	}
	if !slices.Equal(formats["test_tagged"], []string{"tag"}) || formats["text"] != nil || formats["abp"] != nil || formats["autoproxy"] != nil {
		t.Errorf("formats = %+v, want the option of the format that takes one, and none of the others", routing.Formats)
	}
	// Auto-detection takes the options of every format, which the forms offer for a source that names none.
	for _, option := range []string{"tag", "behavior", "code"} {
		if !slices.Contains(formats["auto"], option) {
			t.Errorf("auto takes %v, want %s among them", formats["auto"], option)
		}
	}
	if routing.DefaultFormat != "auto" || routing.DefaultUpdateInterval != "24h0m0s" || routing.MinUpdateInterval != "1h0m0s" {
		t.Errorf("routing = %+v, want the default format and the intervals", routing)
	}
	if routing.CacheDir != config.ListCacheDir(store.Dir()) {
		t.Errorf("cache_dir = %q, want %q", routing.CacheDir, config.ListCacheDir(store.Dir()))
	}
}

// TestTraceRouteAPI checks that the routes given, saved or not, and the address are handed to the runtime, whose
// answer and whose refusal are passed on, and that nothing is saved or reloaded.
func TestTraceRouteAPI(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodPost, "/apis/configs/routes/trace", `{"routes":[{"match":{"not":{"geoip":"cn"}},"action":"direct"},{"action":"reject"}],"address":"example.org","network":"udp"}`, http.StatusOK)
	if body := strings.TrimSpace(response.Body.String()); body != `{"path":[1],"network":"udp","domain":"example.org","port":443}` {
		t.Fatalf("body = %s, want the trace of the runtime", body)
	}
	response = requestAPI(t, handler, http.MethodPost, "/apis/configs/routes/trace", `{"routes":[]}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), "address is empty") {
		t.Fatalf("body = %q, want the refusal of the runtime", response.Body.String())
	}
	if fake.reloads != 0 {
		t.Fatalf("reloads = %d, want 0: a trace changes nothing", fake.reloads)
	}
	assertConfigYAML(t, store, testConfigYAML)
}
