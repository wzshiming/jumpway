package config

import (
	"slices"
	"testing"
)

func TestParseDNSServer(t *testing.T) {
	for _, test := range []struct {
		server    string
		want      DNSServer
		wantError string
	}{
		{server: "1.1.1.1:53", want: DNSServer{Address: "1.1.1.1:53", Protocol: "udp"}},
		{server: "[2606:4700::1111]:53", want: DNSServer{Address: "[2606:4700::1111]:53", Protocol: "udp"}},
		{server: "dns.example:5353", wantError: "is a UDP server, whose host must be an IP: ask a name over tcp:// or tls://"},
		{server: "udp://1.1.1.1", want: DNSServer{Address: "1.1.1.1:53", Protocol: "udp"}},
		{server: "udp://[2606:4700::1111]:5353", want: DNSServer{Address: "[2606:4700::1111]:5353", Protocol: "udp"}},
		{server: "udp://dns.example", wantError: "is a UDP server, whose host must be an IP: ask a name over tcp:// or tls://"},
		{server: "tcp://1.1.1.1", want: DNSServer{Address: "1.1.1.1:53", Protocol: "tcp"}},
		{server: "tcp://[2606:4700::1111]", want: DNSServer{Address: "[2606:4700::1111]:53", Protocol: "tcp"}},
		{server: "tcp://dns.example:5353", want: DNSServer{Address: "dns.example:5353", Protocol: "tcp"}},
		{server: "tls://dns.google", want: DNSServer{Address: "dns.google:853", Protocol: "tls"}},
		{server: "tls://1.1.1.1:8853", want: DNSServer{Address: "1.1.1.1:8853", Protocol: "tls"}},
		{server: "tls://[2606:4700::1111]?sni=one.one.one.one", want: DNSServer{Address: "[2606:4700::1111]:853", Protocol: "tls", ServerName: "one.one.one.one"}},
		{server: "udp://1.1.1.1?sni=x", wantError: `has an unknown parameter "sni"`},
		{server: "1.1.1.1", want: DNSServer{Address: "1.1.1.1:53", Protocol: "udp"}},
		{server: "[2606:4700::1111]", want: DNSServer{Address: "[2606:4700::1111]:53", Protocol: "udp"}},
		{server: "dns.example", wantError: "is a UDP server, whose host must be an IP: ask a name over tcp:// or tls://"},
		{server: "2606:4700::1111", wantError: "must be host or host:port"},
		{server: "1.1.1.1:", wantError: "port must be a number from 1 to 65535"},
		{server: "tcp://", wantError: "must be host or host:port"},
		{server: "tls://2606:4700::1111", wantError: "must be host or host:port"},
		{server: "tls://[1.1.1.1]", wantError: "must be host or host:port"},
		{server: "tls://[::1", wantError: "must be host or host:port"},
		{server: "tls://dns.google:", wantError: "port must be a number from 1 to 65535"},
		{server: "tls://dns.google:0", wantError: "port must be a number from 1 to 65535"},
		{server: "tls://dns.google/dns-query", wantError: "must be tls://host[:port]"},
		{server: "tls://user@dns.google", wantError: "must be tls://host[:port]"},
		{server: "tls://dns.google?sni=", wantError: "must give sni one name"},
		{server: "tls://dns.google?sni=a&sni=b", wantError: "must give sni one name"},
		{server: "tls://dns.google?insecure=1", wantError: `has an unknown parameter "insecure"`},
		{server: "tcp://dns.google?sni=dns.google", wantError: `has an unknown parameter "sni"`},
		{server: "quic://1.1.1.1", wantError: `scheme "quic" is unknown, use udp://, tcp:// or tls://`},
		{server: "tls://dns.google ", wantError: "must not start or end with whitespace"},
	} {
		t.Run(test.server, func(t *testing.T) {
			got, err := ParseDNSServer(test.server)
			if test.wantError != "" {
				if err == nil || err.Error() != test.wantError {
					t.Fatalf("ParseDNSServer(%q) = %+v, %v; want the error %q", test.server, got, err, test.wantError)
				}
				return
			}
			if err != nil || got != test.want {
				t.Fatalf("ParseDNSServer(%q) = %+v, %v; want %+v", test.server, got, err, test.want)
			}
		})
	}
}

func TestDNSServers(t *testing.T) {
	for _, test := range []struct {
		dns  DNS
		want []DNSServer
	}{
		{dns: DNS{}, want: []DNSServer{}},
		// The server of earlier configurations is asked over TCP, as it was.
		{dns: DNS{Server: "1.1.1.1:53"}, want: []DNSServer{{Address: "1.1.1.1:53", Protocol: "tcp"}}},
		{dns: DNS{Server: "dns.example:53"}, want: []DNSServer{{Address: "dns.example:53", Protocol: "tcp"}}},
		{dns: DNS{Servers: []string{"1.1.1.1:53", "tls://dns.google"}}, want: []DNSServer{{Address: "1.1.1.1:53", Protocol: "udp"}, {Address: "dns.google:853", Protocol: "tls"}}},
	} {
		if got := test.dns.DNSServers(); !slices.Equal(got, test.want) {
			t.Errorf("%+v.DNSServers() = %+v, want %+v", test.dns, got, test.want)
		}
	}
}
