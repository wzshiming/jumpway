package tunproxy

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/tproxy"

	"github.com/wzshiming/jumpway/config"
)

func TestRelaySocketsTakeTheRoutesOfTheTUN(t *testing.T) {
	s := &relaySockets{}
	routes := []netip.Prefix{netip.MustParsePrefix("0.0.0.0/1"), netip.MustParsePrefix("128.0.0.0/1")}
	cfg := tproxy.Config{Sets: rule.Sets{config.TUNRoutesSet: routes, "office": {netip.MustParsePrefix("10.0.0.0/8")}}}
	got := s.take(cfg)
	if _, ok := got.Sets[config.TUNRoutesSet]; ok || len(got.Sets) != 1 {
		t.Errorf("the config of the capture keeps %v, want office alone", got.Sets)
	}
	if _, ok := cfg.Sets[config.TUNRoutesSet]; !ok {
		t.Error("take changed the config it was given")
	}
	if !s.tunRoutes().Contains(netip.MustParseAddr("192.0.2.1")) {
		t.Errorf("tunRoutes = %v, want the routes of the set", s.tunRoutes())
	}
	// A config without the set, as of the TPROXY entry alone, has the sockets of package bypass of tproxy.
	s.take(tproxy.Config{})
	if s.routes.Load() != nil || !s.tunRoutes().IsEmpty() {
		t.Errorf("tunRoutes = %v once the TUN stopped, want none", s.tunRoutes())
	}
}

func TestRelaySocketsKeepTheRoutesOfAnUpdateThatFailed(t *testing.T) {
	s := newRelaySockets()
	withRoutes := func(cidr string) tproxy.Config {
		return tproxy.Config{Sets: rule.Sets{config.TUNRoutesSet: {netip.MustParsePrefix(cidr)}}}
	}
	s.take(withRoutes("192.0.2.0/24"))
	failure := errors.New("no update")
	if err := s.update(withRoutes("198.51.100.0/24"), func(tproxy.Config) error { return failure }); err != failure {
		t.Fatalf("update = %v, want the error of the capture", err)
	}
	if !s.tunRoutes().Contains(netip.MustParseAddr("192.0.2.1")) || s.tunRoutes().Contains(netip.MustParseAddr("198.51.100.1")) {
		t.Errorf("tunRoutes = %v after an update that failed, want those of before", s.tunRoutes())
	}
	err := s.update(withRoutes("198.51.100.0/24"), func(cfg tproxy.Config) error {
		if _, ok := cfg.Sets[config.TUNRoutesSet]; ok {
			t.Error("the capture was given the set of the routes")
		}
		return nil
	})
	if err != nil || !s.tunRoutes().Contains(netip.MustParseAddr("198.51.100.1")) {
		t.Errorf("update = %v and tunRoutes = %v, want those of the update", err, s.tunRoutes())
	}
}

func TestListenFamilyFollowsTheFirstDestination(t *testing.T) {
	for _, tt := range []struct{ network, destination, wantNetwork, wantDst string }{
		{"udp", "192.0.2.1:53", "udp4", "192.0.2.1:53"},
		{"udp", "[::ffff:192.0.2.1]:53", "udp4", "192.0.2.1:53"},
		{"udp", "[2001:db8::1]:53", "udp6", "[2001:db8::1]:53"},
		{"udp6", "[2001:db8::1]:53", "udp6", "[2001:db8::1]:53"},
		{"udp", "example.com:53", "udp4", ""},
		{"udp", "", "udp4", ""},
		{"udp6", "", "udp6", ""},
	} {
		network, dst := listenFamily(tt.network, tt.destination)
		if network != tt.wantNetwork || dst != tt.wantDst {
			t.Errorf("listenFamily(%q, %q) = %q, %q; want %q, %q", tt.network, tt.destination, network, dst, tt.wantNetwork, tt.wantDst)
		}
	}
}
