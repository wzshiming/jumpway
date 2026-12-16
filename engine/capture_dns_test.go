package engine

import (
	"net/netip"
	"testing"
)

func BenchmarkLocalAddr(b *testing.B) {
	addr := netip.MustParseAddr("192.0.2.53")
	b.ReportAllocs()
	for b.Loop() {
		localAddr(addr)
	}
}
