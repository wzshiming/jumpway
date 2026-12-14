package geoip

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/wzshiming/iplocation"
	"github.com/wzshiming/iplocation/source/iplocate"
	"github.com/wzshiming/iplocation/source/iptoasn"
	"github.com/wzshiming/iplocation/source/sapics"
)

type fakeDB struct {
	mu    sync.Mutex
	calls int
	err   error
	// asnErr fails the AS database alone.
	asnErr  error
	block   chan struct{}
	country map[netip.Addr]string
}

func (f *fakeDB) resolver() *Resolver {
	r := NewResolver()
	r.set(Settings{CountrySource: "fake"}, f.lookups())
	return r
}

func (f *fakeDB) lookups() *lookups {
	return &lookups{
		country: func(addr netip.Addr) (string, error) {
			if f.block != nil {
				<-f.block
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			f.calls++
			return f.country[addr], f.err
		},
		asn: func(addr netip.Addr) (uint32, string, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if err := errors.Join(f.err, f.asnErr); err != nil {
				return 0, "", err
			}
			if f.country[addr] == "" {
				return 0, "", nil
			}
			return 15169, "Google LLC", nil
		},
	}
}

func waitFor(t *testing.T, r *Resolver, addr netip.Addr, want Status) Info {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		info, status := r.Lookup(addr)
		if status == want {
			return info
		}
		if time.Now().After(deadline) {
			t.Fatalf("Lookup(%s) status = %s, want %s", addr, status, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestLookupQueuesThenAnswers(t *testing.T) {
	addr := netip.MustParseAddr("8.8.8.8")
	f := &fakeDB{block: make(chan struct{}), country: map[netip.Addr]string{addr: "US"}}
	r := f.resolver()

	if _, status := r.Lookup(addr); status != StatusPending {
		t.Fatalf("first Lookup status = %s, want pending", status)
	}
	// Asking again while the lookup is in flight does not queue it twice.
	r.Lookup(addr)
	close(f.block)

	info := waitFor(t, r, addr, StatusFound)
	want := Info{Country: "US", ASN: 15169, Org: "Google LLC"}
	if info != want {
		t.Fatalf("info = %+v, want %+v", info, want)
	}
	r.Lookup(netip.MustParseAddr("::ffff:8.8.8.8"))
	if f.calls != 1 {
		t.Fatalf("database read %d times, want 1", f.calls)
	}
}

func TestLookupLocal(t *testing.T) {
	f := &fakeDB{}
	r := f.resolver()
	if _, status := r.Lookup(netip.MustParseAddr("192.168.0.1")); status != StatusLocal {
		t.Fatalf("status = %s, want local", status)
	}
	if _, err := r.Resolve(context.Background(), netip.MustParseAddr("::1")); !errors.Is(err, ErrLocal) {
		t.Fatalf("Resolve err = %v, want ErrLocal", err)
	}
	if f.calls != 0 {
		t.Fatalf("database read %d times for local addresses", f.calls)
	}
}

func TestLookupFailedIsRetried(t *testing.T) {
	addr := netip.MustParseAddr("1.1.1.1")
	f := &fakeDB{err: errors.New("download failed")}
	r := f.resolver()
	now := time.Now()
	r.now = func() time.Time { return now }

	if db := r.Database(); db.State != StateIdle {
		t.Fatalf("database before a lookup = %#v, want idle", db)
	}
	r.Lookup(addr)
	waitFor(t, r, addr, StatusFailed)
	if db := r.Database(); db.State != StateFailed || db.Error == "" {
		t.Fatalf("database after a failed download = %#v", db)
	}

	f.mu.Lock()
	f.err = nil
	f.country = map[netip.Addr]string{addr: "AU"}
	f.mu.Unlock()
	now = now.Add(failedTTL)
	if _, status := r.Lookup(addr); status != StatusPending {
		t.Fatalf("status after failedTTL = %s, want pending", status)
	}
	if info := waitFor(t, r, addr, StatusFound); info.Country != "AU" {
		t.Fatalf("country = %q, want AU", info.Country)
	}
	if db := r.Database(); db != (DatabaseStatus{State: StateReady}) {
		t.Fatalf("database after a lookup = %#v, want ready", db)
	}
}

// One database failing does not hide what the other knows; the answer is asked again sooner.
func TestLookupPartial(t *testing.T) {
	addr := netip.MustParseAddr("1.1.1.1")
	f := &fakeDB{asnErr: errors.New("asn download failed"), country: map[netip.Addr]string{addr: "AU"}}
	r := f.resolver()
	now := time.Now()
	r.now = func() time.Time { return now }

	if info := waitFor(t, r, addr, StatusFound); info != (Info{Country: "AU"}) {
		t.Fatalf("info = %#v, want the country alone", info)
	}
	if db := r.Database(); db.State != StateFailed || db.Error != "asn download failed" {
		t.Fatalf("database = %#v", db)
	}
	f.mu.Lock()
	f.asnErr = nil
	f.mu.Unlock()
	now = now.Add(failedTTL)
	if info := waitFor(t, r, addr, StatusFound); info.ASN != 15169 {
		t.Fatalf("info after the retry = %#v", info)
	}
}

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

func TestEvict(t *testing.T) {
	r := (&fakeDB{}).resolver()
	now := time.Now()
	r.now = func() time.Time { return now }
	for i := range cacheSize {
		addr := netip.AddrFrom4([4]byte{8, byte(i >> 16), byte(i >> 8), byte(i)})
		r.cache[addr] = entry{status: StatusFound, expires: now.Add(time.Hour)}
	}
	r.resolve(r.lookups, netip.MustParseAddr("9.9.9.9"))
	if n := len(r.cache); n >= cacheSize {
		t.Fatalf("cache holds %d answers after eviction", n)
	}
}

func TestNormalizeCountry(t *testing.T) {
	for in, want := range map[string]string{"us": "US", "None": "", "ZZ": "", "": "", " CN ": "CN"} {
		if got := normalizeCountry(in); got != want {
			t.Errorf("normalizeCountry(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDisabled(t *testing.T) {
	r := NewResolver()
	addr := netip.MustParseAddr("8.8.8.8")
	if _, status := r.Lookup(addr); status != StatusDisabled {
		t.Fatalf("new resolver status = %s, want disabled", status)
	}
	if _, err := r.Resolve(context.Background(), addr); !errors.Is(err, ErrDisabled) {
		t.Fatalf("Resolve err = %v, want ErrDisabled", err)
	}
	if err := r.Configure(Settings{Disabled: true, CachePath: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if _, status := r.Lookup(addr); status != StatusDisabled {
		t.Fatalf("status = %s, want disabled", status)
	}
}

func TestConfigure(t *testing.T) {
	addr := netip.MustParseAddr("8.8.8.8")
	f := &fakeDB{country: map[netip.Addr]string{addr: "US"}}
	r := f.resolver()
	waitFor(t, r, addr, StatusPending)
	waitFor(t, r, addr, StatusFound)

	cache := t.TempDir()
	settings := Settings{UpdateInterval: 24 * time.Hour, CachePath: cache}
	if err := r.Configure(settings); err != nil {
		t.Fatal(err)
	}
	if got := r.Settings(); got != settings {
		t.Fatalf("Settings() = %+v", got)
	}
	l := r.lookups
	// New databases drop the old answers.
	if len(r.cache) != 0 {
		t.Fatalf("cache kept %d answers", len(r.cache))
	}
	// The same settings keep the databases.
	if err := r.Configure(settings); err != nil || r.lookups != l {
		t.Fatalf("Configure with the same settings replaced the databases (err %v)", err)
	}
	// An answer from replaced databases is not cached.
	r.resolve(f.lookups(), addr)
	if len(r.cache) != 0 {
		t.Fatal("answer of replaced databases was cached")
	}
	if err := r.Configure(Settings{CountrySource: "nope", CachePath: cache}); err == nil {
		t.Fatal("unknown source accepted")
	}
	if r.lookups != l {
		t.Fatal("failed Configure replaced the databases")
	}
}

func TestSettingsValidate(t *testing.T) {
	for _, s := range []Settings{
		{},
		{CountrySource: "sapics-dbip-city", ASNSource: "iptoasn-ip2asn-asn", UpdateInterval: time.Hour},
		{CountrySource: "iptoasn-ip2asn-country"},
	} {
		if err := s.Validate(); err != nil {
			t.Errorf("%+v: %v", s, err)
		}
	}
	for _, s := range []Settings{
		{CountrySource: "sapics-origin-asn"},
		{ASNSource: "sapics-geolite2-country"},
		{CountrySource: "sapics-asn-country"},
		{UpdateInterval: time.Minute},
		{UpdateInterval: -time.Hour},
	} {
		if err := s.Validate(); err == nil {
			t.Errorf("%+v accepted", s)
		}
	}
}

func TestSourceLists(t *testing.T) {
	countries, asns := CountrySources(), ASNSources()
	if !slices.Contains(countries, DefaultCountrySource) || !slices.Contains(asns, DefaultASNSource) {
		t.Fatal("defaults are not listed")
	}
	for _, name := range append(countries, asns...) {
		if aliases[name] {
			t.Errorf("alias %s listed", name)
		}
	}
}

func TestOpenUsesCachePath(t *testing.T) {
	cache := t.TempDir()
	l, err := Settings{CachePath: cache}.open()
	if err != nil {
		t.Fatal(err)
	}
	if l.country == nil || l.asn == nil {
		t.Fatal("lookups missing")
	}
	if _, err := (Settings{}).open(); err == nil {
		t.Fatal("open without a cache path succeeded")
	}
}

type fakeSource struct {
	v   any
	err error
}

func (f fakeSource) Lookup(netip.Addr) (any, error) { return f.v, f.err }

func TestRecordModels(t *testing.T) {
	addr := netip.MustParseAddr("8.8.8.8")
	for _, tc := range []struct {
		src     fakeSource
		country string
		asn     uint32
		org     string
		err     bool
	}{
		{src: fakeSource{v: &sapics.City{CountryCode: "de", City: "Berlin"}}, country: "DE"},
		{src: fakeSource{v: &sapics.ASN{AsNumber: "15169", AsOrganization: "Google LLC"}}, asn: 15169, org: "Google LLC"},
		{src: fakeSource{v: &iptoasn.ASN{AsNumber: "0", CountryCode: "None"}}},
		{src: fakeSource{v: &iplocate.ASN{AsNumber: "AS13335", Name: "Cloudflare"}}, asn: 13335, org: "Cloudflare"},
		{src: fakeSource{err: fmt.Errorf("%w: ip", iplocation.ErrNotFound)}},
		{src: fakeSource{err: errors.New("download failed")}, err: true},
	} {
		country, cerr := lookupCountry(tc.src)(addr)
		asn, org, aerr := lookupASN(tc.src)(addr)
		if country != tc.country || asn != tc.asn || org != tc.org || (cerr != nil) != tc.err || (aerr != nil) != tc.err {
			t.Errorf("%#v: country %q asn %d org %q errors %v %v", tc.src.v, country, asn, org, cerr, aerr)
		}
	}
}
