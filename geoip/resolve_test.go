package geoip

import (
	"context"
	"errors"
	"net/netip"
	"testing"
)

func TestResolve(t *testing.T) {
	addr := netip.MustParseAddr("2001:4860:4860::8888")
	f := &fakeDB{country: map[netip.Addr]string{addr: "US"}}
	r := f.resolver()

	country, err := r.Country(context.Background(), addr)
	if err != nil || country != "US" {
		t.Fatalf("Country = %q, %v", country, err)
	}
	// The answer is cached for Lookup.
	if info, status := r.Lookup(addr); status != StatusFound || info.Country != "US" {
		t.Fatalf("Lookup = %+v, %s", info, status)
	}
	if _, err := r.Resolve(context.Background(), addr); err != nil || f.calls != 1 {
		t.Fatalf("Resolve err = %v, database read %d times", err, f.calls)
	}
}

func TestResolveCanceled(t *testing.T) {
	f := &fakeDB{block: make(chan struct{})}
	defer close(f.block)
	r := f.resolver()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.Resolve(ctx, netip.MustParseAddr("8.8.4.4")); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
