// Package captureshare shares the traffic out between the entries of the transparent proxy, TUN and TPROXY, as the
// interfaces show and change it: it writes a share out as the mode and the rules of the entries, the configuration of
// the runtime, reads one back from them, and tells what each rule decides.
package captureshare

import (
	"github.com/wzshiming/bored"
	"net/netip"
	"slices"

	"github.com/wzshiming/jumpway/settings/config"
	"github.com/wzshiming/jumpway/settings/plugin"
	"github.com/wzshiming/netflow/rule"
)

// Assign is a share of the traffic between the entries of the transparent proxy, tun or tproxy: the TCP and the UDP
// of each IP family, and the DNS, the TCP and UDP of port 53 of both families, which follows the entry of its network
// and family when empty. It is no setting: ComposeRules writes it out as the rules of the entries and the mode that
// runs them, which the config then holds as any rules, see Capture; MatchAssign reads it back from them.
type Assign struct {
	TCP4 string `json:"tcp4"`
	TCP6 string `json:"tcp6"`
	UDP4 string `json:"udp4"`
	UDP6 string `json:"udp6"`
	DNS  string `json:"dns,omitempty"`
	// Backstop runs the TPROXY entry beside a TUN that takes every part, for what never reaches the TUN: the traffic of
	// sockets bound to another interface, and the DNS queries to a server on the LAN or the machine itself. It changes
	// nothing for a share that gives the TPROXY entry a part, which captures these as well.
	Backstop bool `json:"backstop,omitempty"`
}

// CapturePresets are the shares the defaults of each mode make, see TUNDefaultRules and TPROXYDefaultRules.
var CapturePresets = map[string]Assign{
	config.CaptureTUN:    {TCP4: config.CaptureTUN, TCP6: config.CaptureTUN, UDP4: config.CaptureTUN, UDP6: config.CaptureTUN},
	config.CaptureTPROXY: {TCP4: config.CaptureTPROXY, TCP6: config.CaptureTPROXY, UDP4: config.CaptureTPROXY, UDP6: config.CaptureTPROXY},
	config.CaptureAuto:   {TCP4: config.CaptureTUN, TCP6: config.CaptureTUN, UDP4: config.CaptureTUN, UDP6: config.CaptureTUN, Backstop: true},
}

// Mode is the mode that runs the entries of a, see Uses.
func (a Assign) Mode() string {
	switch {
	case a.Shared():
		return config.CaptureAuto
	case a.Uses(config.CaptureTPROXY):
		return config.CaptureTPROXY
	}
	return config.CaptureTUN
}

// Valid reports whether every part of a names an entry, the DNS none as well.
func (a Assign) Valid() bool {
	entry := func(e string) bool { return e == config.CaptureTUN || e == config.CaptureTPROXY }
	return entry(a.TCP4) && entry(a.TCP6) && entry(a.UDP4) && entry(a.UDP6) && (a.DNS == "" || entry(a.DNS))
}

// ComposeRules writes a out: the mode that runs its entries, and the rules of each entry it runs, nil for the other.
// The share of the defaults of the mode is the defaults themselves, and defaults tells so; any other is the guards of
// each entry, the rules that let the parts of the other one through, see Assign.Guards, before the default rules of
// the entry: the fake addresses, the rules of plugins, then DefaultTUNRules or DefaultTPROXYRules. Only the defaults
// reject the families ip disables, see FamilyRejectRules: they follow ip, rules written out as one's own would keep
// rejecting a family turned on again, and JumpWay refuses its flows at once all the same.
func ComposeRules(a Assign, ip config.IP, plugins []plugin.Plugin) (mode string, tun, tproxy []string, defaults bool) {
	a.Backstop = a.Backstop && a.takes(config.CaptureTUN) && !a.takes(config.CaptureTPROXY)
	mode = a.Mode()
	if a == CapturePresets[mode] {
		if a.Uses(config.CaptureTUN) {
			tun = config.TUNDefaultRules(mode, plugins)
		}
		if a.Uses(config.CaptureTPROXY) {
			tproxy = config.TPROXYDefaultRules(mode, ip, plugins)
		}
		return mode, tun, tproxy, true
	}
	if a.Uses(config.CaptureTUN) {
		tun = slices.Concat(a.Guards(config.CaptureTUN), []string{config.FakeIPRule}, plugin.TUNRules(plugins), config.DefaultTUNRules)
	}
	if a.Uses(config.CaptureTPROXY) {
		tproxy = slices.Concat(a.Guards(config.CaptureTPROXY), []string{config.FakeIPRule}, plugin.TPROXYRules(plugins), config.DefaultTPROXYRules)
	}
	return mode, tun, tproxy, false
}

// MatchAssign returns the share of the traffic the transparent proxy of conf runs by, the one ComposeRules writes out
// as its mode and the rules its entries take, those of their own or the defaults; ok is false for rules of one's own
// that none writes out.
func MatchAssign(conf *config.Config, plugins []plugin.Plugin) (_ Assign, ok bool) {
	mode := conf.Capture.Mode
	if mode == "" {
		mode = config.CaptureTUN
	}
	tun := rulesOr(conf.TUN.Rules, config.TUNDefaultRules(mode, plugins))
	tproxy := rulesOr(conf.TPROXY.Rules, config.TPROXYDefaultRules(mode, conf.IP, plugins))
	// The presets first: their rules may be written out by another share as well.
	candidates := []Assign{CapturePresets[mode]}
	for _, tcp4 := range []string{config.CaptureTUN, config.CaptureTPROXY} {
		for _, tcp6 := range []string{config.CaptureTUN, config.CaptureTPROXY} {
			for _, udp4 := range []string{config.CaptureTUN, config.CaptureTPROXY} {
				for _, udp6 := range []string{config.CaptureTUN, config.CaptureTPROXY} {
					for _, dns := range []string{"", config.CaptureTUN, config.CaptureTPROXY} {
						candidates = append(candidates, Assign{TCP4: tcp4, TCP6: tcp6, UDP4: udp4, UDP6: udp6, DNS: dns})
					}
				}
			}
		}
	}
	for _, a := range candidates {
		m, t, p, _ := ComposeRules(a, conf.IP, plugins)
		if m != mode {
			continue
		}
		if (!a.Uses(config.CaptureTUN) || slices.Equal(t, tun)) && (!a.Uses(config.CaptureTPROXY) || slices.Equal(p, tproxy)) {
			return a, true
		}
	}
	return Assign{}, false
}

// dnsPort is the port of the DNS queries, which Assign.DNS shares out.
const dnsPort = 53

// Owner is the entry, tun or tproxy, that takes the traffic of network, tcp or udp, of IPv6 when is6 is set and of
// IPv4 otherwise, to port 53 when dns is set and to the other ports otherwise.
func (a Assign) Owner(network string, is6, dns bool) string {
	owner := a.TCP4
	switch {
	case network == string(rule.TCP) && is6:
		owner = a.TCP6
	case network == string(rule.UDP) && !is6:
		owner = a.UDP4
	case network == string(rule.UDP):
		owner = a.UDP6
	}
	if dns && a.DNS != "" {
		return a.DNS
	}
	return owner
}

// Uses reports whether entry runs: it takes a part of the traffic, or is the TPROXY entry behind the TUN, see Backstop.
func (a Assign) Uses(entry string) bool {
	return a.takes(entry) || entry == config.CaptureTPROXY && a.Backstop && a.takes(config.CaptureTUN)
}

// takes reports whether entry takes a part of the traffic.
func (a Assign) takes(entry string) bool {
	for _, c := range cells {
		if a.Owner(c.network, c.is6, c.dns) == entry {
			return true
		}
	}
	return false
}

// Shared reports whether both entries run.
func (a Assign) Shared() bool {
	return a.Uses(config.CaptureTUN) && a.Uses(config.CaptureTPROXY)
}

// Entries are the entries that run, tproxy before tun, the order they start in.
func (a Assign) Entries() []string {
	var entries []string
	for _, entry := range []string{config.CaptureTPROXY, config.CaptureTUN} {
		if a.Uses(entry) {
			entries = append(entries, entry)
		}
	}
	return entries
}

// cell is a part of the traffic that Assign gives an entry.
type cell struct {
	network string
	is6     bool
	dns     bool
}

var cells = []cell{
	{"tcp", false, false}, {"tcp", false, true}, {"tcp", true, false}, {"tcp", true, true},
	{"udp", false, false}, {"udp", false, true}, {"udp", true, false}, {"udp", true, true},
}

// ports are the ports of the traffic of a family and a network that an entry lets through: none, all, those but 53, or 53.
type ports int

const (
	passNone ports = iota
	passAll
	passOthers
	passDNS
)

// guard is a part of the traffic an entry lets through: of network, both without one, of family, 4 or 6, both without one, to ports.
type guard struct {
	network rule.Network
	family  int
	ports   ports
}

// Guards are the rules that let through the traffic entry does not take, before its own: none when it takes it all.
// A family it takes none of is let through whatever the traffic, as "pass->::/0", which keeps it out of the routes of
// the TUN; for the TPROXY entry a network as well as "pass:tcp", a port as "pass->53", and the ports but 53 as
// "pass->1..52,54..65535", which the packet filter lets through to the TUN, each of them only from the TUN's
// addresses, as "pass:udp<-@tun_addresses", what the system routes into the TUN. The TUN takes the whole families alone:
// what reaches it of the share of the TPROXY entry, which the packet filter missed, goes through the rule all the same.
func (a Assign) Guards(entry string) []string {
	var guards []guard
	for _, network := range []rule.Network{rule.TCP, rule.UDP} {
		var byFamily [2]ports
		for i, is6 := range []bool{false, true} {
			others := a.Owner(string(network), is6, false) != entry
			dns := a.Owner(string(network), is6, true) != entry
			switch {
			case others && dns:
				byFamily[i] = passAll
			case others:
				byFamily[i] = passOthers
			case dns:
				byFamily[i] = passDNS
			}
		}
		if byFamily[0] == byFamily[1] {
			guards = append(guards, guard{network: network, ports: byFamily[0]})
			continue
		}
		guards = append(guards, guard{network: network, family: 4, ports: byFamily[0]}, guard{network: network, family: 6, ports: byFamily[1]})
	}
	// The same part of both networks is one guard of either.
	var merged []guard
	for i, g := range guards {
		if g.ports == passNone {
			continue
		}
		if g.network == rule.UDP {
			if slices.Contains(merged, guard{network: rule.AnyNetwork, family: g.family, ports: g.ports}) {
				continue
			}
			merged = append(merged, g)
			continue
		}
		twin := guard{network: rule.UDP, family: g.family, ports: g.ports}
		if slices.Contains(guards[i+1:], twin) {
			g.network = rule.AnyNetwork
		}
		merged = append(merged, g)
	}
	// Those of every port first: they keep their family out of the routes of the TUN whatever comes after them.
	slices.SortStableFunc(merged, func(x, y guard) int {
		if (x.ports == passAll) == (y.ports == passAll) {
			return 0
		}
		if x.ports == passAll {
			return -1
		}
		return 1
	})
	texts := make([]string, 0, len(merged))
	for _, g := range merged {
		// The TUN lets through only what keeps a family out of its routes. Whatever else reaches it, the packet filter
		// did not take, as macOS pf may not on a destination the TUN routes: let through from here, it would leave
		// directly, past the proxies, so the TUN captures it by its own rules instead.
		if entry == config.CaptureTUN && (g.ports != passAll || g.network != rule.AnyNetwork) {
			continue
		}
		r := g.rule()
		// The packet filter lets through only what the system routes into the TUN, which leaves from the TUN's addresses:
		// what a socket bound elsewhere sends leaves past the TUN, and the TPROXY entry captures it by its own rules.
		if entry == config.CaptureTPROXY {
			r.SourceSets = []string{config.TUNAddressesSet}
		}
		texts = append(texts, r.String())
	}
	return texts
}

// rule is the rule that lets the traffic of g through.
func (g guard) rule() rule.Rule {
	r := rule.Rule{Action: rule.Pass, Network: g.network}
	switch g.family {
	case 4:
		r.Destinations = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}
	case 6:
		r.Destinations = []netip.Prefix{netip.MustParsePrefix("::/0")}
	}
	switch g.ports {
	case passOthers:
		r.Ports = []rule.PortRange{{First: 1, Last: dnsPort - 1}, {First: dnsPort + 1, Last: 65535}}
	case passDNS:
		r.Ports = []rule.PortRange{{First: dnsPort, Last: dnsPort}}
	}
	return r
}

// RuleRole is a rule of an entry and the parts of the traffic it decides, see DescribeRules.
type RuleRole struct {
	// Rule is the rule as written.
	Rule string `json:"rule"`
	// Source tells what the rule comes from in the defaults: fake_ip, the name of a plugin, or empty.
	Source string `json:"source,omitempty"`
	// Decides are the parts of the traffic the rule is the first to match, with what it does with them.
	Decides []PartDecision `json:"decides,omitempty"`
}

// PartDecision is what a rule does with a part of the traffic, tcp4, tcp6, udp4, udp6 or dns: capture, pass or reject.
type PartDecision struct {
	Part   string `json:"part"`
	Action string `json:"action"`
}

// partSamples are the traffic that stands for each part: to a public address, port 443 or, for the DNS, 53 of
// either network and family, from the TUN's default address of the family, as the system routes it into the TUN.
var partSamples = func() []struct {
	part    string
	traffic rule.Traffic
} {
	v4 := netip.MustParseAddr("1.1.1.1")
	v6 := netip.MustParseAddr("2606:4700:4700::1111")
	var samples []struct {
		part    string
		traffic rule.Traffic
	}
	add := func(part string, network rule.Network, addr netip.Addr, port uint16) {
		samples = append(samples, struct {
			part    string
			traffic rule.Traffic
		}{part, rule.Traffic{Network: network, Dst: netip.AddrPortFrom(addr, port), Src: netip.AddrPortFrom(tunAddressOf(addr), 50000)}})
	}
	add("tcp4", rule.TCP, v4, 443)
	add("tcp6", rule.TCP, v6, 443)
	add("udp4", rule.UDP, v4, 443)
	add("udp6", rule.UDP, v6, 443)
	for _, network := range []rule.Network{rule.UDP, rule.TCP} {
		for _, addr := range []netip.Addr{v4, v6} {
			add("dns", network, addr, dnsPort)
		}
	}
	return samples
}()

// DescribeRules tells of each of rules, those of an entry, the parts of the traffic it is the first to match, as a
// connection to a public address of the part stands for them, and what it does with them; and what it comes from in
// the defaults. A rule that matches none of them decides what is left to the machine and the networks it lets through.
func DescribeRules(rules []string, plugins []plugin.Plugin) []RuleRole {
	parsed := make([]rule.Rule, len(rules))
	ok := make([]bool, len(rules))
	for i, text := range rules {
		r, err := rule.Parse(text)
		parsed[i], ok[i] = r, err == nil
	}
	roles := make([]RuleRole, len(rules))
	for i, text := range rules {
		roles[i].Rule = text
		switch {
		case text == config.FakeIPRule:
			roles[i].Source = config.FakeIPSet
		default:
			for _, p := range plugins {
				if slices.Contains(p.TUNRules, text) || slices.Contains(p.TPROXYRules, text) {
					roles[i].Source = p.Name
					break
				}
			}
		}
	}
	for i := range parsed {
		parsed[i] = withPublicSets(withTUNAddresses(parsed[i]))
	}
	for _, sample := range partSamples {
		for i, r := range parsed {
			if !ok[i] || !r.Matches(sample.traffic) {
				continue
			}
			decision := PartDecision{Part: sample.part, Action: r.Action.String()}
			if !slices.Contains(roles[i].Decides, decision) {
				roles[i].Decides = append(roles[i].Decides, decision)
			}
			break
		}
	}
	return roles
}

// withPublicSets is r with the sets public_ipv4 and public_ipv6 of its destinations, if it names them, as their
// networks.
func withPublicSets(r rule.Rule) rule.Rule {
	public := config.PublicSets()
	var sets []string
	for _, set := range r.Sets {
		if prefixes, ok := public[set]; ok {
			r.Destinations = append(slices.Clone(r.Destinations), prefixes...)
			continue
		}
		sets = append(sets, set)
	}
	r.Sets = sets
	return r
}

// tunAddressOf is the TUN's default address of the family of addr.
func tunAddressOf(addr netip.Addr) netip.Addr {
	for _, host := range bored.TUNAddressHosts(nil) {
		if host.Addr().Is4() == addr.Is4() {
			return host.Addr()
		}
	}
	return netip.Addr{}
}

// withTUNAddresses is r with the set tun_addresses of its sources, if it names it, as the TUN's default addresses.
func withTUNAddresses(r rule.Rule) rule.Rule {
	if !slices.Contains(r.SourceSets, config.TUNAddressesSet) {
		return r
	}
	r.SourceSets = slices.DeleteFunc(slices.Clone(r.SourceSets), func(set string) bool { return set == config.TUNAddressesSet })
	if len(r.SourceSets) == 0 {
		r.SourceSets = nil
	}
	r.Sources = append(slices.Clone(r.Sources), bored.TUNAddressHosts(nil)...)
	return r
}

// rulesOr is rules, or defaults when there are none.
func rulesOr(rules, defaults []string) []string {
	if len(rules) == 0 {
		return defaults
	}
	return rules
}
