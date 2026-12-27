package config

import (
	"slices"
	"testing"

	"github.com/wzshiming/netflow/rule"
)

func TestFakeIPRuleNamesItsSet(t *testing.T) {
	r, err := rule.Parse(FakeIPRule)
	if err != nil || r.Action != rule.Capture || r.Network != rule.AnyNetwork || !slices.Equal(r.Sets, []string{FakeIPSet}) {
		t.Errorf("rule.Parse(%q) = %+v, %v, want the capture of both networks to the set fake_ip", FakeIPRule, r, err)
	}
}
