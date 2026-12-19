package config

import (
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/lists"

	"gopkg.in/yaml.v3"
)

// dnsOf is the DNS of groups.
func dnsOf(groups ...DNSGroup) DNS { return DNS{Groups: groups} }

// defaultDNS is the DNS of one group, d, the default, of servers.
func defaultDNS(servers ...string) DNS {
	return dnsOf(DNSGroup{Name: "d", Default: true, Servers: servers})
}

// TestValidateDNS covers the servers of the DNS, as the default DNS, which the TUN and TPROXY entries answer by,
// holds them.
func TestValidateDNS(t *testing.T) {
	runValidateCases(t, []validateCase{
		{name: "dns_servers", conf: &Config{DNS: defaultDNS("1.1.1.1:53", "udp://[2606:4700::1111]", "tcp://8.8.8.8", "tcp://dns.example", "tls://dns.google", "tls://[2606:4700::1111]:853?sni=one.one.one.one")}},
		// A DNS without servers asks the server each captured query was sent to.
		{name: "dns_without_servers", conf: &Config{DNS: dnsOf(DNSGroup{Name: "d", Default: true, Idle: 30})}},
		// The servers keep the same protocol and address: those of udp:// and of host[:port] are one, those of tcp:// another.
		{name: "dns_servers_of_another_protocol", conf: &Config{DNS: defaultDNS("8.8.8.8:53", "tcp://8.8.8.8")}},
		{name: "dns_tls_server_of_a_name_without_ipv6", conf: &Config{IP: IP{DisableIPv6: true}, DNS: defaultDNS("tls://dns.google")}},
		{
			name:      "dns_server_of_the_disabled_family",
			conf:      &Config{IP: IP{DisableIPv6: true}, DNS: defaultDNS("tcp://[2606:4700::1111]:53")},
			wantError: `dns.groups[0].servers[0] "tcp://[2606:4700::1111]:53" is an IPv6 address, the family ip.disable_ipv6 leaves out`,
		},
		{
			name:      "dns_mapped_server_without_ipv4",
			conf:      &Config{IP: IP{DisableIPv4: true}, DNS: defaultDNS("[::ffff:1.1.1.1]:53")},
			wantError: `dns.groups[0].servers[0] "[::ffff:1.1.1.1]:53" is an IPv4 address, the family ip.disable_ipv4 leaves out`,
		},
		{
			name:      "dns_servers_repeated",
			conf:      &Config{DNS: defaultDNS("tls://1.1.1.1", "8.8.8.8:53", "tls://1.1.1.1:853")},
			wantError: `dns.groups[0].servers[2] "tls://1.1.1.1:853" repeats dns.groups[0].servers[0]`,
		},
		{
			name:      "dns_servers_repeated_as_udp",
			conf:      &Config{DNS: defaultDNS("8.8.8.8:53", "udp://8.8.8.8")},
			wantError: `dns.groups[0].servers[1] "udp://8.8.8.8" repeats dns.groups[0].servers[0]`,
		},
		{
			name:      "dns_servers_repeated_without_the_port",
			conf:      &Config{DNS: defaultDNS("8.8.8.8:53", "8.8.8.8")},
			wantError: `dns.groups[0].servers[1] "8.8.8.8" repeats dns.groups[0].servers[0]`,
		},
		{
			name:      "dns_servers_unknown_scheme",
			conf:      &Config{DNS: defaultDNS("8.8.8.8:53", "https://dns.google/dns-query")},
			wantError: `dns.groups[0].servers[1] "https://dns.google/dns-query" scheme "https" is unknown, use udp://, tcp:// or tls://`,
		},
		{
			name:      "dns_servers_of_the_disabled_family",
			conf:      &Config{IP: IP{DisableIPv4: true}, DNS: defaultDNS("tls://1.1.1.1")},
			wantError: `dns.groups[0].servers[0] "tls://1.1.1.1" is an IPv4 address, the family ip.disable_ipv4 leaves out`,
		},
		{
			name:      "dns_udp_server_of_a_name",
			conf:      &Config{DNS: defaultDNS("dns.example:53")},
			wantError: `dns.groups[0].servers[0] "dns.example:53" is a UDP server, whose host must be an IP: ask a name over tcp:// or tls://`,
		},
		{
			name:      "dns_server_port_zero",
			conf:      &Config{DNS: defaultDNS("tcp://1.1.1.1:0")},
			wantError: `dns.groups[0].servers[0] "tcp://1.1.1.1:0" port must be a number from 1 to 65535`,
		},
		{
			name:      "dns_server_leading_space",
			conf:      &Config{DNS: defaultDNS(" 1.1.1.1:53")},
			wantError: `dns.groups[0].servers[0] " 1.1.1.1:53" must not start or end with whitespace`,
		},
	})
}

// TestValidateDNSGroups covers dns.groups, the default among them, the DNS of the TUN and TPROXY entries, and
// forward.dns of the rules that name one.
func TestValidateDNSGroups(t *testing.T) {
	proxy := Rule{Name: "p"}
	runValidateCases(t, []validateCase{
		{
			name: "dns_groups",
			conf: &Config{
				DNS: dnsOf(
					DNSGroup{Name: "remote", Default: true, Servers: []string{"tls://dns.google", "8.8.8.8"}, Idle: 5},
					DNSGroup{Name: "local", Servers: []string{"udp://192.168.1.1"}, Direct: true},
					DNSGroup{Name: "via", Servers: []string{"tcp://1.1.1.1"}, Rule: "p"},
					// The default DNS is a name like any other.
					DNSGroup{Name: "default", Servers: []string{"9.9.9.9"}},
				),
				TUN: TUN{DNS: "local"},
				Rules: []Rule{
					proxy,
					{Name: "q", Forward: Forward{DNS: "remote"}},
					{Name: "d", Forward: Forward{DNS: "default"}},
					{Name: "f", Forward: Forward{Host: "db.example", Port: 5432, DNS: "local"}},
				},
			},
		},
		{name: "dns_no_default", conf: &Config{DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}})}},
		// The ip settings are those of the TUN and TPROXY entries: a DNS they do not answer by asks a server of any family.
		{name: "dns_group_server_of_a_disabled_family", conf: &Config{IP: IP{DisableIPv6: true}, DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"[2606:4700::1111]"}})}},
		{
			name:      "dns_two_defaults",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "a", Default: true}, DNSGroup{Name: "b"}, DNSGroup{Name: "c", Default: true})},
			wantError: `dns.groups[2].default is set, as dns.groups[0].default is: one DNS is the default`,
		},
		{
			name:      "dns_group_without_name",
			conf:      &Config{DNS: dnsOf(DNSGroup{Servers: []string{"1.1.1.1"}})},
			wantError: `dns.groups[0].name is empty`,
		},
		{
			name:      "dns_group_name_with_space",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "g ", Servers: []string{"1.1.1.1"}})},
			wantError: `dns.groups[0].name "g " must not start or end with whitespace`,
		},
		{
			name:      "dns_group_name_repeated",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}}, DNSGroup{Name: "g", Servers: []string{"8.8.8.8"}})},
			wantError: `dns.groups[1].name "g" repeats dns.groups[0].name`,
		},
		{
			name:      "dns_group_rule_and_direct",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}, Rule: "p", Direct: true}), Rules: []Rule{proxy}},
			wantError: `dns.groups[0].rule and dns.groups[0].direct cannot both be set`,
		},
		{name: "dns_group_rule_of_a_disabled_rule", conf: &Config{DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}, Rule: "p"}), Rules: []Rule{{Name: "p", Disabled: true}}}},
		{
			name:      "dns_group_rule_missing",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}, Rule: "x"})},
			wantError: `dns.groups[0].rule "x" is not a rule`,
		},
		{
			name:      "dns_group_rule_of_a_target",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}, Rule: "f"}), Rules: []Rule{{Name: "f", Forward: Forward{Port: 53}}}},
			wantError: `dns.groups[0].rule "f" forwards to a fixed target, not a proxy rule`,
		},
		{name: "capture_dns_group", conf: &Config{TUN: TUN{DNS: "g"}, TPROXY: TPROXY{DNS: "g"}, DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}}), IP: IP{DisableIPv6: true}}},
		{
			name:      "tun_dns_missing",
			conf:      &Config{TUN: TUN{DNS: "g"}},
			wantError: `tun.dns "g" is not the name of a DNS of dns.groups`,
		},
		{
			name:      "tproxy_dns_missing",
			conf:      &Config{TPROXY: TPROXY{DNS: "g"}},
			wantError: `tproxy.dns "g" is not the name of a DNS of dns.groups`,
		},
		{
			// A DNS the captured queries are answered by keeps to the families of the capture, as the default one does.
			name:      "capture_dns_group_of_a_disabled_family",
			conf:      &Config{IP: IP{DisableIPv6: true}, TPROXY: TPROXY{DNS: "g"}, DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"[2606:4700::1111]"}})},
			wantError: `dns.groups[0].servers[0] "[2606:4700::1111]" is an IPv6 address, the family ip.disable_ipv6 leaves out`,
		},
		{name: "dns_group_hosts", conf: &Config{DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}, Hosts: map[string]HostAddresses{"*.lan": {"192.168.1.2", "fd00::2"}}, SystemHosts: true})}},
		{
			name:      "dns_group_hosts_invalid",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}, Hosts: map[string]HostAddresses{"nas.lan": {"192.168.1"}}})},
			wantError: `dns.groups[0].hosts["nas.lan"][0] "192.168.1" must be an IP address, as 192.0.2.1 or 2001:db8::1`,
		},
		{
			name: "dns_group_hosts_files",
			conf: &Config{
				Rules: []Rule{{Name: "p", Listen: Listen{Port: 1}}},
				DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}, HostsFiles: []HostsFile{
					{File: "./hosts"}, {URL: "https://example.com/hosts", UpdateInterval: "12h", DownloadRule: "p"},
				}}),
			},
		},
		{
			name:      "dns_group_hosts_file_without_source",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}, HostsFiles: []HostsFile{{File: "./hosts"}, {}}})},
			wantError: "dns.groups[0].hosts_files[1] has neither file nor url",
		},
		{
			name:      "dns_group_hosts_file_interval",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}, HostsFiles: []HostsFile{{URL: "https://example.com/hosts", UpdateInterval: "5m"}}})},
			wantError: "dns.groups[0].hosts_files[0] update_interval 5m0s is shorter than 1h0m0s",
		},
		{
			name:      "dns_group_hosts_file_download_rule",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}, HostsFiles: []HostsFile{{URL: "https://example.com/hosts", DownloadRule: "gone"}}})},
			wantError: `dns.groups[0].hosts_files[0].download_rule "gone" is not a rule`,
		},
		{
			name:      "rule_dns_missing",
			conf:      &Config{Rules: []Rule{{Name: "p", Forward: Forward{DNS: "g"}}}},
			wantError: `rules[0].forward.dns "g" is not the name of a DNS of dns.groups`,
		},
		{
			name:      "rule_dns_without_servers",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "g", Default: true}), Rules: []Rule{{Name: "p", Forward: Forward{DNS: "g"}}}},
			wantError: `rules[0].forward.dns "g" names a DNS without servers, which asks the server each captured query was sent to: list servers in it`,
		},
		{
			name:      "rule_dns_of_a_virtual_target",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}}), Rules: []Rule{{Name: "p", Listen: Listen{Port: 1}, Forward: Forward{Virtual: "v", DNS: "g"}}}},
			wantError: `rules[0].forward.dns "g" is set, but the rule forwards to the in-process channel "v" and dials no domain`,
		},
	})
}

func TestRenameRuleReferencesOfDNSGroups(t *testing.T) {
	conf := &Config{DNS: dnsOf(DNSGroup{Name: "a", Rule: "old", HostsFiles: []HostsFile{{URL: "https://example.com/a", DownloadRule: "old"}}}, DNSGroup{Name: "b", Rule: "other"}, DNSGroup{Name: "c"})}
	conf.RenameRuleReferences("old", "new")
	got := []string{conf.DNS.Groups[0].Rule, conf.DNS.Groups[1].Rule, conf.DNS.Groups[2].Rule, conf.DNS.Groups[0].HostsFiles[0].DownloadRule}
	if want := []string{"new", "other", "", "new"}; !slices.Equal(got, want) {
		t.Fatalf("rules of the DNS = %q, want %q", got, want)
	}
}

// The hosts files of the DNS are those of package lists, by the name of the DNS, of those that have any.
func TestHostsLists(t *testing.T) {
	dir := t.TempDir()
	conf := &Config{DNS: dnsOf(
		DNSGroup{Name: "a", HostsFiles: []HostsFile{{File: "./hosts"}, {URL: "https://example.com/hosts", UpdateInterval: "2h", DownloadRule: "p"}}},
		DNSGroup{Name: "b"},
		DNSGroup{Name: "broken", HostsFiles: []HostsFile{{}}},
	)}
	got := conf.HostsLists(dir)
	want := map[string]lists.List{"a": {Sources: []lists.Source{
		{File: filepath.Join(dir, "hosts")},
		{URL: "https://example.com/hosts", Interval: 2 * time.Hour, Via: "p"},
	}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("HostsLists = %+v, want %+v", got, want)
	}
	if got, want := HostsCacheDir(dir), filepath.Join(dir, "cache", "hosts"); got != want {
		t.Fatalf("HostsCacheDir = %q, want %q", got, want)
	}
}

// TestDNSOfEarlierConfigurations has the DNS of a config of earlier JumpWay, whose fields were those of dns itself,
// load as a group of its own, the default unless another is.
func TestDNSOfEarlierConfigurations(t *testing.T) {
	for _, test := range []struct {
		name, yaml string
		want       DNS
	}{
		{name: "none", yaml: "groups: [{name: d}]", want: dnsOf(DNSGroup{Name: "d"})},
		{
			name: "servers",
			yaml: "servers: [1.1.1.1]\nrule: p\nidle: 3\nhosts: {nas.lan: 192.168.1.2}\nsystem_hosts: true",
			want: dnsOf(DNSGroup{Name: "default", Default: true, Servers: []string{"1.1.1.1"}, Rule: "p", Idle: 3, Hosts: map[string]HostAddresses{"nas.lan": {"192.168.1.2"}}, SystemHosts: true}),
		},
		{
			// The one server of the configurations before them, asked over TCP.
			name: "server",
			yaml: "server: 1.1.1.1:53\ndirect: true",
			want: dnsOf(DNSGroup{Name: "default", Default: true, Servers: []string{"tcp://1.1.1.1:53"}, Direct: true}),
		},
		{
			// Hosts alone answer before the server each query was sent to, as they did.
			name: "hosts",
			yaml: "hosts: {nas.lan: 192.168.1.2}",
			want: dnsOf(DNSGroup{Name: "default", Default: true, Hosts: map[string]HostAddresses{"nas.lan": {"192.168.1.2"}}}),
		},
		{
			name: "beside_groups",
			yaml: "servers: [1.1.1.1]\ngroups:\n  - {name: default, servers: [8.8.8.8], default: true}",
			want: dnsOf(DNSGroup{Name: "default-2", Servers: []string{"1.1.1.1"}}, DNSGroup{Name: "default", Default: true, Servers: []string{"8.8.8.8"}}),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var dns DNS
			if err := yaml.Unmarshal([]byte(test.yaml), &dns); err != nil || !reflect.DeepEqual(dns, test.want) {
				t.Fatalf("loaded %+v, %v; want %+v", dns, err, test.want)
			}
			// Saved as a config of now, it loads as it is.
			out, err := yaml.Marshal(dns)
			if err != nil {
				t.Fatal(err)
			}
			var again DNS
			if err := yaml.Unmarshal(out, &again); err != nil || !reflect.DeepEqual(again, dns) {
				t.Fatalf("reloaded %+v from %s, %v; want %+v", again, out, err, dns)
			}
		})
	}
}

// TestDNSChangeApply has what names a group a change renames follow it, two that swap names among them.
func TestDNSChangeApply(t *testing.T) {
	conf := &Config{
		DNS:   DNS{Groups: []DNSGroup{{Name: "a"}, {Name: "b"}, {Name: "c"}}},
		Rules: []Rule{{Name: "1", Forward: Forward{DNS: "a"}}, {Name: "2", Forward: Forward{DNS: "b"}}, {Name: "3", Forward: Forward{DNS: "c"}}, {Name: "4"}},
		TUN:   TUN{DNS: "a"},
	}
	dns := DNS{Groups: []DNSGroup{{Name: "b", Default: true}, {Name: "a"}, {Name: "c"}}}
	DNSChange{DNS: dns, Renamed: map[string]string{"a": "b", "b": "a", "": "x", "gone": "c"}}.Apply(conf)
	var got []string
	for _, rule := range conf.Rules {
		got = append(got, rule.Forward.DNS)
	}
	if want := []string{"b", "a", "c", ""}; !slices.Equal(got, want) {
		t.Fatalf("forward.dns of the rules = %q, want %q", got, want)
	}
	if conf.TUN.DNS != "b" || conf.TPROXY.DNS != "" {
		t.Fatalf("tun.dns %q and tproxy.dns %q, want b, as a was renamed, and none", conf.TUN.DNS, conf.TPROXY.DNS)
	}
	if !reflect.DeepEqual(conf.DNS, dns) {
		t.Fatalf("dns = %+v, want %+v", conf.DNS, dns)
	}
}

// TestCaptureDNS has the TUN and the TPROXY entries answer by the DNS their dns names, or else by the default one, or
// else by none, and their DNS rule be the one whose way carries their queries.
func TestCaptureDNS(t *testing.T) {
	lan := DNSGroup{Name: "lan", Servers: []string{"192.168.1.1"}, Rule: "via", Hosts: map[string]HostAddresses{"nas.lan": {"192.168.1.2"}}}
	remote := DNSGroup{Name: "remote", Default: true, Servers: []string{"1.1.1.1"}, Rule: "other", SystemHosts: true}
	conf := &Config{
		DNS:   dnsOf(lan, remote),
		TUN:   TUN{DNS: "lan"},
		Rules: []Rule{{Name: "via"}, {Name: "other"}},
	}
	for _, test := range []struct {
		mode, tproxy string
		want         DNSGroup
		rule         string
	}{
		{mode: CaptureTUN, want: lan, rule: "via"},
		{mode: CaptureTPROXY, want: remote, rule: "other"},
		{mode: CaptureTPROXY, tproxy: "lan", want: lan, rule: "via"},
		{mode: "", want: remote, rule: "other"},
	} {
		conf.TPROXY.DNS = test.tproxy
		if got := conf.CaptureDNS(test.mode); !reflect.DeepEqual(got, test.want) {
			t.Errorf("CaptureDNS(%q) with tproxy.dns %q = %+v, want %+v", test.mode, test.tproxy, got, test.want)
		}
		if rule, ok := conf.DNSRule(test.mode); !ok || rule.Name != test.rule {
			t.Errorf("DNSRule(%q) with tproxy.dns %q = %q, %v, want %q", test.mode, test.tproxy, rule.Name, ok, test.rule)
		}
	}
	// Without a default, an entry that names no DNS asks the server each query was sent to.
	conf.DNS.Groups[1].Default = false
	if got := conf.CaptureDNS(CaptureTPROXY); !reflect.DeepEqual(got, DNSGroup{}) {
		t.Errorf("CaptureDNS without a default = %+v, want none", got)
	}
}

func TestRenameRuleReferencesOfLists(t *testing.T) {
	conf := &Config{Lists: []List{
		{Name: "a", Sources: []ListSource{{URL: "https://example.com/a", DownloadRule: "old"}, {URL: "https://example.com/c", DownloadRule: "old"}}},
		{Name: "b", Sources: []ListSource{{URL: "https://example.com/b", DownloadRule: "other"}}},
	}}
	conf.RenameRuleReferences("old", "new")
	a, b := conf.Lists[0].Sources, conf.Lists[1].Sources
	if got := []string{a[0].DownloadRule, a[1].DownloadRule, b[0].DownloadRule}; !slices.Equal(got, []string{"new", "new", "other"}) {
		t.Fatalf("download rules of the lists = %q, want the one of old renamed", got)
	}
}

// Renaming a rule renames it in the routes that hand connections to it, those after their ways too.
func TestRenameRuleReferencesOfRoutes(t *testing.T) {
	conf := &Config{Rules: []Rule{{Name: "auto", Forward: Forward{Routes: []Route{{Rule: "old"}, {Routes: []Route{{Rule: "old"}, {Rule: "other"}}}}}}}}
	conf.RenameRuleReferences("old", "new")
	routes := conf.Rules[0].Forward.Routes
	if got := []string{routes[0].Rule, routes[1].Routes[0].Rule, routes[1].Routes[1].Rule}; !slices.Equal(got, []string{"new", "new", "other"}) {
		t.Fatalf("rules of the routes = %q, want those of old renamed", got)
	}
}
