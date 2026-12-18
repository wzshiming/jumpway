package engine

import (
	"net/netip"
	"slices"
	"testing"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/hosts"
)

func TestHostsOf(test *testing.T) {
	if sources := hostsOf(config.DNS{}); len(sources) != 0 {
		test.Errorf("hostsOf without hosts = %v, want none", sources)
	}
	sources := hostsOf(config.DNS{SystemHosts: true, Hosts: map[string]config.HostAddresses{"nas.lan": {"10.0.0.2", "fd00::2"}}})
	if len(sources) != 2 {
		test.Fatalf("hostsOf = %d sources, want the table of dns.hosts and the hosts file of the system", len(sources))
	}
	if addrs, _ := sources.Lookup("nas.lan"); !slices.Equal(addrs, []netip.Addr{netip.MustParseAddr("10.0.0.2"), netip.MustParseAddr("fd00::2")}) {
		test.Errorf("Lookup(nas.lan) = %v, want those of dns.hosts", addrs)
	}
	if file, ok := sources[1].(*hosts.File); !ok || file.Path() != hosts.SystemPath() {
		test.Errorf("the second source = %#v, want the hosts file of the system", sources[1])
	}
	// The hosts file of the system alone.
	if sources := hostsOf(config.DNS{SystemHosts: true}); len(sources) != 1 {
		test.Errorf("hostsOf with system_hosts alone = %d sources, want 1", len(sources))
	}
}

func TestSetHostsChangesTheCurrentHosts(test *testing.T) {
	e := &Engine{}
	if source := e.currentHosts(); source != nil {
		test.Errorf("currentHosts before setHosts = %v, want nil", source)
	}
	e.setHosts(config.DNS{Hosts: map[string]config.HostAddresses{"nas.lan": {"10.0.0.2"}}})
	source := e.currentHosts()
	if source == nil {
		test.Fatal("currentHosts = nil, want the hosts set")
	}
	if addrs, _ := source.Lookup("nas.lan"); !slices.Equal(addrs, []netip.Addr{netip.MustParseAddr("10.0.0.2")}) {
		test.Errorf("Lookup(nas.lan) = %v, want 10.0.0.2", addrs)
	}
	e.setHosts(config.DNS{})
	if source := e.currentHosts(); source != nil {
		test.Errorf("currentHosts once the hosts are gone = %v, want nil", source)
	}
}
