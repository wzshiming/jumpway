package settings

import (
	"strings"
	"testing"

	"github.com/wzshiming/jumpway/settings/config"
)

func TestValidateRefusesMetricsAtATakenAddress(t *testing.T) {
	taken := config.Address{Host: "127.0.0.1", Port: 1088}
	rule := config.Rule{Name: "a", Listen: config.Listen{Host: "127.0.0.1", Port: 1088}}
	for name, conf := range map[string]*Settings{
		"web_ui": {App: App{WebUI: taken}, Config: config.Config{Metrics: config.Address{Port: 1088}}},
		"rule":   {Config: config.Config{Metrics: taken, Rules: []config.Rule{rule}}},
	} {
		if err := Validate(conf); err == nil || !strings.Contains(err.Error(), "already used by") {
			t.Errorf("%s: Validate = %v, want the address taken", name, err)
		}
	}
}
