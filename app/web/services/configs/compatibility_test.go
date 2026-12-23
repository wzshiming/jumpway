package configs

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"

	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/plugin"
)

// The rule for the tunnels of Tailscale is shown with the option, though the plugin, which the rules of the settings are
// made of, does not have it.
func TestTailscaleShowsTheRuleOfItsTunnels(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("rules: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	options, err := (&ConfigsService{store: settings.NewStore(dir)}).ListCompatibility()
	if err != nil {
		t.Fatal(err)
	}
	if len(options) != 1 || options[0].Name != "tailscale" || !slices.Equal(options[0].TPROXYRules, []string{"pass:udp<-41641"}) ||
		!slices.Equal(options[0].TUNRules, []string{"pass:udp<-41641", "pass->@tailscale"}) {
		t.Errorf("ListCompatibility = %+v, want the rules of tailscale", options)
	}
	if len(plugin.Tailscale.TPROXYRules) != 0 {
		t.Errorf("the plugin has the TPROXY rules %v", plugin.Tailscale.TPROXYRules)
	}
	conf := boredconfig.Default()
	conf.TUN.Rules = slices.Concat(options[0].TUNRules, conf.TUN.Rules)
	conf.TUN.Sets = []boredconfig.NetworkSet{{Name: "tailscale", Networks: plugin.TailscaleNetworks}}
	conf.TPROXY.Rules = slices.Concat(options[0].TPROXYRules, conf.TPROXY.Rules)
	if err := bored.Validate(conf); err != nil {
		t.Errorf("the runtime refuses the rule: %v", err)
	}
}
