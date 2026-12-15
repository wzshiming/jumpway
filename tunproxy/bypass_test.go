package tunproxy

import (
	"net/netip"
	"slices"
	"testing"
)

func TestBypassPrefixes(test *testing.T) {
	got := BypassPrefixes([]string{"10.0.0.0/8", "192.0.2.7", "2001:db8::/32", "3fff::9", "example.invalid", "10.1.2.3/33", "*"})
	want := []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("192.0.2.7/32"),
		netip.MustParsePrefix("2001:db8::/32"),
		netip.MustParsePrefix("3fff::9/128"),
	}
	if !slices.Equal(got, want) {
		test.Fatalf("BypassPrefixes = %v, want %v", got, want)
	}
	if got := BypassPrefixes(nil); got != nil {
		test.Fatalf("BypassPrefixes(nil) = %v, want nil", got)
	}
}
