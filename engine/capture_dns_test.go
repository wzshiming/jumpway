package engine

import (
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestInterfaceAddrsAreReadOncePerTTL(t *testing.T) {
	now := time.Unix(0, 0)
	listed := []net.Addr{
		&net.IPNet{IP: net.ParseIP("192.0.2.10"), Mask: net.CIDRMask(24, 32)},
		&net.IPNet{IP: net.ParseIP("2001:db8::10"), Mask: net.CIDRMask(64, 128)},
	}
	var reads int
	var readErr error
	addrs := &interfaceAddrs{
		read: func() ([]net.Addr, error) { reads++; return listed, readErr },
		now:  func() time.Time { return now },
		ttl:  5 * time.Second,
	}
	check := func(addr string, want bool, wantReads int) {
		t.Helper()
		if got := addrs.has(netip.MustParseAddr(addr)); got != want || reads != wantReads {
			t.Fatalf("has(%s) = %v after %d reads, want %v after %d", addr, got, reads, want, wantReads)
		}
	}

	check("192.0.2.10", true, 1)
	check("::ffff:192.0.2.10", true, 1)
	check("2001:db8::10", true, 1)
	for range 100 {
		check("192.0.2.11", false, 1)
	}

	// An address the machine gains is seen once the ttl passed.
	listed = append(listed, &net.IPNet{IP: net.ParseIP("192.0.2.11"), Mask: net.CIDRMask(24, 32)})
	now = now.Add(4 * time.Second)
	check("192.0.2.11", false, 1)
	now = now.Add(time.Second)
	check("192.0.2.11", true, 2)

	// A failed read leaves no address until the next one.
	readErr, listed = errors.New("no interfaces"), nil
	now = now.Add(5 * time.Second)
	check("192.0.2.10", false, 3)
	check("192.0.2.10", false, 3)
}

func BenchmarkLocalAddr(b *testing.B) {
	addr := netip.MustParseAddr("192.0.2.53")
	b.ReportAllocs()
	for b.Loop() {
		localAddr(addr)
	}
}
