package config

import (
	"net/netip"
	"slices"
	"testing"

	"github.com/wzshiming/netflow/rule"
)

// TestValidateFakeIP covers the fake_ip settings of dns.
func TestValidateFakeIP(t *testing.T) {
	runValidateCases(t, []validateCase{
		{name: "fake_ip_default", conf: &Config{DNS: DNS{FakeIP: FakeIP{Enabled: true}}}},
		{name: "fake_ip_off_keeps_its_settings", conf: &Config{DNS: DNS{FakeIP: FakeIP{Ranges: []string{"10.10.0.0/16"}, Filter: []string{"*.corp"}}}}},
		{name: "fake_ip_ranges_and_filter", conf: &Config{DNS: DNS{FakeIP: FakeIP{Enabled: true, Ranges: []string{"fd00:1::/64", "10.10.0.0/30"}, Filter: []string{"example.com", "*.example.com", "time.*.com", "*"}}}}},
		{name: "fake_ip_with_servers", conf: &Config{DNS: DNS{Servers: []string{"tls://dns.google"}, FakeIP: FakeIP{Enabled: true}}}},
		{
			name:      "fake_ip_range_not_a_network",
			conf:      &Config{DNS: DNS{FakeIP: FakeIP{Ranges: []string{"198.19.0.0"}}}},
			wantError: `dns.fake_ip.ranges[0] "198.19.0.0" must be a network, as 198.19.0.0/16`,
		},
		{
			name:      "fake_ip_range_with_address_bits",
			conf:      &Config{DNS: DNS{FakeIP: FakeIP{Ranges: []string{"198.19.0.1/16"}}}},
			wantError: `dns.fake_ip.ranges[0] "198.19.0.1/16" must be a network, as 198.19.0.0/16, without the bits of an address`,
		},
		{
			name:      "fake_ip_range_mapped",
			conf:      &Config{DNS: DNS{FakeIP: FakeIP{Ranges: []string{"::ffff:198.19.0.0/112"}}}},
			wantError: `dns.fake_ip.ranges[0] "::ffff:198.19.0.0/112" must be a network, as 198.19.0.0/16`,
		},
		{
			name:      "fake_ip_two_ranges_of_a_family",
			conf:      &Config{DNS: DNS{FakeIP: FakeIP{Ranges: []string{"198.19.0.0/16", "fd00:1::/64", "10.0.0.0/8"}}}},
			wantError: `dns.fake_ip.ranges[2] "10.0.0.0/8" is the second range of its family, one per family is allowed`,
		},
		{
			name:      "fake_ip_range_too_small",
			conf:      &Config{DNS: DNS{FakeIP: FakeIP{Ranges: []string{"fd00:1::/127"}}}},
			wantError: `dns.fake_ip.ranges[0] "fd00:1::/127" holds too few addresses, an IPv4 range must be /30 or wider and an IPv6 one /126 or wider`,
		},
		{
			name:      "fake_ip_range_unrouted",
			conf:      &Config{DNS: DNS{FakeIP: FakeIP{Ranges: []string{"169.254.0.0/16"}}}},
			wantError: `dns.fake_ip.ranges[0] "169.254.0.0/16" overlaps 169.254.0.0/16, whose addresses no route takes to the capture`,
		},
		{
			name:      "fake_ip_range_over_the_tun",
			conf:      &Config{DNS: DNS{FakeIP: FakeIP{Enabled: true, Ranges: []string{"198.18.0.0/15"}}}},
			wantError: `dns.fake_ip.ranges 198.18.0.0/15 overlaps the subnet of the TUN address 198.18.0.1/30: the TUN would keep its addresses for itself`,
		},
		{
			name:      "fake_ip_default_range_over_the_tun",
			conf:      &Config{TUN: TUN{Addresses: []string{"198.19.0.1/24"}}, DNS: DNS{FakeIP: FakeIP{Enabled: true}}},
			wantError: `the default range 198.19.0.0/16 of dns.fake_ip.ranges overlaps the subnet of the TUN address 198.19.0.1/24: the TUN would keep its addresses for itself`,
		},
		// Off, the ranges are not used, so they may overlap the TUN's subnet.
		{name: "fake_ip_off_over_the_tun", conf: &Config{DNS: DNS{FakeIP: FakeIP{Ranges: []string{"198.18.0.0/15"}}}}},
		{
			name:      "fake_ip_filter_invalid",
			conf:      &Config{DNS: DNS{FakeIP: FakeIP{Filter: []string{"example.com", "Example.org"}}}},
			wantError: `dns.fake_ip.filter[1] "Example.org": ` + rule.CheckDomain("Example.org").Error(),
		},
	})
}

func TestFakeIPRanges(t *testing.T) {
	if ranges := (FakeIP{Ranges: []string{"10.0.0.0/8"}}).FakeIPRanges(); ranges != nil {
		t.Errorf("FakeIPRanges off = %v, want none", ranges)
	}
	want := []netip.Prefix{netip.MustParsePrefix("198.19.0.0/16"), netip.MustParsePrefix("fd00:6a77:7761:1::/64")}
	if ranges := (FakeIP{Enabled: true}).FakeIPRanges(); !slices.Equal(ranges, want) {
		t.Errorf("FakeIPRanges default = %v, want %v", ranges, want)
	}
	want = []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	if ranges := (FakeIP{Enabled: true, Ranges: []string{"10.0.0.0/8"}}).FakeIPRanges(); !slices.Equal(ranges, want) {
		t.Errorf("FakeIPRanges = %v, want %v", ranges, want)
	}
}

func TestFakeIPFilter(t *testing.T) {
	noProxy := []string{"localhost", ".corp.example", "*.svc.example", "Intranet.Example:8080", "10.0.0.0/8", "192.168.1.1", "[::1]:22", "*", "bad domain"}
	got := FakeIP{Filter: []string{"only.example"}}.FakeIPFilter(noProxy, []string{"proxy.example"})
	want := []string{"*.corp.example", "*.intranet.example", "*.localhost", "*.svc.example", "intranet.example", "localhost", "only.example", "proxy.example"}
	if !slices.Equal(got, want) {
		t.Errorf("FakeIPFilter = %q, want %q", got, want)
	}
	if got := (FakeIP{}).FakeIPFilter(nil, nil); !slices.Equal(got, slices.Sorted(slices.Values(DefaultFakeIPFilter))) {
		t.Errorf("FakeIPFilter of the defaults = %q, want %q", got, DefaultFakeIPFilter)
	}
	for _, domain := range DefaultFakeIPFilter {
		if err := rule.CheckDomain(domain); err != nil {
			t.Errorf("DefaultFakeIPFilter %q: %v", domain, err)
		}
	}
}

func TestWithFakeIP(t *testing.T) {
	ranges := []netip.Prefix{netip.MustParsePrefix("198.19.0.0/16"), netip.MustParsePrefix("fd00:1::/64")}
	const fakeRule = "->198.19.0.0/16,fd00:1::/64"
	if tun := (TUN{MTU: 1400}).WithFakeIP(ranges); !slices.Equal(tun.Rules, append([]string{fakeRule}, DefaultTUNRules...)) || tun.MTU != 1400 {
		t.Errorf("TUN.WithFakeIP = %+v, want the fake rule before the default rules", tun)
	}
	if tproxy := (TPROXY{Rules: []string{"tcp"}}).WithFakeIP(ranges); !slices.Equal(tproxy.Rules, []string{fakeRule, "tcp"}) {
		t.Errorf("TPROXY.WithFakeIP = %+v, want the fake rule before its own", tproxy)
	}
	if tproxy := (TPROXY{}).WithFakeIP(nil); tproxy.Rules != nil {
		t.Errorf("TPROXY.WithFakeIP without ranges = %+v, want it as it is", tproxy)
	}
	r, err := rule.Parse(fakeRule)
	if err != nil || r.Action != rule.Capture || r.Network != rule.AnyNetwork || !slices.Equal(r.Destinations, ranges) {
		t.Errorf("rule.Parse(%q) = %+v, %v, want the capture of both networks to the ranges", fakeRule, r, err)
	}
}
