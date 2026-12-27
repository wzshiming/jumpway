package config

import (
	"fmt"
	"slices"
	"strings"
)

// validateIP checks the global ip settings.
func validateIP(prefix string, ip IP) error {
	if ip.DisableIPv4 && ip.DisableIPv6 {
		return fmt.Errorf("%s.disable_ipv4 and %s.disable_ipv6 cannot both be set: no address would be left", prefix, prefix)
	}
	return nil
}

// validateCapture checks the transparent proxy: its preset, see Capture.Mode; the rule it names need not exist, as
// one that cannot carry the transparent proxy turns it off.
func validateCapture(prefix string, conf *Config) error {
	capture := conf.Capture
	if capture.Mode != "" && !slices.Contains(CapturePresetNames, capture.Mode) {
		return fmt.Errorf("%s.mode %q is not one of %s", prefix, capture.Mode, strings.Join(CapturePresetNames, ", "))
	}
	if strings.TrimSpace(capture.Rule) != capture.Rule {
		return fmt.Errorf("%s.rule %q must not start or end with whitespace", prefix, capture.Rule)
	}
	return nil
}

// validateSets checks that sets, those of an entry, take none of the names JumpWay has sets of its own by.
func validateSets(prefix string, sets map[string][]string) error {
	for _, name := range []string{PublicIPv4Set, PublicIPv6Set} {
		if _, ok := sets[name]; ok {
			return fmt.Errorf("%s.sets: %q is a word of the rules and cannot be defined", prefix, name)
		}
	}
	return nil
}
