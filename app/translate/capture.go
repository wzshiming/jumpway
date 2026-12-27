package translate

import (
	"cmp"
	"maps"
	"net/netip"
	"reflect"
	"runtime"
	"slices"

	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/netflow/rule"

	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/settings/config"
	"github.com/wzshiming/jumpway/settings/plugin"
)

// TailscaleRule lets the UDP that Tailscale sends from its port through the TUN and the TPROXY, before all of their rules,
// while the compatibility option tailscale is on.
const TailscaleRule = "pass:udp<-41641"

// captureRule is the rule that carries the captures of conf; false when there is none that can: they are off then.
func captureRule(conf *config.Config) (config.Rule, bool) {
	r, ok := conf.RuleNamed(conf.Capture.Rule)
	return r, ok && !r.Disabled && r.Forward.IsProxy() && !r.Listen.Remote() && r.Listen.Virtual == ""
}

// TUNName is the name of the TUN's interface by default: jumpway0 and up on Linux, the JumpWay adapter on Windows.
func TUNName(goos string) string {
	if goos == "windows" {
		return "JumpWay"
	}
	return "jumpway"
}

// capture writes the TUN and the TPROXY entries, whose empty fields keep the defaults of bored but for the rules, which
// are those of the settings or the default ones of its mode.
func (t *translator) capture() {
	conf, plugins := t.conf, t.conf.EnabledPlugins()
	carrier, on := captureRule(conf)
	on = on && !t.WithoutCapture
	var way string
	if t.reached[carrier.Name] {
		way = t.names.WayOf(carrier.Name)
	}
	if conf.IP.DisableIPv4 {
		t.out.IP.IPv4.Enabled = new(false)
	}
	if conf.IP.DisableIPv6 {
		t.out.IP.IPv6.Enabled = new(false)
	}

	tun := &t.out.TUN
	tun.Enabled, tun.ForwardWay = on && conf.Capture.Uses(config.CaptureTUN), way
	tun.Name, tun.StrictRoutes, tun.DNS = cmp.Or(conf.TUN.Name, TUNName(runtime.GOOS)), conf.TUN.StrictRoutes, t.names.ResolverOf(conf.TUN.DNS)
	if len(conf.TUN.Addresses) != 0 {
		tun.Addresses = conf.TUN.Addresses
	}
	if conf.TUN.MTU != 0 {
		tun.MTU = conf.TUN.MTU
	}
	// The runtime has one for a TUN without a peer when it is empty.
	tun.Stack = conf.TUN.Stack
	if t.checkRules(); t.err != nil {
		return
	}
	own, defaults := passTailscale(conf.TUN.Rules, config.TUNDefaultRules(conf.Capture.Mode, plugins), plugins)
	tun.Rules, tun.Sets = captureRules("tun", own, defaults, conf.TUN.Sets, plugins)

	tproxy := &t.out.TPROXY
	tproxy.Enabled, tproxy.ForwardWay = on && conf.Capture.Uses(config.CaptureTPROXY), way
	tproxy.Backend, tproxy.DNS = conf.TPROXY.Backend, t.names.ResolverOf(conf.TPROXY.DNS)
	own, defaults = passTailscale(conf.TPROXY.Rules, config.TPROXYDefaultRules(conf.Capture.Mode, conf.IP, plugins), plugins)
	tproxy.Rules, tproxy.Sets = captureRules("tproxy", own, defaults, conf.TPROXY.Sets, plugins)

	for _, entry := range []struct {
		name string
		kind Kind
		on   bool
	}{{captureTUN, KindTUN, tun.Enabled}, {captureTPROXY, KindTPROXY, tproxy.Enabled}} {
		if entry.on {
			t.names.entries[entry.name] = Entry{Kind: entry.kind, Rule: carrier.Name}
		}
	}
}

// passTailscale puts TailscaleRule before the rules of an entry, own and defaults, when plugins has its option, unless own
// has it.
func passTailscale(own, defaults []string, plugins []plugin.Plugin) ([]string, []string) {
	if !slices.ContainsFunc(plugins, func(p plugin.Plugin) bool { return p.Name == plugin.Tailscale.Name }) {
		return own, defaults
	}
	if len(own) != 0 && !slices.ContainsFunc(own, isTailscaleRule) {
		own = slices.Concat([]string{TailscaleRule}, own)
	}
	return own, slices.Concat([]string{TailscaleRule}, defaults)
}

// isTailscaleRule tells whether text is TailscaleRule, however it is written.
func isTailscaleRule(text string) bool {
	r, err := rule.Parse(text)
	want, _ := rule.Parse(TailscaleRule)
	return err == nil && reflect.DeepEqual(r, want)
}

// captureRules are the rules of the entry section, own or else defaults, less those one before leaves unreached, which
// bored would refuse, and the sets they may name: own ones, and of those of plugins and the public addresses the named.
func captureRules(section string, own, defaults []string, sets map[string][]string, plugins []plugin.Plugin) ([]string, []boredconfig.NetworkSet) {
	texts := own
	if len(own) == 0 {
		texts = defaults
	}
	parsed, written, resolved := namedSets(texts, sets, plugins)
	if parsed == nil {
		return texts, written
	}
	reached := bored.ReachableRules(parsed, resolved)
	var rules []string
	for i, r := range parsed {
		if len(rules) < len(reached) && reflect.DeepEqual(r, reached[len(rules)]) {
			rules = append(rules, texts[i])
		} else if len(own) != 0 {
			log.Warn("Leave out a rule that one before it keeps from being reached", "entry", section, "rule", texts[i])
		}
	}
	return rules, written
}

// namedSets parses texts, to nil when one is no rule, which the check of what is translated tells, and returns the sets they
// may name, as they are written and as the runtime resolves them.
func namedSets(texts []string, sets map[string][]string, plugins []plugin.Plugin) ([]rule.Rule, []boredconfig.NetworkSet, rule.Sets) {
	known := plugin.Sets(sets, plugins)
	if known == nil {
		known = map[string][]string{}
	}
	for name, prefixes := range config.PublicSets() {
		for _, prefix := range prefixes {
			known[name] = append(known[name], prefix.String())
		}
	}
	var parsed []rule.Rule
	named := map[string]bool{}
	for _, text := range texts {
		r, err := rule.Parse(text)
		if err != nil {
			parsed = nil
			break
		}
		parsed = append(parsed, r)
		for _, name := range slices.Concat(r.Sets, r.SourceSets) {
			named[name] = true
		}
	}
	// What stands for the sets the runtime fills, as bored has it when it checks the rules.
	resolved := rule.Sets{
		config.NoProxySet: networks("100::/64"), config.FakeIPSet: networks(boredconfig.Default().DNS.FakeIP.Ranges...),
		config.TUNAddressesSet: bored.TUNAddressHosts(nil),
	}
	var written []boredconfig.NetworkSet
	for _, name := range slices.Sorted(maps.Keys(known)) {
		if _, ok := sets[name]; ok || named[name] {
			written = append(written, boredconfig.NetworkSet{Name: name, Networks: known[name]})
			resolved[name] = networks(known[name]...)
		}
	}
	return parsed, written, resolved
}

// networks parses each IP or CIDR of list, skipping any that does not parse.
func networks(list ...string) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, text := range list {
		if prefix, err := config.ParseNetwork(text); err == nil {
			prefixes = append(prefixes, prefix)
		}
	}
	return prefixes
}

// checkRules has bored check the rules of the entries as they are written, by themselves: captureRules then puts others
// before them, and leaves out those that these keep from being reached.
func (t *translator) checkRules() {
	setsOf := func(rules []string, own map[string][]string) []boredconfig.NetworkSet {
		_, sets, _ := namedSets(rules, own, t.conf.EnabledPlugins())
		return sets
	}
	tun, tproxy := t.conf.TUN, t.conf.TPROXY
	err := bored.Validate(&boredconfig.Config{
		TUN:    boredconfig.TUN{Rules: tun.Rules, Sets: setsOf(tun.Rules, tun.Sets)},
		TPROXY: boredconfig.TPROXY{Rules: tproxy.Rules, Sets: setsOf(tproxy.Rules, tproxy.Sets)},
	})
	if err != nil {
		t.fail("%s", t.names.Error(err.Error()))
	}
}
