package geoip

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"testing"

	"github.com/wzshiming/iplocation"
	"github.com/wzshiming/iplocation/source/iplocate"
	"github.com/wzshiming/iplocation/source/iptoasn"
	"github.com/wzshiming/iplocation/source/sapics"
)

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
		t.Fatal("readers missing")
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
		country, cerr := countryReader(tc.src)(addr)
		asn, org, aerr := asnReader(tc.src)(addr)
		if country != tc.country || asn != tc.asn || org != tc.org || (cerr != nil) != tc.err || (aerr != nil) != tc.err {
			t.Errorf("%#v: country %q asn %d org %q errors %v %v", tc.src.v, country, asn, org, cerr, aerr)
		}
	}
}

func TestNormalizeCountry(t *testing.T) {
	for in, want := range map[string]string{"us": "US", "None": "", "ZZ": "", "": "", " CN ": "CN"} {
		if got := normalizeCountry(in); got != want {
			t.Errorf("normalizeCountry(%q) = %q, want %q", in, got, want)
		}
	}
}
