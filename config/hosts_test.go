package config

import (
	"encoding/json"
	"net/netip"
	"reflect"
	"slices"
	"testing"

	"github.com/wzshiming/jumpway/hosts"
	"github.com/wzshiming/netflow/rule"
	"gopkg.in/yaml.v3"
)

// TestValidateHosts covers the hosts of a DNS.
func TestValidateHosts(t *testing.T) {
	runValidateCases(t, []validateCase{
		{name: "hosts", conf: &Config{DNS: dnsOf(DNSGroup{Name: "d", SystemHosts: true, Hosts: map[string]HostAddresses{
			"nas.lan":       {"192.168.1.2"},
			"example.com":   {"192.0.2.1", "2001:db8::1"},
			"*.dev.example": {"127.0.0.1"},
			"localhost":     {"::1"},
			"*":             {"0.0.0.0"},
		}})}},
		{
			name:      "hosts_domain_invalid",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "d", Hosts: map[string]HostAddresses{"Example.com": {"192.0.2.1"}}})},
			wantError: `dns.groups[0].hosts["Example.com"]: ` + rule.CheckDomain("Example.com").Error(),
		},
		{
			name:      "hosts_domain_with_a_trailing_dot",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "d", Hosts: map[string]HostAddresses{"example.com.": {"192.0.2.1"}}})},
			wantError: `dns.groups[0].hosts["example.com."]: ` + rule.CheckDomain("example.com.").Error(),
		},
		{
			name:      "hosts_without_address",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "d", Hosts: map[string]HostAddresses{"example.com": nil}})},
			wantError: `dns.groups[0].hosts["example.com"] has no address, give one or more, as 192.0.2.1`,
		},
		{
			name:      "hosts_address_invalid",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "d", Hosts: map[string]HostAddresses{"example.com": {"192.0.2.1", "192.0.2"}}})},
			wantError: `dns.groups[0].hosts["example.com"][1] "192.0.2" must be an IP address, as 192.0.2.1 or 2001:db8::1`,
		},
		{
			name:      "hosts_address_of_a_zone",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "d", Hosts: map[string]HostAddresses{"example.com": {"fe80::1%eth0"}}})},
			wantError: `dns.groups[0].hosts["example.com"][0] "fe80::1%eth0" must be an IP address, as 192.0.2.1 or 2001:db8::1`,
		},
		{
			name:      "hosts_address_repeated",
			conf:      &Config{DNS: dnsOf(DNSGroup{Name: "d", Hosts: map[string]HostAddresses{"example.com": {"192.0.2.1", "2001:db8::1", "::ffff:192.0.2.1"}}})},
			wantError: `dns.groups[0].hosts["example.com"][2] "::ffff:192.0.2.1" repeats dns.groups[0].hosts["example.com"][0]`,
		},
	})
}

func TestHostAddressesYAML(t *testing.T) {
	var dns DNSGroup
	text := "name: g\nhosts:\n  one.example: 192.0.2.1\n  two.example: [192.0.2.2, '2001:db8::2']\n  none.example:\nsystem_hosts: true\n"
	if err := yaml.Unmarshal([]byte(text), &dns); err != nil {
		t.Fatal(err)
	}
	want := DNSGroup{Name: "g", SystemHosts: true, Hosts: map[string]HostAddresses{
		"one.example":  {"192.0.2.1"},
		"two.example":  {"192.0.2.2", "2001:db8::2"},
		"none.example": nil,
	}}
	if !reflect.DeepEqual(dns, want) {
		t.Fatalf("yaml.Unmarshal = %+v, want %+v", dns, want)
	}
	if err := yaml.Unmarshal([]byte("hosts:\n  bad.example: {a: b}\n"), &dns); err == nil {
		t.Error("yaml.Unmarshal of a mapping as addresses succeeded")
	}

	// One address is written alone, more as a list, and the result reads back the same.
	delete(want.Hosts, "none.example")
	out, err := yaml.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	const wantYAML = "name: g\nhosts:\n    one.example: 192.0.2.1\n    two.example:\n        - 192.0.2.2\n        - 2001:db8::2\nsystem_hosts: true\n"
	if string(out) != wantYAML {
		t.Errorf("yaml.Marshal = %q, want %q", out, wantYAML)
	}
	var back DNSGroup
	if err := yaml.Unmarshal(out, &back); err != nil || !reflect.DeepEqual(back, want) {
		t.Errorf("yaml.Unmarshal(yaml.Marshal) = %+v, %v, want %+v", back, err, want)
	}
}

func TestHostAddressesJSON(t *testing.T) {
	var dns DNSGroup
	if err := json.Unmarshal([]byte(`{"name":"g","hosts":{"one.example":"192.0.2.1","two.example":["192.0.2.2","2001:db8::2"],"none.example":null},"system_hosts":true}`), &dns); err != nil {
		t.Fatal(err)
	}
	want := DNSGroup{Name: "g", SystemHosts: true, Hosts: map[string]HostAddresses{
		"one.example":  {"192.0.2.1"},
		"two.example":  {"192.0.2.2", "2001:db8::2"},
		"none.example": nil,
	}}
	if !reflect.DeepEqual(dns, want) {
		t.Fatalf("json.Unmarshal = %+v, want %+v", dns, want)
	}
	if err := json.Unmarshal([]byte(`{"hosts":{"bad.example":1}}`), &dns); err == nil {
		t.Error("json.Unmarshal of a number as addresses succeeded")
	}
	// The web UI reads the addresses as a list, one or more.
	out, err := json.Marshal(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}, Hosts: map[string]HostAddresses{"one.example": {"192.0.2.1"}}})
	if err != nil || string(out) != `{"name":"g","servers":["1.1.1.1"],"hosts":{"one.example":["192.0.2.1"]}}` {
		t.Errorf("json.Marshal = %s, %v", out, err)
	}
}

func TestHostEntries(t *testing.T) {
	dns := DNSGroup{Hosts: map[string]HostAddresses{
		"b.example":   {"192.0.2.2", "2001:db8::2"},
		"a.example":   {"192.0.2.1"},
		"*.a.example": {"192.0.2.3"},
	}}
	want := []hosts.Entry{
		{Domain: "*.a.example", Addresses: []netip.Addr{netip.MustParseAddr("192.0.2.3")}},
		{Domain: "a.example", Addresses: []netip.Addr{netip.MustParseAddr("192.0.2.1")}},
		{Domain: "b.example", Addresses: []netip.Addr{netip.MustParseAddr("192.0.2.2"), netip.MustParseAddr("2001:db8::2")}},
	}
	if got := dns.HostEntries(); !slices.EqualFunc(got, want, func(a, b hosts.Entry) bool {
		return a.Domain == b.Domain && slices.Equal(a.Addresses, b.Addresses)
	}) {
		t.Errorf("HostEntries = %+v, want %+v", got, want)
	}
	if got := (DNSGroup{}).HostEntries(); len(got) != 0 {
		t.Errorf("HostEntries of no hosts = %+v", got)
	}
}
