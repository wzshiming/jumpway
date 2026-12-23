package explain

import (
	"cmp"
	"net/netip"
	"runtime"
	"slices"

	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/jumpway/settings/config"
	"github.com/wzshiming/netflow/flags"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tun"
)

// The plans below are those of the packages internal/lib/capture, internal/tun and internal/tproxy of bored, which it
// does not export: how the runtime makes the rules and the device of its configuration.

// ipOffSet is the set of the runtime that holds the public addresses of the families that are off.
const ipOffSet = "ip_off"

// facts are what the captures of a configuration go by beside their own sections.
type facts struct {
	// noProxy is the no_proxy list, whose IPs and CIDRs are the set no_proxy.
	noProxy []string
	// fakeRanges are the ranges of the fake addresses, none when off.
	fakeRanges []netip.Prefix
	// tunHosts are the TUN's own addresses, none when it does not run.
	tunHosts []netip.Prefix
	// ip is the IP families the captures use.
	ip boredconfig.IP
}

// factsOf are the facts of conf, whose downloads are under dir, with the entries of capture on, whether a rule carries
// them or not.
func factsOf(conf *boredconfig.Config, capture config.Capture, dir string) facts {
	noProxy := config.NoProxy{List: conf.NoProxy.List, FromEnv: conf.NoProxy.FromEnv, FromFile: conf.NoProxy.FromFile}
	f := facts{noProxy: noProxy.GetList(dir), ip: conf.IP}
	if fake := conf.DNS.FakeIP; fake.Enabled {
		f.fakeRanges = networks(orDefault(fake.Ranges, boredconfig.Default().DNS.FakeIP.Ranges))
	}
	if capture.Uses(config.CaptureTUN) {
		f.tunHosts = config.TUNAddressHosts(conf.TUN.Addresses)
	}
	return f
}

// ruleSet parses texts, the validated rules of a capture, skipping any that does not parse, with the sets they name:
// those of sets and those the runtime fills. A rule leaves out one of the latter that is empty, see withoutSet, and one
// that a rule before it leaves unreached is left out as well, see config.Reachable.
func (f facts) ruleSet(texts []string, sets []boredconfig.NetworkSet) ([]rule.Rule, rule.Sets) {
	var rules []rule.Rule
	for _, text := range texts {
		if r, err := rule.Parse(text); err == nil {
			rules = append(rules, r)
		}
	}
	parsed := rule.Sets{}
	for _, set := range sets {
		parsed[set.Name] = networks(set.Networks)
	}
	filled := rule.Sets{
		config.NoProxySet: bypassPrefixes(f.noProxy), config.FakeIPSet: f.fakeRanges, config.TUNAddressesSet: f.tunHosts, ipOffSet: ipOff(f.ip),
	}
	for name, prefixes := range filled {
		delete(parsed, name)
		if len(prefixes) == 0 {
			var kept []rule.Rule
			for _, r := range rules {
				if r, ok := withoutSet(r, name); ok {
					kept = append(kept, r)
				}
			}
			rules = kept
		} else if name == config.NoProxySet || name == config.FakeIPSet || namesSet(rules, name) {
			// The others are there for the rules that name them alone.
			parsed[name] = prefixes
		}
	}
	return config.Reachable(rules, parsed), parsed
}

// namesSet reports whether one of rules names the set name, as @name.
func namesSet(rules []rule.Rule, name string) bool {
	return slices.ContainsFunc(rules, func(r rule.Rule) bool {
		return slices.Contains(r.Sets, name) || slices.Contains(r.SourceSets, name)
	})
}

// withoutSet returns r without the set name among its destinations and its sources, for want of its networks, as of
// no_proxy or fake_ip; ok is false when the rule named no other destination, or no other source, which it would then
// match all.
func withoutSet(r rule.Rule, name string) (_ rule.Rule, ok bool) {
	isSet := func(set string) bool { return set == name }
	if slices.Contains(r.Sets, name) {
		r.Sets = slices.DeleteFunc(slices.Clone(r.Sets), isSet)
		if len(r.Sets) == 0 {
			if len(r.Destinations) == 0 && len(r.Domains) == 0 && !r.Local {
				return r, false
			}
			r.Sets = nil
		}
	}
	if slices.Contains(r.SourceSets, name) {
		r.SourceSets = slices.DeleteFunc(slices.Clone(r.SourceSets), isSet)
		if len(r.SourceSets) == 0 {
			if len(r.Sources) == 0 {
				return r, false
			}
			r.SourceSets = nil
		}
	}
	return r, true
}

// ipOff are the public networks of the families that are off.
func ipOff(families boredconfig.IP) []netip.Prefix {
	var off []netip.Prefix
	if !families.IPv4.IsEnabled() {
		off = append(off, config.PublicPrefixes(false)...)
	}
	if !families.IPv6.IsEnabled() {
		off = append(off, config.PublicPrefixes(true)...)
	}
	return off
}

// bypassPrefixes keeps the entries of a no_proxy list that are IPs or CIDRs.
func bypassPrefixes(list []string) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, entry := range list {
		if prefix, err := flags.ParsePrefix(entry); err == nil {
			prefixes = append(prefixes, prefix)
		}
	}
	return prefixes
}

// networks parses each IP or CIDR of a validated list, skipping any that does not parse.
func networks(list []string) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, entry := range list {
		if prefix, err := config.ParseNetwork(entry); err == nil {
			prefixes = append(prefixes, prefix)
		}
	}
	return prefixes
}

// orDefault is list, or defaults when list is empty.
func orDefault(list, defaults []string) []string {
	if len(list) == 0 {
		return defaults
	}
	return list
}

// tunPlan is the device c describes, its routes those of the rules, see tun.RuleRoutes, and the rules with their sets.
func tunPlan(c boredconfig.TUN, facts facts) (tun.Config, []rule.Rule, rule.Sets) {
	rules, sets := facts.ruleSet(orDefault(c.Rules, boredconfig.Default().TUN.Rules), c.Sets)
	device := deviceOf(c)
	device.Routes = tun.RuleRoutes(device.Addresses, rules, sets).Prefixes()
	return device, rules, sets
}

// deviceOf is the device c describes without its routes, each unset field that of tun but the name and the MTU.
func deviceOf(c boredconfig.TUN) tun.Config {
	device := tun.DefaultConfig()
	device.Name = cmp.Or(c.Name, deviceName(runtime.GOOS))
	var addresses []netip.Prefix
	for _, text := range c.Addresses {
		// With the bits of the host, which networks masks.
		if address, err := netip.ParsePrefix(text); err == nil {
			addresses = append(addresses, address)
		}
	}
	if len(addresses) != 0 {
		device.Addresses = addresses
	}
	device.MTU = int(cmp.Or(c.MTU, boredconfig.Default().TUN.MTU))
	device.Linux.StrictRoutes = c.StrictRoutes
	return device
}

// deviceName names the TUN interface: jumpway0 and up on Linux, the JumpWay adapter on Windows.
func deviceName(goos string) string {
	if goos == "windows" {
		return "JumpWay"
	}
	return "jumpway"
}

// tproxyPlan is the TPROXY capture c describes.
func tproxyPlan(c boredconfig.TPROXY, facts facts) tproxy.Config {
	rules, sets := facts.ruleSet(orDefault(c.Rules, boredconfig.Default().TPROXY.Rules), c.Sets)
	return tproxy.Config{Backend: c.Backend, Rules: rules, Sets: sets}
}
