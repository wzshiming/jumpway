package engine

import (
	"fmt"
	"net/netip"
	"slices"
	"testing"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/tproxy"
)

var (
	ttNoIPv4 = config.IP{DisableIPv4: true}
	ttNoIPv6 = config.IP{DisableIPv6: true}
)

// ttRuleTexts are the texts of rules.
func ttRuleTexts(rules []rule.Rule) []string {
	texts := make([]string, len(rules))
	for i, r := range rules {
		texts[i] = r.String()
	}
	return texts
}

// ttDecide is what rules decide for the traffic of network to dst.
func ttDecide(cfg tproxy.Config, network rule.Network, dst string) rule.Action {
	return rule.Decide(cfg.Rules, cfg.Sets, rule.Traffic{Network: network, Dst: netip.MustParseAddrPort(dst), Src: netip.MustParseAddrPort("192.0.2.1:40000")})
}

// ttAssertSystemRejects fails unless every backend refuses itself the traffic of the reject rules cfg has that plain,
// the same without a family kept out, has not, rather than redirect it for the entry to reset: the reason those rules
// are there, see refuseFamilies.
func ttAssertSystemRejects(test *testing.T, cfg, plain tproxy.Config, family string) {
	test.Helper()
	before := ttRuleTexts(plain.Rules)
	for _, backend := range tproxy.AllBackends() {
		cfg.Backend = backend
		explained, err := tproxy.Explain(cfg)
		if err != nil {
			test.Fatalf("%s: %v", backend, err)
		}
		for i, r := range cfg.Rules {
			if r.Action != rule.Reject || slices.Contains(before, r.String()) {
				continue
			}
			installed := 0
			for _, system := range explained.Rules {
				if system.Rule != i {
					continue
				}
				installed++
				if !system.Reject || system.To != 0 || system.Network != "tcp" || !slices.Equal(system.Families, []string{family}) {
					test.Errorf("%s: the rule %q is installed as %+v, want the %s TCP connections refused by the packet filter", backend, r, system, family)
				}
			}
			if installed != 1 {
				test.Errorf("%s: the rule %q is installed %d times, want once", backend, r, installed)
			}
		}
	}
}

func TestTPROXYConfigRefusesTheFamilyKeptOutInThePacketFilter(test *testing.T) {
	noProxy := []string{"10.0.0.0/8", "example.com"}
	plain := tproxyConfig(noProxy, config.TPROXY{}, config.IP{})
	if slices.ContainsFunc(plain.Rules, func(r rule.Rule) bool { return r.Action == rule.Reject }) {
		test.Fatalf("rules %v with both families, want none that rejects", plain.Rules)
	}

	// Without IPv6, the TCP connections the rules capture to the IPv6 Internet are refused before their handshake, so
	// that their clients go on to IPv4; those to port 53 are the queries, which are answered.
	cfg := tproxyConfig(noProxy, config.TPROXY{}, ttNoIPv6)
	want := []string{"udp->53", "tcp->53", "pass->@reserved,@local,@no_proxy", "reject:tcp->[2000::/3]:1..52,[2000::/3]:54..65535", "tcp", "udp"}
	if got := ttRuleTexts(cfg.Rules); !slices.Equal(got, ttRuleTexts(ttTPROXYRules(test, want...))) {
		test.Fatalf("rules without IPv6 %q, want %q", got, want)
	}
	if err := rule.Check(cfg.Rules, cfg.Sets); err != nil {
		test.Fatal(err)
	}
	for _, scenario := range []struct {
		network rule.Network
		dst     string
		want    rule.Action
	}{
		{rule.TCP, "[2606:4700:4700::1111]:443", rule.Reject},
		{rule.TCP, "[2606:4700:4700::1111]:53", rule.Capture},
		{rule.UDP, "[2606:4700:4700::1111]:53", rule.Capture},
		// The datagrams have no handshake to refuse: the entry drops them.
		{rule.UDP, "[2606:4700:4700::1111]:443", rule.Capture},
		{rule.TCP, "1.1.1.1:443", rule.Capture},
		// What the rules let through stays let through: the overlay network of Tailscale, and its DNS server.
		{rule.TCP, "[fd7a:115c:a1e0::53]:443", rule.Pass},
		{rule.TCP, "100.100.100.100:443", rule.Pass},
		{rule.TCP, "[2001:db8::1]:443", rule.Pass},
		{rule.TCP, "[fe80::1]:443", rule.Pass},
	} {
		if got := ttDecide(cfg, scenario.network, scenario.dst); got != scenario.want {
			test.Errorf("%s to %s without IPv6: %v, want %v", scenario.network, scenario.dst, got, scenario.want)
		}
	}
	ttAssertSystemRejects(test, cfg, plain, "IPv6")

	// Without IPv4, likewise for the IPv4 Internet, less the narrow blocks of @reserved the entry lets through itself.
	cfg = tproxyConfig(noProxy, config.TPROXY{}, ttNoIPv4)
	if err := rule.Check(cfg.Rules, cfg.Sets); err != nil {
		test.Fatal(err)
	}
	for dst, want := range map[string]rule.Action{
		"1.1.1.1:443": rule.Reject, "192.0.3.1:443": rule.Reject, "223.255.255.255:80": rule.Reject, "1.1.1.1:53": rule.Capture,
		"192.0.2.1:443": rule.Pass, "203.0.113.9:443": rule.Pass, "10.1.2.3:443": rule.Pass, "100.100.100.100:443": rule.Pass,
		"[2606:4700:4700::1111]:443": rule.Capture,
	} {
		if got := ttDecide(cfg, rule.TCP, dst); got != want {
			test.Errorf("tcp to %s without IPv4: %v, want %v", dst, got, want)
		}
	}
	ttAssertSystemRejects(test, cfg, plain, "IPv4")
}

func TestRefuseFamiliesMatchesNoMoreThanTheRulesCapture(test *testing.T) {
	sets := map[string][]string{"office": {"2400:cb00::/32", "10.8.0.0/16"}, "host": {"2a00:1450:4001::5", "198.51.100.7"}}
	for _, scenario := range []struct {
		name    string
		rules   []string
		noProxy []string
		ip      config.IP
		// want are the rules that reject, each before the rule named after it.
		want map[string]string
	}{
		{name: "the ports and the sources of the rule", ip: ttNoIPv6,
			rules: []string{"pass->@reserved", "office=tcp->80,443,53<-2400:1::/32,10.0.0.0/8", "tcp->8443<-10.0.0.0/8", "udp"},
			want:  map[string]string{"office=tcp->53,80,443<-2400:1::/32,10.0.0.0/8": "reject:tcp->[2000::/3]:80,[2000::/3]:443<-2400:1::/32,10.0.0.0/8"}},
		{name: "the destinations of the rule", ip: ttNoIPv6,
			rules: []string{"tcp->@office", "tcp->10.0.0.0/8", "tcp->@local", "udp->53"},
			want:  map[string]string{"tcp->@office": "reject:tcp->[2400:cb00::/32]:1..52,[2400:cb00::/32]:54..65535"}},
		{name: "a rule of both networks", ip: ttNoIPv4,
			rules: []string{"->1.0.0.0/8:443"},
			want:  map[string]string{"capture->1.0.0.0/8:443": "reject:tcp->1.0.0.0/8:443"}},
		{name: "no rule for what sniffs, for datagrams and for the queries", ip: ttNoIPv6,
			rules: []string{"tls", "->example.com", "reject:quic", "udp", "tcp->53"}},
		{name: "none after a rule that lets a domain through", ip: ttNoIPv6,
			rules: []string{"tcp->443", "pass:tls->example.com", "tcp", "udp"},
			want:  map[string]string{"tcp->443": "reject:tcp->[2000::/3]:443"}},
		{name: "none after a rule that lets a protocol through to the machine", ip: ttNoIPv6,
			rules: []string{"pass:ssh->@local", "tcp"}},
		{name: "less the narrow destinations let through", ip: ttNoIPv6, noProxy: []string{"2606:4700::1"},
			rules: []string{"pass->@host,@no_proxy", "pass:ssh->2620:fe::/48", "tcp->[2606:4700::/112]:443,[2a00:1450:4001::/64]:443,[2620:f0::/44]:443", "udp"},
			want: map[string]string{"tcp->[2606:4700::/112]:443,[2a00:1450:4001::/64]:443,[2620:f0::/44]:443": "reject:tcp->" + ttWithout(test, 443,
				[]string{"2606:4700::/112", "2a00:1450:4001::/64", "2620:f0::/44"}, "2606:4700::1/128", "2a00:1450:4001::5/128", "2620:fe::/48")}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			cfg := tproxyConfig(scenario.noProxy, config.TPROXY{Rules: scenario.rules, Sets: sets}, scenario.ip)
			plain := tproxyConfig(scenario.noProxy, config.TPROXY{Rules: scenario.rules, Sets: sets}, config.IP{})
			if len(plain.Rules) != len(ttTPROXYRules(test, scenario.rules...)) {
				test.Fatalf("rules %q of %q, want every one of them", ttRuleTexts(plain.Rules), scenario.rules)
			}
			for text := range scenario.want {
				if !slices.Contains(ttRuleTexts(plain.Rules), text) {
					test.Fatalf("no rule %q among %q", text, ttRuleTexts(plain.Rules))
				}
			}
			var want []string
			for _, r := range plain.Rules {
				if refusal, ok := scenario.want[r.String()]; ok {
					want = append(want, refusal)
				}
				want = append(want, r.String())
			}
			if got := ttRuleTexts(cfg.Rules); !slices.Equal(got, want) {
				test.Fatalf("rules %q, want %q", got, want)
			}
			if err := rule.Check(cfg.Rules, cfg.Sets); err != nil {
				test.Fatal(err)
			}
			family := "IPv6"
			if scenario.ip.DisableIPv4 {
				family = "IPv4"
			}
			ttAssertSystemRejects(test, cfg, plain, family)
			// The rules added refuse only what the rules captured, never what they let through.
			for _, dst := range []string{
				"1.1.1.1", "1.2.3.4", "10.8.0.1", "198.51.100.7", "198.51.100.8", "192.0.2.1",
				"2400:cb00::1", "2600::1", "2606:4700::1", "2606:4700::2", "2a00:1450:4001::5", "2a00:1450:4001::6", "2620:fe::fe", "2001:db8::1", "fd00::1",
			} {
				for _, port := range []uint16{53, 80, 443, 8443} {
					for _, network := range []rule.Network{rule.TCP, rule.UDP} {
						t := rule.Traffic{Network: network, Dst: netip.AddrPortFrom(netip.MustParseAddr(dst), port), Src: netip.MustParseAddrPort("10.0.0.2:40000")}
						before, after := rule.Decide(plain.Rules, plain.Sets, t), rule.Decide(cfg.Rules, cfg.Sets, t)
						refused := before == rule.Capture && network == rule.TCP && port != 53 && t.Dst.Addr().Is4() == scenario.ip.DisableIPv4
						if after != before && !(refused && after == rule.Reject) {
							test.Errorf("%s to %s: %v, was %v", network, t.Dst, after, before)
						}
					}
				}
			}
		})
	}
}

// ttWithout is the destinations of a rule to port of networks less holes, as rule.Rule.String writes them.
func ttWithout(test *testing.T, port uint16, networks []string, holes ...string) string {
	test.Helper()
	var kept, left []netip.Prefix
	for _, network := range networks {
		kept = append(kept, netip.MustParsePrefix(network))
	}
	for _, hole := range holes {
		left = append(left, netip.MustParsePrefix(hole))
	}
	destinations := unmapped(kept).Difference(unmapped(left)).Prefixes()
	if len(destinations) == 0 || len(destinations) > refusedLimit {
		test.Fatalf("%d networks left of %v without %v", len(destinations), networks, holes)
	}
	return rule.Rule{Network: rule.TCP, Ports: []rule.PortRange{{First: port, Last: port}}, Destinations: destinations}.String()[len("tcp->"):]
}

func TestRefuseFamiliesWidensWhatItLeavesOutToNameFewNetworks(test *testing.T) {
	// Forty single addresses let through, each in a /32 of its own of one /16.
	var some []string
	for i := range 40 {
		some = append(some, fmt.Sprintf("2400:%x::1", i+1))
	}
	cfg := tproxyConfig(some, config.TPROXY{}, ttNoIPv6)
	i := slices.IndexFunc(cfg.Rules, func(r rule.Rule) bool { return r.Action == rule.Reject })
	if i < 0 || len(cfg.Rules[i].Destinations) > refusedLimit {
		test.Fatalf("rules %v, want one that rejects with at most %d networks", ttRuleTexts(cfg.Rules), refusedLimit)
	}
	for dst, want := range map[string]rule.Action{
		"[2400:1::1]:443": rule.Pass, "[2400:28::1]:443": rule.Pass,
		// The rest of the /32 of an address let through is captured, and refused by the entry.
		"[2400:1::2]:443":  rule.Capture,
		"[2400:29::1]:443": rule.Reject, "[2606:4700::1]:443": rule.Reject,
	} {
		if got := ttDecide(cfg, rule.TCP, dst); got != want {
			test.Errorf("tcp to %s: %v, want %v", dst, got, want)
		}
	}
	ttAssertSystemRejects(test, cfg, tproxyConfig(some, config.TPROXY{}, config.IP{}), "IPv6")

	// Too many of them all over the Internet: the entry refuses the connections as it did.
	var many []string
	for i := range 300 {
		many = append(many, fmt.Sprintf("2%03x::1", i*2))
	}
	cfg = tproxyConfig(many, config.TPROXY{}, ttNoIPv6)
	if got, want := ttRuleTexts(cfg.Rules), ttRuleTexts(tproxyConfig(many, config.TPROXY{}, config.IP{}).Rules); !slices.Equal(got, want) {
		test.Fatalf("rules %q, want %q", got, want)
	}
}

func TestTPROXYOpensAndExplainsWithTheFamiliesOfTheConfig(test *testing.T) {
	fake := &ttTPROXY{}
	conf := &config.Config{Rules: []config.Rule{ttTUNRule("alpha", 0)}, IP: ttNoIPv6, Compatibility: ttTailscaleOn}
	app := ttNewTPROXYApp(test, conf, fake)
	ttStart(test, app)
	app.selectTPROXY("alpha")
	running := func(status api.Status) bool { return status.Rules[0].Running && status.Rules[0].TProxy == "tt-pf" }
	ttWaitStatus(test, app, running)
	refusal := "reject:tcp->[2000::/3]:1..52,[2000::/3]:54..65535"
	if got := ttRuleTexts(fake.request(0).Rules); !slices.Contains(got, refusal) {
		test.Fatalf("opened TPROXY with the rules %q, want %q among them", got, refusal)
	}
	explained, err := app.ExplainTPROXY(conf.TPROXY)
	if err != nil {
		test.Fatal(err)
	}
	if !slices.ContainsFunc(explained.Rules, func(r api.TPROXYRule) bool {
		return r.Rule.Rule == refusal && r.Action == "reject" && slices.Equal(r.Families, []string{"IPv6"})
	}) {
		test.Fatalf("ExplainTPROXY rules %+v, want %q refused for IPv6", explained.Rules, refusal)
	}

	// With both families again, the capture opens again without the rule.
	conf.Capture = config.Capture{Mode: config.CaptureTPROXY, Rule: "alpha"}
	conf.IP = config.IP{}
	ttSaveAndReload(test, app, conf)
	ttWaitUntil(test, "the capture to reopen", func() bool {
		runs, _, _ := fake.counts()
		return runs >= 2
	})
	ttWaitStatus(test, app, running)
	if got := ttRuleTexts(fake.request(1).Rules); slices.Contains(got, refusal) {
		test.Fatalf("reopened TPROXY with the rules %q, want %q no longer among them", got, refusal)
	}
	explained, err = app.ExplainTPROXY(conf.TPROXY)
	if err != nil {
		test.Fatal(err)
	}
	if slices.ContainsFunc(explained.Rules, func(r api.TPROXYRule) bool { return r.Action == "reject" }) {
		test.Fatalf("ExplainTPROXY rules %+v, want none refused", explained.Rules)
	}
}
