package explain

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/wzshiming/bored"
	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/translate"
	"github.com/wzshiming/jumpway/settings/config"
	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tun"
)

var _ interface {
	Defaults() api.Defaults
	ExplainTUN(config.TUN) (api.TUNExplanation, error)
	ExplainTPROXY(config.TPROXY) (api.TPROXYExplanation, error)
} = (*Explainer)(nil)

func explainer(t *testing.T, conf *config.Config) (*Explainer, translate.Options) {
	t.Helper()
	options := translate.Options{ConfigDir: t.TempDir(), Home: t.TempDir(), Getenv: func(name string) string {
		if name == "NO_PROXY" {
			return "11.0.0.0/8"
		}
		return ""
	}, WithoutCapture: true}
	return New(func() *config.Config { return conf }, func() translate.Options { return options }), options
}

func ruleTexts(rules []api.ProcessRule) []string {
	var texts []string
	for _, r := range rules {
		texts = append(texts, r.Rule)
	}
	return texts
}

// TestExplainsWhatIsTranslated explains the drafts with all that the translation adds to them and what the settings
// tell beside, with no transparent proxy on.
func TestExplainsWhatIsTranslated(t *testing.T) {
	conf := &config.Config{
		Capture:       config.Capture{Mode: config.CaptureAuto},
		Compatibility: map[string]bool{"tailscale": true},
		IP:            config.IP{DisableIPv6: true},
		NoProxy:       config.NoProxy{FromEnv: []string{"NO_PROXY"}, FromFile: []string{"./no_proxy.txt"}},
	}
	e, options := explainer(t, conf)
	if err := os.WriteFile(filepath.Join(options.ConfigDir, "no_proxy.txt"), []byte("12.0.0.0/8\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := e.ExplainTPROXY(config.TPROXY{Backend: "nftables"})
	if err != nil {
		t.Fatal(err)
	}
	var rules []string
	for _, r := range got.Rules {
		rules = append(rules, r.Rule.Rule)
	}
	// Fake IP is off, so that the rule of its addresses matches nothing.
	want := []string{translate.TailscaleRule, config.AutoTUNShareRule, "udp->53", "tcp->53", "pass->@reserved,@no_proxy,@local", "reject->@public_ipv6", "tcp", "udp"}
	if !slices.Equal(rules, want) {
		t.Errorf("the TPROXY rules are %q, want %q", rules, want)
	}
	i := slices.IndexFunc(got.Sets, func(s api.TPROXYSet) bool { return s.Name == config.NoProxySet })
	if i < 0 || !slices.Equal(got.Sets[i].IPv4, []string{"11.0.0.0/8", "12.0.0.0/8"}) {
		t.Errorf("the sets are %+v, want no_proxy of the environment and the file", got.Sets)
	}
	// The TPROXY entry alone has no TUN beside it whose share it leaves.
	conf.Capture.Mode, conf.FakeIP.Enabled = config.CaptureTPROXY, true
	if got, err = e.ExplainTPROXY(config.TPROXY{Rules: []string{config.AutoTUNShareRule, "->@fake_ip", "tcp"}}); err != nil {
		t.Fatal(err)
	}
	if len(got.Rules) == 0 || slices.ContainsFunc(got.Rules, func(r api.TPROXYRule) bool { return r.Rule.Rule == config.AutoTUNShareRule }) ||
		!slices.ContainsFunc(got.Rules, func(r api.TPROXYRule) bool { return r.Rule.Rule == "capture->@fake_ip" }) {
		t.Errorf("the TPROXY rules without the TUN are %+v", got.Rules)
	}

	device, err := e.ExplainTUN(config.TUN{Rules: []string{"pass->@no_proxy,@office", "udp->443", "tcp"}, Sets: map[string][]string{"office": {"13.0.0.0/8"}}})
	if err != nil {
		t.Fatal(err)
	}
	if rules := ruleTexts(device.Process.Rules); !slices.Equal(rules, []string{translate.TailscaleRule, "udp->443", "tcp"}) {
		t.Errorf("JumpWay decides the flows of the TUN by %q", rules)
	}
	for _, passed := range []string{"11.0.0.0/8", "12.0.0.0/8", "13.0.0.0/8"} {
		if slices.Contains(device.Routes, passed) {
			t.Errorf("the TUN routes %s, which the rules let through", passed)
		}
	}
	if len(device.Routes) == 0 {
		t.Error("the TUN routes nothing")
	}
	if conf.TUN.Rules != nil || conf.TPROXY.Rules != nil {
		t.Error("the drafts were written to the settings")
	}
}

// TestExplainsWhatTheRuntimeTakes checks that a draft the runtime takes is explained, and one it refuses is not.
func TestExplainsWhatTheRuntimeTakes(t *testing.T) {
	for _, test := range []struct {
		name  string
		conf  config.Config
		rules []string
		taken bool
	}{
		{"the defaults", config.Config{}, nil, true},
		{"the defaults of auto", config.Config{Capture: config.Capture{Mode: config.CaptureAuto}, FakeIP: config.FakeIP{Enabled: true}}, nil, true},
		{"the defaults of tproxy", config.Config{Capture: config.Capture{Mode: config.CaptureTPROXY}, IP: config.IP{DisableIPv4: true}}, nil, true},
		{"the defaults with Tailscale", config.Config{Compatibility: map[string]bool{"tailscale": true}}, nil, true},
		{"own ones", config.Config{}, []string{"pass->@reserved", "reject:quic", "office=tcp->example.com", "tcp", "udp"}, true},
		{"one never reached", config.Config{}, []string{"tcp", "tcp->443"}, false},
		{"an unknown set", config.Config{}, []string{"tcp->@nowhere"}, false},
		{"nothing captured", config.Config{}, []string{"pass->10.0.0.0/8"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			e, options := explainer(t, &test.conf)
			conf := test.conf
			conf.TUN.Rules, conf.TPROXY.Rules = test.rules, test.rules
			out, _, err := translate.Config(&conf, options)
			if err == nil {
				out.TUN.Enabled, out.TPROXY.Enabled = true, true
				err = bored.Validate(out)
			}
			if (err == nil) != test.taken {
				t.Errorf("translated and validated = %v, want taken %v", err, test.taken)
			}
			if _, err := e.ExplainTUN(config.TUN{Rules: test.rules}); (err == nil) != test.taken {
				t.Errorf("ExplainTUN = %v, want explained %v", err, test.taken)
			}
			if _, err := e.ExplainTPROXY(config.TPROXY{Rules: test.rules}); (err == nil) != test.taken {
				t.Errorf("ExplainTPROXY = %v, want explained %v", err, test.taken)
			}
		})
	}
}

// TestDefaultsFollowTheSettings checks that the rules of the defaults are those of the mode, the families and the
// plugins of the settings, and that they explain as none do.
func TestDefaultsFollowTheSettings(t *testing.T) {
	conf := &config.Config{Capture: config.Capture{Mode: config.CaptureAuto}, IP: config.IP{DisableIPv6: true}, Compatibility: map[string]bool{"tailscale": true}}
	e, _ := explainer(t, conf)
	got := e.Defaults()
	if want := config.TPROXYDefaultRules(config.CaptureAuto, conf.IP, conf.EnabledPlugins()); !slices.Equal(got.TPROXY.Rules, want) || got.TPROXY.Backend != tproxy.DefaultBackend {
		t.Errorf("the TPROXY defaults are %+v, want the rules %q", got.TPROXY, want)
	}
	if want := config.TUNDefaultRules(config.CaptureAuto, conf.EnabledPlugins()); !slices.Equal(got.TUN.Rules, want) || got.TUN.MTU == 0 || got.TUN.Stack != string(tun.StackSystem) {
		t.Errorf("the TUN defaults are %+v, want the rules %q", got.TUN, want)
	}
	for _, rules := range [][]string{nil, got.TPROXY.Rules} {
		explained, err := e.ExplainTPROXY(config.TPROXY{Backend: "pf", Rules: rules})
		if err != nil {
			t.Fatal(err)
		}
		if first := explained.Rules[0].Rule.Rule; first != translate.TailscaleRule {
			t.Errorf("the first rule of %q is %s, want %s", rules, first, translate.TailscaleRule)
		}
	}
}
