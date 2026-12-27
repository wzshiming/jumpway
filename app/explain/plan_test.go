package explain

import (
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"

	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/jumpway/settings/config"
	"github.com/wzshiming/netflow/rule"
)

// TestRuleSetFillsWhatTheRuntimeDoes checks the rules a capture takes: a set that is empty leaves them, with the rules
// that named it alone, as does a rule one before it leaves unreached.
func TestRuleSetFillsWhatTheRuntimeDoes(t *testing.T) {
	off := false
	all := boredconfig.Default().TPROXY.Rules
	for _, test := range []struct {
		name  string
		facts facts
		rules []string
		want  []string
		sets  []string
	}{
		{"nothing filled", facts{}, all, []string{"udp->53", "tcp->53", "pass->@reserved,@local", "tcp", "udp"}, nil},
		{
			"all filled",
			facts{
				noProxy: []string{"192.0.2.7", "example.com"}, fakeRanges: []netip.Prefix{netip.MustParsePrefix("198.19.0.0/16")},
				tunHosts: config.TUNAddressHosts(nil), ip: boredconfig.IP{IPv6: boredconfig.Switch{Enabled: &off}},
			}, all, all, []string{"fake_ip", "ip_off", "no_proxy", "tun_addresses"},
		},
		{"sets no rule names", facts{tunHosts: config.TUNAddressHosts(nil), ip: boredconfig.IP{IPv4: boredconfig.Switch{Enabled: &off}}}, []string{"tcp"}, []string{"tcp"}, nil},
		{"a source", facts{}, []string{"tcp<-@no_proxy", "udp<-@no_proxy,10.0.0.0/8"}, []string{"udp<-10.0.0.0/8"}, nil},
		{"unreached", facts{}, []string{"tcp", "tcp->443", "udp"}, []string{"tcp", "udp"}, nil},
	} {
		rules, sets := test.facts.ruleSet(test.rules, nil)
		var got []string
		for _, r := range rules {
			got = append(got, r.String())
		}
		var want []string
		for _, text := range test.want {
			r, err := rule.Parse(text)
			if err != nil {
				t.Fatal(err)
			}
			want = append(want, r.String())
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: the rules are %q, want %q", test.name, got, want)
		}
		var names []string
		for name := range sets {
			names = append(names, name)
		}
		slices.Sort(names)
		if !slices.Equal(names, test.sets) {
			t.Errorf("%s: the sets are %q, want %q", test.name, names, test.sets)
		}
	}
}

// TestFactsAreThoseOfTheConfiguration checks what the captures go by beside their sections: no_proxy with what its files
// hold, the fake addresses while they are on, and the TUN's own while it runs.
func TestFactsAreThoseOfTheConfiguration(t *testing.T) {
	dir := t.TempDir()
	conf := &boredconfig.Config{NoProxy: boredconfig.NoProxy{List: []string{"192.0.2.1"}}}
	f := factsOf(conf, config.Capture{Mode: config.CaptureTPROXY}, dir)
	if !slices.Equal(f.noProxy, []string{"192.0.2.1"}) || f.fakeRanges != nil || f.tunHosts != nil {
		t.Errorf("facts = %+v, want the no_proxy list alone", f)
	}
	conf.NoProxy.FromFile = []string{"./no_proxy.txt"}
	conf.DNS.FakeIP.Enabled = true
	conf.TUN.Addresses = []string{"10.9.0.1/24"}
	if err := os.WriteFile(filepath.Join(dir, "no_proxy.txt"), []byte("192.0.2.2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f = factsOf(conf, config.Capture{Mode: config.CaptureAuto}, dir)
	if !slices.Equal(f.noProxy, []string{"192.0.2.1", "192.0.2.2"}) || len(f.fakeRanges) != 2 ||
		!slices.Equal(f.tunHosts, []netip.Prefix{netip.MustParsePrefix("10.9.0.1/32")}) {
		t.Errorf("facts = %+v", f)
	}
}
