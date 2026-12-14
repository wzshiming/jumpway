package geoip

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"sync"
	"testing"
	"time"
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

func TestValidHost(t *testing.T) {
	for host, want := range map[string]bool{
		"example.com":      true,
		"example.com.":     true,
		"localhost":        true,
		"_srv.example.com": true,
		"a-b.c":            true,
		"":                 false,
		"1.2.3.4":          false,
		"::1":              false,
		"-a.com":           false,
		"a..com":           false,
		"virtual://x":      false,
		"exa mple.com":     false,
	} {
		if got := ValidHost(host); got != want {
			t.Errorf("ValidHost(%q) = %v, want %v", host, got, want)
		}
	}
}

type fakeDNS struct {
	mu      sync.Mutex
	calls   map[string]int
	answers map[string][]netip.Addr
	// ptr answers reverse lookups; an address missing from it fails.
	ptr   map[netip.Addr][]string
	block chan struct{}
}

func (f *fakeDNS) reverse(ctx context.Context, addr netip.Addr) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls["ptr "+addr.String()]++
	names, ok := f.ptr[addr]
	if !ok {
		return nil, errors.New("no PTR record")
	}
	return names, nil
}

func (f *fakeDNS) lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[host]++
	addrs, ok := f.answers[host]
	if !ok {
		return nil, errors.New("no such host")
	}
	return append([]netip.Addr(nil), addrs...), nil
}

func (f *fakeDNS) count(host string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[host]
}

func namesResolver(t *testing.T, dns *fakeDNS) *Resolver {
	t.Helper()
	r := (&fakeDB{}).resolver()
	r.lookupHost = dns.lookup
	r.lookupAddr = dns.reverse
	r.settings.ResolveNames = true
	return r
}

func waitHost(t *testing.T, r *Resolver, host string, want Status) []netip.Addr {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		addrs, status := r.LookupHost(host)
		if status == want {
			return addrs
		}
		if time.Now().After(deadline) {
			t.Fatalf("LookupHost(%s) status = %s, want %s", host, status, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestLookupHost(t *testing.T) {
	dns := &fakeDNS{
		calls:   map[string]int{},
		block:   make(chan struct{}),
		answers: map[string][]netip.Addr{"example.com": {netip.MustParseAddr("::ffff:93.184.215.14"), netip.MustParseAddr("2606:2800:21f:cb07:6820:80da:af6b:8b2c")}},
	}
	r := namesResolver(t, dns)
	if _, status := r.LookupHost("Example.COM."); status != StatusPending {
		t.Fatalf("first status = %s", status)
	}
	r.LookupHost("example.com")
	close(dns.block)
	addrs := waitHost(t, r, "example.com", StatusFound)
	if len(addrs) != 2 || addrs[0] != netip.MustParseAddr("93.184.215.14") {
		t.Fatalf("addrs = %v", addrs)
	}
	if n := dns.count("example.com"); n != 1 {
		t.Fatalf("resolved %d times", n)
	}

	waitHost(t, r, "nx.example", StatusFailed)
	if _, status := r.LookupHost("not a host"); status != StatusDisabled {
		t.Fatalf("invalid host status = %s", status)
	}

	got, err := r.ResolveHost(context.Background(), "example.com")
	if err != nil || len(got) != 2 {
		t.Fatalf("ResolveHost = %v, %v", got, err)
	}
}

func TestLookupHostDisabled(t *testing.T) {
	dns := &fakeDNS{calls: map[string]int{}, answers: map[string][]netip.Addr{"example.com": {netip.MustParseAddr("1.1.1.1")}}}
	r := namesResolver(t, dns)
	waitHost(t, r, "example.com", StatusFound)

	// Turning resolution off keeps the databases and forgets the names.
	l := r.lookups
	settings := r.Settings()
	settings.ResolveNames = false
	if err := r.Configure(settings); err != nil {
		t.Fatal(err)
	}
	if r.lookups != l {
		t.Fatal("toggling name resolution replaced the databases")
	}
	if _, status := r.LookupHost("example.com"); status != StatusDisabled {
		t.Fatalf("status = %s, want disabled", status)
	}
	if _, err := r.ResolveHost(context.Background(), "example.com"); !errors.Is(err, ErrNamesDisabled) {
		t.Fatalf("ResolveHost err = %v", err)
	}
	settings.ResolveNames = true
	r.Configure(settings)
	waitHost(t, r, "example.com", StatusPending)
	waitHost(t, r, "example.com", StatusFound)
	if n := dns.count("example.com"); n != 2 {
		t.Fatalf("resolved %d times, want 2 after the names were forgotten", n)
	}
	if _, status := NewResolver().LookupHost("example.com"); status != StatusDisabled {
		t.Fatalf("disabled resolver status = %s", status)
	}
}

func TestDisabledHidesScope(t *testing.T) {
	if _, status := NewResolver().Lookup(netip.MustParseAddr("127.0.0.1")); status != StatusDisabled {
		t.Fatalf("status = %s, want disabled", status)
	}
}

func TestLookupHostProxyHostsOnly(t *testing.T) {
	dns := &fakeDNS{calls: map[string]int{}, answers: map[string][]netip.Addr{
		"proxy.example.com": {netip.MustParseAddr("203.0.113.7")},
		"example.com":       {netip.MustParseAddr("93.184.215.14")},
	}}
	r := namesResolver(t, dns)
	settings := r.Settings()
	settings.ResolveNames = false
	settings.ResolveProxyHosts = true
	if err := r.Configure(settings); err != nil {
		t.Fatal(err)
	}
	r.SetProxyHosts([]string{"Proxy.Example.com."})
	waitHost(t, r, "proxy.example.com", StatusFound)
	// Other names are not resolved: the DNS query would leave outside the proxies.
	if _, status := r.LookupHost("example.com"); status != StatusDisabled {
		t.Fatalf("target status = %s, want disabled", status)
	}
	if n := dns.count("example.com"); n != 0 {
		t.Fatalf("target resolved %d times", n)
	}
	// A proxy removed from the config is no longer resolved.
	r.SetProxyHosts(nil)
	if _, status := r.LookupHost("proxy.example.com"); status != StatusDisabled {
		t.Fatalf("removed proxy status = %s, want disabled", status)
	}
	if _, err := r.ResolveHost(context.Background(), "proxy.example.com"); !errors.Is(err, ErrNamesDisabled) {
		t.Fatalf("ResolveHost err = %v", err)
	}
	// Turning both off.
	r.SetProxyHosts([]string{"proxy.example.com"})
	settings.ResolveProxyHosts = false
	r.Configure(settings)
	if _, status := r.LookupHost("proxy.example.com"); status != StatusDisabled {
		t.Fatalf("status with proxy resolution off = %s", status)
	}
}

func waitNames(t *testing.T, r *Resolver, addr netip.Addr, want Status) []string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		names, status := r.LookupNames(addr)
		if status == want {
			return names
		}
		if time.Now().After(deadline) {
			t.Fatalf("LookupNames(%s) status = %s, want %s", addr, status, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestLookupNames(t *testing.T) {
	github := netip.MustParseAddr("140.82.113.4")
	dns := &fakeDNS{
		calls: map[string]int{},
		answers: map[string][]netip.Addr{
			"github.com":     {github},
			"api.github.com": {github},
		},
		ptr: map[netip.Addr][]string{
			github:                          {"lb-140-82-113-4-iad.github.com.", "GitHub.com."},
			netip.MustParseAddr("10.0.0.2"): {"nas.lan."},
		},
	}
	r := namesResolver(t, dns)

	// Reverse DNS alone; names are lower-cased without the root dot, and repeats dropped.
	if got := waitNames(t, r, github, StatusFound); !slices.Equal(got, []string{"lb-140-82-113-4-iad.github.com", "github.com"}) {
		t.Fatalf("names = %v", got)
	}
	// Names seen resolving to the address come first, the latest first.
	waitHost(t, r, "github.com", StatusFound)
	waitHost(t, r, "api.github.com", StatusFound)
	if got, _ := r.LookupNames(github); !slices.Equal(got, []string{"api.github.com", "github.com", "lb-140-82-113-4-iad.github.com"}) {
		t.Fatalf("names = %v", got)
	}
	if n := dns.count("ptr 140.82.113.4"); n != 1 {
		t.Fatalf("reverse lookups = %d, want 1", n)
	}

	if got := waitNames(t, r, netip.MustParseAddr("::ffff:10.0.0.2"), StatusFound); !slices.Equal(got, []string{"nas.lan"}) {
		t.Fatalf("LAN names = %v", got)
	}
	// No PTR record answers no names.
	if got := waitNames(t, r, netip.MustParseAddr("8.8.4.4"), StatusFound); len(got) != 0 {
		t.Fatalf("names without a record = %v", got)
	}
	// Loopback and the like are not worth asking about.
	if _, status := r.LookupNames(netip.MustParseAddr("127.0.0.1")); status != StatusDisabled {
		t.Fatalf("loopback status = %s", status)
	}

	settings := r.Settings()
	settings.ResolveNames = false
	if err := r.Configure(settings); err != nil {
		t.Fatal(err)
	}
	if names, status := r.LookupNames(github); status != StatusDisabled || names != nil {
		t.Fatalf("with names off = %v, %s", names, status)
	}
}
