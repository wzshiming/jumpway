package geoip

import (
	"net/netip"
	"testing"
)

func TestScopeOf(t *testing.T) {
	for addr, want := range map[string]Scope{
		"8.8.8.8":              ScopePublic,
		"2001:4860:4860::8888": ScopePublic,
		"127.0.0.1":            ScopeLoopback,
		"127.8.9.10":           ScopeLoopback,
		"::1":                  ScopeLoopback,
		"::ffff:127.0.0.1":     ScopeLoopback,
		"10.1.2.3":             ScopePrivate,
		"172.16.0.1":           ScopePrivate,
		"192.168.1.1":          ScopePrivate,
		"fd00::1":              ScopePrivate,
		"169.254.1.1":          ScopeLinkLocal,
		"fe80::1":              ScopeLinkLocal,
		"100.64.0.1":           ScopeShared,
		"224.0.0.251":          ScopeMulticast,
		"ff02::fb":             ScopeMulticast,
		"0.0.0.0":              ScopeUnspecified,
		"::":                   ScopeUnspecified,
		"255.255.255.255":      ScopeBroadcast,
	} {
		if got := ScopeOf(netip.MustParseAddr(addr)); got != want {
			t.Errorf("ScopeOf(%s) = %q, want %q", addr, got, want)
		}
	}
	if got := ScopeOf(netip.Addr{}); got != "" {
		t.Errorf("ScopeOf(zero) = %q", got)
	}
}
