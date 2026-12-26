package config

import (
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"
)

// dnsOf is the DNS of groups.
func dnsOf(groups ...DNSGroup) DNS { return DNS{Groups: groups} }

// defaultDNS is the DNS of one group, d, the default, of servers.
func defaultDNS(servers ...string) DNS {
	return dnsOf(DNSGroup{Name: "d", Default: true, Servers: servers})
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
		{name: "dns_group_hosts", conf: &Config{DNS: dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}, Hosts: map[string]HostAddresses{"*.lan": {"192.168.1.2", "fd00::2"}}, SystemHosts: true})}},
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
