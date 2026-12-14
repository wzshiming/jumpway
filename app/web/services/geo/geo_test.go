package geo

import (
	"strings"
	"testing"
)

func TestParseAddr(t *testing.T) {
	for in, want := range map[string]string{
		"1.2.3.4":             "1.2.3.4",
		"1.2.3.4:443":         "1.2.3.4",
		"[2001:db8::1]:443":   "2001:db8::1",
		"[2001:db8::1]":       "2001:db8::1",
		"2001:db8::1":         "2001:db8::1",
		"[::ffff:1.2.3.4]:80": "1.2.3.4",
		" 8.8.8.8 ":           "8.8.8.8",
		"[fe80::1%eth0]:22":   "fe80::1%eth0",
		"example.com:443":     "",
		"example.com":         "",
		"":                    "",
		"virtual://name":      "",
	} {
		addr, ok := ParseAddr(in)
		got := ""
		if ok {
			got = addr.String()
		}
		if got != want {
			t.Errorf("ParseAddr(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLookupLimit(t *testing.T) {
	s := NewGeoService(nil)
	if _, err := s.Lookup(&Query{Addresses: make([]string, maxAddresses+1)}); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Fatalf("err = %v", err)
	}
	if _, err := s.Lookup(nil); err == nil {
		t.Fatal("nil query accepted")
	}
}
