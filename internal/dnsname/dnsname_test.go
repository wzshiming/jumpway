package dnsname

import (
	"net/netip"
	"testing"
)

func TestReverseAddr(t *testing.T) {
	for name, want := range map[string]string{
		"4.3.2.1.in-addr.arpa":   "1.2.3.4",
		"04.3.2.1.in-addr.arpa":  "",
		"3.2.1.in-addr.arpa":     "",
		"256.3.2.1.in-addr.arpa": "",
		"b.a.9.8.7.6.5.0.4.0.0.0.3.0.0.0.2.0.0.0.1.0.0.0.0.0.0.0.1.2.3.4.ip6.arpa": "4321:0:1:2:3:4:567:89ab",
		"example.com": "",
	} {
		addr, ok := ReverseAddr(name)
		if ok != (want != "") || ok && addr != netip.MustParseAddr(want) {
			t.Errorf("ReverseAddr(%q) = %s, %v, want %q", name, addr, ok, want)
		}
	}
}
