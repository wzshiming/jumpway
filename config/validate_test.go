package config

import (
	"testing"
)

// validateCase is a config and the error Validate returns for it, none when wantError is empty.
type validateCase struct {
	name      string
	conf      *Config
	wantError string
}

// runValidateCases runs Validate on each case as a subtest.
func runValidateCases(t *testing.T, tests []validateCase) {
	t.Helper()
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := Validate(test.conf)
			if test.wantError == "" {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
			} else if err == nil || err.Error() != test.wantError {
				t.Fatalf("Validate() = %v, want %q", err, test.wantError)
			}
		})
	}
}

// TestValidate covers the checks of the config as a whole.
func TestValidate(t *testing.T) {
	runValidateCases(t, []validateCase{
		{
			name: "zero_rules",
			conf: &Config{},
		},
		{
			name:      "nil_config",
			wantError: "config is nil",
		},
		{
			name:      "web_ui_port_out_of_range",
			conf:      &Config{WebUI: Address{Port: 65536}},
			wantError: "web_ui.port 65536 is out of range (0-65535)",
		},
		{
			name: "languages",
			conf: &Config{Language: "zh"},
		},
		{
			name:      "unknown_language",
			conf:      &Config{Language: "zh-CN"},
			wantError: `language "zh-CN" is unknown`,
		},
	})
}

// TestValidateIPLocation covers the ip_location settings.
func TestValidateIPLocation(t *testing.T) {
	runValidateCases(t, []validateCase{
		{
			name: "ip_location_choices",
			conf: &Config{IPLocation: IPLocation{CountrySource: "sapics-dbip-city", ASNSource: "iptoasn-ip2asn-asn", UpdateInterval: "12h"}},
		},
		{
			name:      "ip_location_unknown_source",
			conf:      &Config{IPLocation: IPLocation{CountrySource: "nope"}},
			wantError: `ip_location: unknown country source "nope"`,
		},
		{
			name:      "ip_location_bad_interval",
			conf:      &Config{IPLocation: IPLocation{UpdateInterval: "daily"}},
			wantError: `ip_location.update_interval "daily" is not a duration such as "24h"`,
		},
		{
			name:      "ip_location_short_interval",
			conf:      &Config{IPLocation: IPLocation{UpdateInterval: "5m"}},
			wantError: "ip_location: update interval 5m0s is shorter than 1h0m0s",
		},
	})
}

// TestValidateUDP covers the udp settings.
func TestValidateUDP(t *testing.T) {
	runValidateCases(t, []validateCase{
		{name: "udp_proxy_full_cone", conf: &Config{UDP: UDP{Mode: "proxy", NAT: "full-cone", Idle: 120}}},
		{name: "udp_direct_symmetric", conf: &Config{UDP: UDP{Mode: "direct", NAT: "symmetric"}}},
		{name: "udp_block_with_a_target_rule", conf: &Config{UDP: UDP{Mode: "block"}, Rules: []Rule{{Name: "c", Forward: Forward{Port: 5432}}}}},
		{
			name:      "udp_mode_upper_case",
			conf:      &Config{UDP: UDP{Mode: "PROXY"}},
			wantError: `udp.mode "PROXY" is unknown`,
		},
		{
			name:      "udp_mode_leading_space",
			conf:      &Config{UDP: UDP{Mode: " proxy"}},
			wantError: `udp.mode " proxy" is unknown`,
		},
		{
			name:      "udp_mode_auto",
			conf:      &Config{UDP: UDP{Mode: "auto"}},
			wantError: `udp.mode "auto" is unknown`,
		},
		{
			name:      "udp_nat_underscore",
			conf:      &Config{UDP: UDP{NAT: "full_cone"}},
			wantError: `udp.nat "full_cone" is unknown`,
		},
	})
}
