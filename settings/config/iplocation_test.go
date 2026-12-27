package config

import (
	"slices"
	"testing"

	bridgeconfig "github.com/wzshiming/bridge/config"
)

func TestResolvedNames(t *testing.T) {
	names := []string{"Proxy.Example.com.", "www.example.com", "-bad.example", "a b"}
	rules := []Rule{{Name: "a", Forward: Forward{Way: []bridgeconfig.Node{{LB: []string{"socks5://proxy.example.com:1080"}}}}}}
	on, off := true, false
	for _, test := range []struct {
		name string
		conf IPLocation
		want []string
	}{
		{"unset means all", IPLocation{}, names[:2]},
		{"all, whatever is set of the proxies", IPLocation{ResolveDomains: &on, ResolveProxyHosts: &off}, names[:2]},
		{"the proxies", IPLocation{ResolveDomains: &off}, names[:1]},
		{"none", IPLocation{ResolveDomains: &off, ResolveProxyHosts: &off}, nil},
	} {
		conf := &Config{Rules: rules, IPLocation: test.conf}
		if got := conf.ResolvedNames(names); !slices.Equal(got, test.want) {
			t.Errorf("%s: ResolvedNames = %q, want %q", test.name, got, test.want)
		}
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
