package web

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/wzshiming/jumpway/app/web/services/geo"
	"github.com/wzshiming/jumpway/geoip"
)

func TestGeoLookup(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodPost, "/apis/geo",
		`{"addresses":["8.8.8.8:53","1.1.1.1","[::1]:80","10.0.0.1","203.0.113.9","dns.google:853","slow.example","nx.example:80","virtual://x"]}`, http.StatusOK)
	var result geo.Result
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("body = %q: %v", response.Body.String(), err)
	}
	google := geoip.Info{Country: "US", ASN: 15169, Org: "Google LLC"}
	want := map[string]geo.Location{
		// An address is named by the domains resolving to it and by reverse DNS.
		"8.8.8.8:53":  {Info: google, Status: geoip.StatusFound, Scope: geoip.ScopePublic, IP: "8.8.8.8", Names: []string{"dns.google"}},
		"1.1.1.1":     {Info: google, Status: geoip.StatusFound, Scope: geoip.ScopePublic, IP: "1.1.1.1", NamesPending: true},
		"[::1]:80":    {Status: geoip.StatusLocal, Scope: geoip.ScopeLoopback, IP: "::1"},
		"10.0.0.1":    {Status: geoip.StatusLocal, Scope: geoip.ScopePrivate, IP: "10.0.0.1"},
		"203.0.113.9": {Status: geoip.StatusFailed, Scope: geoip.ScopePublic, IP: "203.0.113.9", Error: "download: connection reset"},
		// A name is located by its first public address.
		"dns.google:853": {Info: google, Status: geoip.StatusFound, Scope: geoip.ScopePublic, IP: "8.8.8.8", Resolved: []string{"192.168.1.1", "8.8.8.8"}},
		"slow.example":   {Status: geoip.StatusPending},
		"nx.example:80":  {Status: geoip.StatusFailed},
	}
	if !reflect.DeepEqual(result.Locations, want) {
		t.Fatalf("locations = %#v, want %#v", result.Locations, want)
	}
	requestAPI(t, handler, http.MethodPost, "/apis/geo", "null", http.StatusBadRequest)
}

func TestGeoStatus(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/geo/status", "", http.StatusOK)
	var status geoip.DatabaseStatus
	if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if want := (geoip.DatabaseStatus{State: geoip.StateFailed, Error: "download: connection reset"}); status != want {
		t.Fatalf("status = %#v, want %#v", status, want)
	}
}

func TestGeoSources(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/geo/sources", "", http.StatusOK)
	var sources geo.Sources
	if err := json.Unmarshal(response.Body.Bytes(), &sources); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(sources.Country, sources.DefaultCountry) || !slices.Contains(sources.ASN, sources.DefaultASN) || sources.MinUpdateInterval != "1h0m0s" || sources.CacheDir != "/home/me/.jumpway/cache/iplocation" {
		t.Fatalf("sources = %+v", sources)
	}
}
