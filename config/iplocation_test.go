package config

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/geoip"
)

func TestIPLocationSettings(t *testing.T) {
	got, err := IPLocation{UpdateInterval: "48h"}.Settings("/conf")
	if err != nil {
		t.Fatal(err)
	}
	want := geoip.Settings{
		CountrySource:  geoip.DefaultCountrySource,
		ASNSource:      geoip.DefaultASNSource,
		UpdateInterval: 48 * time.Hour,
		CachePath:      filepath.Join("/conf", "cache", "iplocation"),
		// Unset means on.
		ResolveNames:      true,
		ResolveProxyHosts: true,
	}
	if got != want {
		t.Fatalf("Settings = %+v, want %+v", got, want)
	}
	off := false
	got, err = IPLocation{ResolveProxyHosts: &off}.Settings("/conf")
	if err != nil || got.ResolveProxyHosts || !got.ResolveNames {
		t.Fatalf("resolve_proxy_hosts: false gave %+v, %v", got, err)
	}
	got, err = IPLocation{ResolveDomains: &off}.Settings("/conf")
	if err != nil || got.ResolveNames || !got.ResolveProxyHosts {
		t.Fatalf("resolve_domains: false gave %+v, %v", got, err)
	}
}

func TestProxyHosts(t *testing.T) {
	node := func(urls ...string) bridgeconfig.Node { return bridgeconfig.Node{LB: urls} }
	conf := &Config{Rules: []Rule{
		{Name: "a", Forward: Forward{Way: []bridgeconfig.Node{
			node("socks5://Proxy.Example.com:1080", "http://user:pass@backup.example.net:8080"),
			node("ssh://203.0.113.7:22", "ssh://[2001:db8::1]:22"),
			node("cmd:nc %h %p"),
		}}},
		{Name: "b", Listen: Listen{Way: []bridgeconfig.Node{node("ssh://bastion.example.org")}},
			Forward: Forward{Way: []bridgeconfig.Node{node("socks5://proxy.example.com:1081")}}},
	}}
	want := []string{"backup.example.net", "bastion.example.org", "proxy.example.com"}
	if got := conf.ProxyHosts(); !slices.Equal(got, want) {
		t.Fatalf("ProxyHosts = %q, want %q", got, want)
	}
}
