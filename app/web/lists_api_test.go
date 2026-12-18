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

// The lists are read and replaced as a whole, by name, and checked as the config is.
func TestLists(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/lists", "", http.StatusOK)
	if got := strings.TrimSpace(response.Body.String()); got != "{}" {
		t.Fatalf("lists of a config without any = %s, want {}", got)
	}

	const body = `{
		"mine": {"entries": ["example.com", "keyword:ads", "10.0.0.0/8"]},
		"gfw": {"url": "https://lists.example/gfwlist.txt", "format": "autoproxy", "update_interval": "12h", "entries": ["extra.example"]},
		"geo": {"file": "./geo.dat", "format": "test_tagged", "options": {"tag": ["cn", "work"]}}
	}`
	requestAPI(t, handler, http.MethodPut, "/apis/configs/lists", body, http.StatusOK)
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	want := map[string]config.List{
		"mine": {Entries: []string{"example.com", "keyword:ads", "10.0.0.0/8"}},
		"gfw":  {URL: "https://lists.example/gfwlist.txt", Format: "autoproxy", UpdateInterval: "12h", Entries: []string{"extra.example"}},
		"geo":  {File: "./geo.dat", Format: "test_tagged", Options: map[string]config.Values{"tag": {"cn", "work"}}},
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
	var got map[string]config.List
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
		"two sources":    {`{"both": {"file": "./a.txt", "url": "https://lists.example/a.txt"}}`, "file and url cannot both be set"},
		"no source":      {`{"none": {}}`, "has none of entries, file and url"},
		"unknown format": {`{"odd": {"url": "https://lists.example/a.txt", "format": "nope"}}`, `format "nope" is not a format`},
		"unknown option": {`{"odd": {"url": "https://lists.example/a.txt", "format": "abp", "options": {"result": "proxy"}}}`, `option "result" is unknown`},
		"bad entry":      {`{"odd": {"entries": ["not a domain!"]}}`, "is no address, CIDR or domain"},
		"bad name":       {`{"Not A Name": {"entries": ["example.com"]}}`, "lists"},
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
	requestAPI(t, handler, http.MethodPut, "/apis/configs/lists", `{}`, http.StatusOK)
	if conf, err = store.Load(); err != nil || conf.Lists != nil {
		t.Fatalf("lists = %#v, %v, want none", conf.Lists, err)
	}
}

// A list a route matches by cannot be dropped: the route would match by nothing.
func TestListsARouteMatchesByStay(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/lists", `{"mine": {"entries": ["example.com"]}, "other": {"entries": ["example.org"]}}`, http.StatusOK)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/rules/a", `{
		"name": "a",
		"listen": {"host": "127.0.0.1", "port": 1087},
		"forward": {"way": [{"lb": ["socks5://127.0.0.1:1080"]}], "routes": [
			{"match": {"port": 443}, "way": ["socks5://127.0.0.2:1080"], "routes": [{"match": {"list": ["mine"]}, "action": "direct"}]}
		]}
	}`, http.StatusOK)
	reloads := fake.reloads
	response := requestAPI(t, handler, http.MethodPut, "/apis/configs/lists", `{"other": {"entries": ["example.org"]}}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `"mine"`) {
		t.Fatalf("body = %q, want it to name the list the route matches by", response.Body.String())
	}
	if fake.reloads != reloads {
		t.Fatal("a refused write reloaded")
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/lists", `{"mine": {"entries": ["example.net"]}}`, http.StatusOK)
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(conf.Lists) != 1 || !slices.Equal(conf.Lists["mine"].Entries, []string{"example.net"}) {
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
		{Name: "gfw", Entries: 4472, Skipped: 1, Updated: updated},
		{Name: "mine", Entries: 3},
		{Name: "slow", Error: "unexpected status 404 Not Found", Loading: true},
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
	for _, name := range []string{"domain", "ip", "geoip", "asn", "list", "protocol", "network", "port", "source"} {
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
	if routing.DefaultFormat != "text" || routing.DefaultUpdateInterval != "24h0m0s" || routing.MinUpdateInterval != "1h0m0s" {
		t.Errorf("routing = %+v, want the default format and the intervals", routing)
	}
	if routing.CacheDir != config.ListCacheDir(store.Dir()) {
		t.Errorf("cache_dir = %q, want %q", routing.CacheDir, config.ListCacheDir(store.Dir()))
	}
}
