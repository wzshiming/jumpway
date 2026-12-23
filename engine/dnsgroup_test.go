package engine

import (
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"testing"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/internal/testutil"
	"github.com/wzshiming/jumpway/metrics"
)

// TestRuleResolvesThroughItsDNSGroup has a rule dial the domain of a target at the address the DNS it names answers, a
// domain no other DNS knows, by a group or the default DNS, the queries going through the rule's own way, through that
// of another rule, or from this machine, as each shows in the targets of the rules.
func TestRuleResolvesThroughItsDNSGroup(test *testing.T) {
	server := testutil.DNSZone(test, map[string][]netip.Addr{"app.jumpway.test": {netip.MustParseAddr("127.0.0.1")}})
	target := ttHTTPTarget(test)
	port := strconv.Itoa(target.Listener.Addr().(*net.TCPAddr).Port)
	servers := []string{"tcp://" + server.TCP.String()}
	for _, mode := range []struct {
		name string
		dns  config.DNS
		// named is the DNS the rule names.
		named string
		// queriedBy is the rule whose targets hold the DNS server, none from this machine.
		queriedBy string
	}{
		{name: "own_way", dns: config.DNS{Groups: []config.DNSGroup{{Name: "local", Servers: servers}}}, named: "local", queriedBy: "resolved"},
		{name: "rule", dns: config.DNS{Groups: []config.DNSGroup{{Name: "local", Servers: servers, Rule: "other"}}}, named: "local", queriedBy: "other"},
		{name: "direct", dns: config.DNS{Groups: []config.DNSGroup{{Name: "local", Servers: servers, Direct: true}}}, named: "local"},
	} {
		test.Run(mode.name, func(test *testing.T) {
			before := server.Queries.Load()
			app := newTestApp(test, &config.Config{
				DNS: mode.dns,
				Rules: []config.Rule{
					{Name: "resolved", Listen: config.Listen{Host: "127.0.0.1"}, Forward: config.Forward{DNS: mode.named}},
					{Name: "other", Listen: config.Listen{Host: "127.0.0.1"}},
				},
			})
			if err := app.Reload(); err != nil {
				test.Fatal(err)
			}
			proxyURL := &url.URL{Scheme: "http", Host: app.ruleAddress("resolved")}
			if code, err := requestThrough(test, proxyURL, "http://app.jumpway.test:"+port+"/"); err != nil || code != http.StatusOK {
				test.Fatalf("response through the rule = %d, %v; want 200", code, err)
			}
			if server.Queries.Load() == before {
				test.Fatal("the DNS server the rule names got no query")
			}
			domain := "app.jumpway.test:" + port
			snapshot := waitForSnapshot(test, app, func(snapshot metrics.Snapshot) bool {
				return slices.Contains(targetsOf(snapshot, "resolved"), domain)
			})
			for _, rule := range []string{"resolved", "other"} {
				queried := slices.Contains(targetsOf(snapshot, rule), server.TCP.String())
				if want := rule == mode.queriedBy; queried != want {
					test.Errorf("the targets of %s, %q, hold the DNS server %v, want %v", rule, targetsOf(snapshot, rule), queried, want)
				}
			}
		})
	}
}

// targetsOf are the addresses of the targets of the rule called name in snapshot.
func targetsOf(snapshot metrics.Snapshot, name string) []string {
	var addresses []string
	for _, rule := range snapshot.Rules {
		if rule.Name != name {
			continue
		}
		for _, target := range rule.Targets {
			addresses = append(addresses, target.Address)
		}
	}
	return addresses
}

// TestRuleDNSGroupFailsWithoutAnAddress has a rule refuse a domain its group has no address of, rather than dial the
// domain as it is.
func TestRuleDNSGroupFailsWithoutAnAddress(test *testing.T) {
	server := testutil.DNSZone(test, nil)
	target := ttHTTPTarget(test)
	app := newTestApp(test, &config.Config{
		DNS: config.DNS{Groups: []config.DNSGroup{{Name: "empty", Servers: []string{"udp://" + server.UDP.String()}, Direct: true}}},
		Rules: []config.Rule{
			{Name: "resolved", Listen: config.Listen{Host: "127.0.0.1"}, Forward: config.Forward{DNS: "empty"}},
			{Name: "plain", Listen: config.Listen{Host: "127.0.0.1"}},
		},
	})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	// localhost resolves on this machine, which the rule leaves to the group alone.
	port := strconv.Itoa(target.Listener.Addr().(*net.TCPAddr).Port)
	proxyURL := &url.URL{Scheme: "http", Host: app.ruleAddress("resolved")}
	if code, err := requestThrough(test, proxyURL, "http://localhost:"+port+"/"); err == nil && code == http.StatusOK {
		test.Fatal("the rule dialled a domain its DNS group has no address of")
	}
	plainURL := &url.URL{Scheme: "http", Host: app.ruleAddress("plain")}
	if code, err := requestThrough(test, plainURL, "http://localhost:"+port+"/"); err != nil || code != http.StatusOK {
		test.Fatalf("response through the rule without a group = %d, %v; want 200", code, err)
	}
	if code, err := requestThrough(test, proxyURL, target.URL); err != nil || code != http.StatusOK {
		test.Fatalf("response to an IP through the rule = %d, %v; want 200", code, err)
	}
}

// TestRuleResolvesByTheHostsOfItsDNS has a rule dial a domain at the address the hosts of its DNS map it to, without
// asking the servers of the DNS, which do not answer, and follow a change of them without restarting.
func TestRuleResolvesByTheHostsOfItsDNS(test *testing.T) {
	target := ttHTTPTarget(test)
	port := strconv.Itoa(target.Listener.Addr().(*net.TCPAddr).Port)
	closed := occupyPort(test).Addr().String()
	conf := &config.Config{
		DNS: config.DNS{Groups: []config.DNSGroup{{
			Name: "lan", Servers: []string{"tcp://" + closed}, Direct: true,
			Hosts: map[string]config.HostAddresses{"app.jumpway.test": {"127.0.0.1"}},
		}}},
		Rules: []config.Rule{{Name: "resolved", Listen: config.Listen{Host: "127.0.0.1"}, Forward: config.Forward{DNS: "lan"}}},
	}
	app := newTestApp(test, conf)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	proxyURL := &url.URL{Scheme: "http", Host: app.ruleAddress("resolved")}
	if code, err := requestThrough(test, proxyURL, "http://app.jumpway.test:"+port+"/"); err != nil || code != http.StatusOK {
		test.Fatalf("response through the rule = %d, %v; want 200", code, err)
	}
	address := app.ruleAddress("resolved")
	conf.DNS.Groups[0].Hosts = map[string]config.HostAddresses{"other.jumpway.test": {"127.0.0.1"}}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if app.ruleAddress("resolved") != address {
		test.Fatal("the rule restarted as the hosts of its DNS changed")
	}
	if code, err := requestThrough(test, proxyURL, "http://other.jumpway.test:"+port+"/"); err != nil || code != http.StatusOK {
		test.Fatalf("response to the domain the hosts map now = %d, %v; want 200", code, err)
	}
}

// TestDNSGroupFingerprints has a change of a DNS, or of the forward of the rule its queries go through, restart the
// rules that resolve by it, and those alone: the rule carrying a capture, which answers by the default DNS, keeps
// running as a group changes.
func TestDNSGroupFingerprints(test *testing.T) {
	fingerprints := func(conf *config.Config) map[string]string {
		_, fingerprints := ruleInputs{
			rules: conf.Rules, dnsGroups: dnsGroupWays(conf), captures: ttCaptureEntries(conf, config.CaptureTUN),
			captureRule: "capture", captureMode: config.CaptureTUN, captureSettings: captureSettings(config.CaptureTUN, conf), fakeIP: conf.FakeIP,
		}.enabled()
		return fingerprints
	}
	base := func() *config.Config {
		return &config.Config{
			DNS: config.DNS{Groups: []config.DNSGroup{
				{Name: "main", Default: true, Servers: []string{"9.9.9.9"}},
				{Name: "g", Servers: []string{"1.1.1.1"}, Rule: "via"},
				{Name: "h", Servers: []string{"8.8.8.8"}},
			}},
			Rules: []config.Rule{
				{Name: "resolved", Forward: config.Forward{DNS: "g"}},
				{Name: "plain"},
				{Name: "via"},
				{Name: "defaulted", Forward: config.Forward{DNS: "main"}},
				{Name: "capture"},
			},
		}
	}
	before := fingerprints(base())
	for _, change := range []struct {
		name    string
		change  func(*config.Config)
		changed []string
	}{
		{name: "servers", change: func(c *config.Config) { c.DNS.Groups[1].Servers = []string{"9.9.9.9"} }, changed: []string{"resolved"}},
		{name: "via_forward", change: func(c *config.Config) { c.Rules[2].Forward.Host = "x" }, changed: []string{"resolved", "via"}},
		{name: "another_group", change: func(c *config.Config) { c.DNS.Groups[2].Idle = 3 }},
		{name: "rule_group", change: func(c *config.Config) { c.Rules[1].Forward.DNS = "h" }, changed: []string{"plain"}},
		{name: "default_servers", change: func(c *config.Config) { c.DNS.Groups[0].Servers = []string{"1.0.0.1"} }, changed: []string{"defaulted", "capture"}},
		// The capture follows the default to another DNS; the rules name theirs, whatever the default.
		{name: "default_switch", change: func(c *config.Config) { c.DNS.Groups[0].Default, c.DNS.Groups[2].Default = false, true }, changed: []string{"capture"}},
		{name: "default_switch_beside_the_capture", change: func(c *config.Config) {
			c.TUN.DNS, c.DNS.Groups[0].Default, c.DNS.Groups[2].Default = "main", false, true
		}},
		// The capture answering by a group restarts with that group, and no longer with the default DNS.
		{name: "capture_by_a_group", change: func(c *config.Config) { c.TUN.DNS = "h" }, changed: []string{"capture"}},
		{name: "group_of_the_capture", change: func(c *config.Config) { c.TUN.DNS, c.DNS.Groups[2].Idle = "h", 3 }, changed: []string{"capture"}},
		{name: "default_beside_the_capture", change: func(c *config.Config) { c.TUN.DNS, c.DNS.Groups[0].Servers = "h", []string{"1.0.0.1"} }, changed: []string{"defaulted", "capture"}},
		// The DNS of the other entry tells nothing of the TUN that runs.
		{name: "tproxy_dns", change: func(c *config.Config) { c.TPROXY.DNS = "h" }},
		// The hosts change in what runs, which restarts with none.
		{name: "default_hosts", change: func(c *config.Config) {
			c.DNS.Groups[1].Hosts, c.DNS.Groups[1].SystemHosts = map[string]config.HostAddresses{"nas.lan": {"192.168.1.2"}}, true
		}},
		{name: "group_hosts", change: func(c *config.Config) {
			c.DNS.Groups[0].Hosts, c.DNS.Groups[0].SystemHosts = map[string]config.HostAddresses{"nas.lan": {"192.168.1.2"}}, true
		}},
		{name: "hosts_files", change: func(c *config.Config) {
			for i := range c.DNS.Groups {
				c.DNS.Groups[i].HostsFiles = []config.HostsFile{{URL: "https://example.com/hosts", DownloadRule: "plain"}}
			}
		}},
		{name: "fake_ip", change: func(c *config.Config) { c.FakeIP.Enabled = true }, changed: []string{"capture"}},
	} {
		test.Run(change.name, func(test *testing.T) {
			conf := base()
			change.change(conf)
			after := fingerprints(conf)
			for _, rule := range []string{"resolved", "plain", "via", "defaulted", "capture"} {
				if changed := after[rule] != before[rule]; changed != slices.Contains(change.changed, rule) {
					test.Errorf("the fingerprint of %s changed %v, want %v", rule, changed, !changed)
				}
			}
		})
	}
}

// TestRoutesComeBeforeTheDNSGroupOfARule has a rule that names a DNS and forks its way match a connection by its
// domain first, whatever address the DNS has of it, and only then resolve the domain of what leaves through the way: a
// domain a route refuses is refused, one a route sends out from this machine is dialled as it is, which the DNS has no
// address of, and the rest is dialled at the address the DNS answers.
func TestRoutesComeBeforeTheDNSGroupOfARule(test *testing.T) {
	local := netip.MustParseAddr("127.0.0.1")
	server := testutil.DNSZone(test, map[string][]netip.Addr{"app.jumpway.test": {local}, "refused.jumpway.test": {local}})
	target := ttHTTPTarget(test)
	port := strconv.Itoa(target.Listener.Addr().(*net.TCPAddr).Port)
	app := newTestApp(test, &config.Config{
		DNS: config.DNS{Groups: []config.DNSGroup{{Name: "local", Servers: []string{"tcp://" + server.TCP.String()}}}},
		Rules: []config.Rule{{Name: "routed", Listen: config.Listen{Host: "127.0.0.1"}, Forward: config.Forward{DNS: "local", Routes: []config.Route{
			{Match: config.Match{Kinds: map[string]config.Values{"domain": {"refused.jumpway.test"}}}, Action: config.RouteReject},
			{Match: config.Match{Kinds: map[string]config.Values{"domain": {"localhost"}}}, Action: config.RouteDirect},
		}}}},
	})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	proxyURL := &url.URL{Scheme: "http", Host: app.ruleAddress("routed")}
	if code, err := requestThrough(test, proxyURL, "http://app.jumpway.test:"+port+"/"); err != nil || code != http.StatusOK {
		test.Fatalf("response to a domain of the DNS = %d, %v; want 200", code, err)
	}
	if server.Queries.Load() == 0 {
		test.Fatal("the DNS server the rule names got no query")
	}
	if code, err := requestThrough(test, proxyURL, "http://refused.jumpway.test:"+port+"/"); err == nil && code == http.StatusOK {
		test.Fatal("the rule dialled a domain its route refuses, at the address its DNS has of it")
	}
	// localhost resolves on this machine alone: the DNS has no address of it, see TestRuleDNSGroupFailsWithoutAnAddress.
	if code, err := requestThrough(test, proxyURL, "http://localhost:"+port+"/"); err != nil || code != http.StatusOK {
		test.Fatalf("response to a domain a route sends out from this machine = %d, %v; want 200", code, err)
	}
	// The queries went through the way of the rule, which has no hop: they show in its targets, leaving from this machine.
	snapshot := waitForSnapshot(test, app, func(snapshot metrics.Snapshot) bool {
		return slices.Contains(targetsOf(snapshot, "routed"), server.TCP.String())
	})
	if !slices.Contains(targetsOf(snapshot, "routed"), "app.jumpway.test:"+port) {
		test.Errorf("the targets of the rule, %q, lack the domain it resolved", targetsOf(snapshot, "routed"))
	}
}
