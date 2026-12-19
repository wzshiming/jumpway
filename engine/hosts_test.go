package engine

import (
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/wzshiming/jumpway/lists"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/hosts"
)

func TestHostsOf(test *testing.T) {
	system := systemHosts()
	if sources := hostsOf(config.DNSGroup{}, nil, system); len(sources) != 0 {
		test.Errorf("hostsOf without hosts = %v, want none", sources)
	}
	sources := hostsOf(config.DNSGroup{SystemHosts: true, Hosts: map[string]config.HostAddresses{"nas.lan": {"10.0.0.2", "fd00::2"}}}, nil, system)
	if len(sources) != 2 {
		test.Fatalf("hostsOf = %d sources, want the table of the hosts and the hosts file of the system", len(sources))
	}
	if addrs, _ := sources.Lookup("nas.lan"); !slices.Equal(addrs, []netip.Addr{netip.MustParseAddr("10.0.0.2"), netip.MustParseAddr("fd00::2")}) {
		test.Errorf("Lookup(nas.lan) = %v, want those of the hosts", addrs)
	}
	if file, ok := sources[1].(*hosts.File); !ok || file.Path() != hosts.SystemPath() {
		test.Errorf("the second source = %#v, want the hosts file of the system", sources[1])
	}
	// The hosts file of the system alone, the one every DNS of a reload shares.
	alone := hostsOf(config.DNSGroup{SystemHosts: true}, nil, system)
	if len(alone) != 1 || alone[0] != sources[1] {
		test.Errorf("hostsOf with system_hosts alone = %v, want the one hosts file of the system", alone)
	}
}

// A DNS with hosts files answers by them after its own hosts, as the files are read.
func TestHostsFilesOfDNS(test *testing.T) {
	dir := test.TempDir()
	file := filepath.Join(dir, "hosts")
	if err := os.WriteFile(file, []byte("10.0.0.9 nas.lan tv.lan\n"), 0o600); err != nil {
		test.Fatal(err)
	}
	e := &Engine{hostsFiles: lists.NewHosts(nil, nil)}
	defer e.hostsFiles.Close()
	conf := &config.Config{DNS: config.DNS{Groups: []config.DNSGroup{
		{Name: "lan", Hosts: map[string]config.HostAddresses{"nas.lan": {"10.0.0.3"}}, HostsFiles: []config.HostsFile{{File: file}}},
		{Name: "plain"},
	}}}
	e.setHosts(conf.DNS)
	e.hostsFiles.Configure(config.HostsCacheDir(dir), conf.HostsLists(dir))
	source := e.hostsFor("lan")()
	for domain, want := range map[string]string{"nas.lan": "10.0.0.3", "tv.lan": "10.0.0.9"} {
		if addrs, _ := source.Lookup(domain); !slices.Equal(addrs, []netip.Addr{netip.MustParseAddr(want)}) {
			test.Errorf("%s = %v, want %s", domain, addrs, want)
		}
	}
	if source := e.hostsFor("plain")(); source != nil {
		test.Errorf("the hosts of a DNS without any = %v, want nil", source)
	}
	if statuses := e.HostsFiles(); len(statuses) != 1 || statuses[0].Name != "lan" || statuses[0].Entries != 2 {
		test.Errorf("HostsFiles = %+v, want the two domains of lan", statuses)
	}
	if err := e.RefreshHostsFiles("plain"); err == nil || err.Error() != `DNS "plain" has no hosts files` {
		test.Errorf("RefreshHostsFiles(plain) = %v", err)
	}
}

// TestSetHostsByDNS has each DNS answer by its own hosts, the default one by those of dns, and follow a change of them.
func TestSetHostsByDNS(test *testing.T) {
	e := &Engine{}
	defaults, lan, gone := e.hostsFor("default"), e.hostsFor("lan"), e.hostsFor("gone")
	if source := defaults(); source != nil {
		test.Errorf("the hosts of the default DNS before setHosts = %v, want nil", source)
	}
	lookup := func(hosts func() hosts.Source, domain string) []netip.Addr {
		source := hosts()
		if source == nil {
			return nil
		}
		addrs, _ := source.Lookup(domain)
		return addrs
	}
	e.setHosts(config.DNS{Groups: []config.DNSGroup{
		{Name: "default", Default: true, Hosts: map[string]config.HostAddresses{"nas.lan": {"10.0.0.2"}}},
		{Name: "lan", Hosts: map[string]config.HostAddresses{"nas.lan": {"10.0.0.3"}, "tv.lan": {"10.0.0.4"}}},
	}})
	if got := lookup(defaults, "nas.lan"); !slices.Equal(got, []netip.Addr{netip.MustParseAddr("10.0.0.2")}) {
		test.Errorf("the default DNS maps nas.lan to %v, want 10.0.0.2", got)
	}
	if got := lookup(lan, "nas.lan"); !slices.Equal(got, []netip.Addr{netip.MustParseAddr("10.0.0.3")}) {
		test.Errorf("the DNS lan maps nas.lan to %v, want 10.0.0.3", got)
	}
	if got := lookup(defaults, "tv.lan"); got != nil {
		test.Errorf("the default DNS maps tv.lan, of lan alone, to %v", got)
	}
	if source := gone(); source != nil {
		test.Errorf("the hosts of a DNS the config has not = %v, want nil", source)
	}
	e.setHosts(config.DNS{})
	if source := lan(); source != nil {
		test.Errorf("the hosts of lan once it is gone = %v, want nil", source)
	}
}
