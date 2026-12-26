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
	})
}
