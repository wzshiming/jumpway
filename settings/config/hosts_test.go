package config

import (
	"encoding/json"
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"
)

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
