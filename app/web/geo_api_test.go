package web

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/wzshiming/bored/client"

	"github.com/wzshiming/jumpway/app/web/services/geo"
)

func TestGeoLookup(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodPost, "/apis/geo",
		`{"addresses":["8.8.8.8:53","8.8.8.8","1.1.1.1","[::1]:80","10.0.0.1","192.168.1.1","9.9.9.9","203.0.113.9","4.4.4.4","dns.google:853","slow.example","nx.example:80","unresolved.example","virtual://x"]}`, http.StatusOK)
	var result geo.Result
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("body = %q: %v", response.Body.String(), err)
	}
	google := geo.Location{Country: "US", ASN: 15169, Org: "Google LLC", Status: geo.StatusFound, Scope: geo.ScopePublic, IP: "8.8.8.8"}
	named, unnamed, resolved := google, google, google
	named.Names = []string{"dns.google"}
	unnamed.IP, unnamed.NamesPending = "1.1.1.1", true
	// A name is located by its first public address.
	resolved.Resolved = []string{"192.168.1.1", "8.8.8.8"}
	want := map[string]geo.Location{
		"8.8.8.8:53":  named,
		"8.8.8.8":     named,
		"1.1.1.1":     unnamed,
		"10.0.0.1":    {Status: geo.StatusLocal, Scope: geo.ScopePrivate, IP: "10.0.0.1", Names: []string{"nas.lan"}},
		"203.0.113.9": {Status: geo.StatusFailed, Scope: geo.ScopePublic, IP: "203.0.113.9", Error: "download: connection reset"},
		// What the runtime does not tell of yet has its scope, and names only where reverse DNS may tell some.
		"[::1]:80":    {Status: geo.StatusLocal, Scope: geo.ScopeLoopback, IP: "::1"},
		"192.168.1.1": {Status: geo.StatusLocal, Scope: geo.ScopePrivate, IP: "192.168.1.1", NamesPending: true},
		"9.9.9.9":     {Status: geo.StatusPending, Scope: geo.ScopePublic, IP: "9.9.9.9", NamesPending: true},
		// What it leaves out it does not locate.
		"4.4.4.4":        {Status: geo.StatusDisabled, IP: "4.4.4.4"},
		"dns.google:853": resolved,
		"slow.example":   {Status: geo.StatusPending},
		"nx.example:80":  {Status: geo.StatusFailed, Error: "no such host"},
	}
	if !reflect.DeepEqual(result.Locations, want) {
		t.Fatalf("locations = %#v, want %#v", result.Locations, want)
	}
	requestAPI(t, handler, http.MethodPost, "/apis/geo", "null", http.StatusBadRequest)
}

func TestGeoStatus(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/geo/status", "", http.StatusOK)
	var status client.GeoIP
	if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if want := (client.GeoIP{State: client.GeoIPFailed, Error: "download: connection reset"}); status != want {
		t.Fatalf("status = %#v, want %#v", status, want)
	}
}

func TestGeoSources(t *testing.T) {
	handler, _, store, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/geo/sources", "", http.StatusOK)
	var sources geo.Sources
	if err := json.Unmarshal(response.Body.Bytes(), &sources); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(sources.Country, sources.DefaultCountry) || !slices.Contains(sources.ASN, sources.DefaultASN) || sources.MinUpdateInterval != "1h0m0s" || sources.CacheDir != filepath.Join(store.Dir(), "cache", "iplocation-downloads") {
		t.Fatalf("sources = %+v", sources)
	}
}
