package config

import (
	"testing"
)

func TestParseNetwork(t *testing.T) {
	for entry, want := range map[string]string{
		"192.168.1.1":    "192.168.1.1/32",
		"10.1.2.3/8":     "10.0.0.0/8",
		"2001:db8::1":    "2001:db8::1/128",
		"2001:db8::1/32": "2001:db8::/32",
	} {
		got, err := ParseNetwork(entry)
		if err != nil || got.String() != want {
			t.Errorf("ParseNetwork(%q) = %v, %v, want %s", entry, got, err, want)
		}
	}
	for _, entry := range []string{"", "lan", "1.2.3.4/33", "fe80::1%eth0"} {
		if _, err := ParseNetwork(entry); err == nil {
			t.Errorf("ParseNetwork(%q) succeeded, want an error", entry)
		}
	}
}
