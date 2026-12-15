package tray

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/permuteproxy"
	"github.com/wzshiming/tun"
	"github.com/wzshiming/tun/bypass"
	tunelevated "github.com/wzshiming/tun/elevated"
)

// newBypassDialer dials outside the TUN that routes capture.
var newBypassDialer = func(capture []netip.Prefix) bridge.Dialer {
	routes := netset.PrefixesOf(capture...)
	return bypass.NewDialer(func() netset.Prefixes { return routes })
}

var serveTUNDevice = tunproxy.Serve

// tunName names the TUN interface: jumpway0 and up on Linux, the JumpWay adapter on Windows; macOS picks a utunN.
func tunName() string {
	if runtime.GOOS == "windows" {
		return "JumpWay"
	}
	return "jumpway"
}

// tunSupported reports whether this platform can open a TUN; elevated.Open returns ErrUnsupported elsewhere.
var tunSupported = runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows"

// bypassBase is the first-hop base while a TUN captures capture: its dials and packet sockets escape the TUN.
func bypassBase(capture []netip.Prefix) permuteproxy.Network {
	if !tunSupported {
		return directBase
	}
	return localBase{Network: localNetwork, dialer: newBypassDialer(capture), packet: newDirectUDP(capture)}
}

// selectTUN serves the TUN from the named rule, or from none when name is empty, and restarts the rules it moves between.
func (a *App) selectTUN(name string) { a.selectCapture(&a.tunRule, i18n.TUN(), name) }

// syncTUNSelection clears a selection whose rule is no longer enabled or TUN-capable, and returns the effective one.
func (a *App) syncTUNSelection(rules []config.Rule) string {
	return a.syncCapture(&a.tunRule, "TUN", rules)
}

// selectCapture makes name the rule of the capture entry and reloads; a selection the config refuses is undone.
func (a *App) selectCapture(entry *string, label, name string) {
	a.proxyMu.Lock()
	if a.stopped {
		a.proxyMu.Unlock()
		return
	}
	a.mu.Lock()
	previous := *entry
	*entry = name
	a.mu.Unlock()
	// reload rebuilds the menu, which takes proxyMu again.
	a.proxyMu.Unlock()
	log.Info(label, "rule", name)
	if err := a.reload(); errors.As(err, new(configError)) {
		// Nothing was applied, so a later reload must not pick up this selection.
		a.mu.Lock()
		*entry = previous
		a.mu.Unlock()
		a.updateStatus()
	}
}

// syncCapture clears the rule of a capture entry once it is no longer enabled or local, and returns the effective one.
func (a *App) syncCapture(entry *string, label string, rules []config.Rule) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if *entry == "" {
		return ""
	}
	if slices.ContainsFunc(rules, func(rule config.Rule) bool {
		return rule.Name == *entry && !rule.Disabled && newRuleState(rule).tunCapable()
	}) {
		return *entry
	}
	log.Info(label+" rule removed", "rule", *entry)
	*entry = ""
	return ""
}

// serveTUN opens a TUN for the rule with open and serves it until ctx ends; the error explains an earlier stop.
func (a *App) serveTUN(ctx context.Context, open func(context.Context, tun.Config) (*tun.Device, error), rule config.Rule, state *ruleState, dialer bridge.Dialer, listen netflow.PacketListener, policy exit) error {
	up := false
	rules, sets := tunRules(policy.noProxy, policy.tunSettings)
	opts := a.flowOptions(rule, dialer, listen, policy, dnsDirect(rules, sets), policy.base)
	opts.Config = tunConfig(policy.noProxy, policy.tunSettings)
	opts.Rules, opts.Sets = rules, sets
	opts.Direct = tunproxy.DirectHandler(policy.base, policy.base)
	opts.Open = open
	opts.Up = func(dev *tun.Device) {
		up = true
		for _, warning := range dev.Warnings {
			log.Warn(warning, "rule", rule.Name)
		}
		a.mu.Lock()
		state.tun = dev.Interface
		a.mu.Unlock()
		a.updateStatus()
	}
	err := serveTUNDevice(ctx, opts)
	if up {
		a.mu.Lock()
		state.tun = ""
		a.mu.Unlock()
	}
	return captureError(up, err, tunelevated.ErrDenied, i18n.TUNUnavailable(), i18n.TUNDenied())
}

// flowOptions are the options of the flows a capture entry hands the rule: through its dialer, with the global udp,
// dns and ip settings, and counted in its metrics; direct tells the DNS servers queried from this machine with directDialer.
func (a *App) flowOptions(rule config.Rule, dialer bridge.Dialer, listen netflow.PacketListener, policy exit, direct func(netip.AddrPort) bool, directDialer netflow.Dialer) tunproxy.Options {
	udp, dns := policy.udp, policy.dns
	return tunproxy.Options{
		Dialer:       tunDialer{inner: dialer},
		ListenConfig: listen,
		TunnelUDP:    policy.directUDP(),
		UDPIdle:      time.Duration(udp.Idle) * time.Second,
		DNS: tunproxy.DNS{
			AsUDP: dns.Mode == config.DNSModeUDP, Server: dns.Server, Idle: time.Duration(dns.Idle) * time.Second,
			Direct: direct, DirectDialer: directDialer,
		},
		NoIPv4:   policy.ip.DisableIPv4,
		NoIPv6:   policy.ip.DisableIPv6,
		WrapConn: a.metrics.Rule(rule.Name).WrapConn,
		DNSReply: a.metrics.RecordDNS,
	}
}

// captureError explains why a capture entry stopped: it never came up, denied privileges or not, or it failed later.
func captureError(up bool, err, denied error, unavailable, deniedMessage string) error {
	if !up && errors.Is(err, denied) {
		return fmt.Errorf("%s: %w", deniedMessage, err)
	}
	return fmt.Errorf("%s: %w", unavailable, err)
}

type tunDialer struct{ inner bridge.Dialer }

// DialContext hands the captured flow's source to the rule dialer, so that metrics attribute it to its process.
func (d tunDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return d.inner.DialContext(jumpway.WithClientAddr(ctx, netflow.ClientAddr(ctx)), network, address)
}

// tunConfig is the device settings describe, each unset field tun's default but the name, JumpWay's own, and the routes
// those of the rules of tunRules, see tun.RuleRoutes: the destinations a rule may capture or reject, less those a rule
// before it lets through whatever the traffic to them is, of the families of the addresses, but the blocks no route reaches.
func tunConfig(noProxy []string, settings config.TUN) tun.Config {
	cfg := tun.DefaultConfig()
	cfg.Name = cmp.Or(settings.Name, tunName())
	if addresses := networks(settings.Addresses, netip.ParsePrefix); len(addresses) != 0 {
		cfg.Addresses = addresses
	}
	if settings.MTU != 0 {
		cfg.MTU = int(settings.MTU)
	}
	rules, sets := tunRules(noProxy, settings)
	cfg.Routes = tun.RuleRoutes(cfg.Addresses, rules, sets).Prefixes()
	cfg.Linux.StrictRoutes = settings.StrictRoutes
	return cfg
}

// tunRules are the rules the TUN decides its flows by, the settings' or JumpWay's default rules, and the sets they name,
// the set no_proxy that of the IPs and CIDRs of noProxy, see captureRules.
func tunRules(noProxy []string, settings config.TUN) ([]rule.Rule, rule.Sets) {
	return captureRules(noProxy, orDefault(settings.Rules, config.DefaultTUNRules), settings.Sets)
}

// captureRules parses the validated rules of a capture entry, skipping any that does not parse, with the sets they
// name: those of sets, and the set no_proxy of the IPs and CIDRs of noProxy. Without any, a rule leaves no_proxy out, see withoutNoProxy.
func captureRules(noProxy, texts []string, sets map[string][]string) ([]rule.Rule, rule.Sets) {
	var parsed rule.Sets
	set := func(name string, prefixes []netip.Prefix) {
		if parsed == nil {
			parsed = rule.Sets{}
		}
		parsed[name] = prefixes
	}
	for name, list := range sets {
		set(name, networks(list, config.ParseNetwork))
	}
	noProxySet := tunproxy.BypassPrefixes(noProxy)
	if len(noProxySet) != 0 {
		set(config.NoProxySet, noProxySet)
	}
	var rules []rule.Rule
	for _, text := range texts {
		r, err := rule.Parse(text)
		if err != nil {
			continue
		}
		if len(noProxySet) == 0 {
			var ok bool
			if r, ok = withoutNoProxy(r); !ok {
				continue
			}
		}
		rules = append(rules, r)
	}
	return rules, parsed
}

// withoutNoProxy returns rule without the set no_proxy among its destinations and its sources, for want of no_proxy
// networks; ok is false when the rule named no other destination, or no other source, which it would then match all.
func withoutNoProxy(r rule.Rule) (_ rule.Rule, ok bool) {
	isNoProxy := func(name string) bool { return name == config.NoProxySet }
	if slices.Contains(r.Sets, config.NoProxySet) {
		r.Sets = slices.DeleteFunc(slices.Clone(r.Sets), isNoProxy)
		if len(r.Sets) == 0 {
			if len(r.Destinations) == 0 && len(r.Domains) == 0 && !r.Local {
				return r, false
			}
			r.Sets = nil
		}
	}
	if slices.Contains(r.SourceSets, config.NoProxySet) {
		r.SourceSets = slices.DeleteFunc(slices.Clone(r.SourceSets), isNoProxy)
		if len(r.SourceSets) == 0 {
			if len(r.Sources) == 0 {
				return r, false
			}
			r.SourceSets = nil
		}
	}
	return r, true
}

// dnsDirect tells the DNS servers the rules let a TCP connection to port 53 of reach, the sets they name those of sets, as
// those of the reserved blocks, the machine itself and no_proxy by default: the queries captured to them are relayed over
// TCP from this machine, since the far side of the way cannot reach them, and through the way to every other server.
func dnsDirect(rules []rule.Rule, sets rule.Sets) func(netip.AddrPort) bool {
	// The rules that capture port 53 alone are those of the DNS queries themselves, such as tcp->53: they tell
	// nothing of how the server is reached.
	rules = slices.DeleteFunc(slices.Clone(rules), func(r rule.Rule) bool {
		return r.Action == rule.Capture && len(r.Ports) == 1 && r.Ports[0].First == 53 && r.Ports[0].Last == 53
	})
	return func(server netip.AddrPort) bool {
		addr := server.Addr().Unmap()
		traffic := rule.Traffic{Network: rule.TCP, Dst: netip.AddrPortFrom(addr, server.Port()), Local: localAddr(addr)}
		return rule.Decide(rules, sets, traffic) == rule.Pass
	}
}

// localAddr reports whether addr is an address of this machine.
func localAddr(addr netip.Addr) bool {
	if addr.IsLoopback() {
		return true
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if prefix, ok := a.(*net.IPNet); ok {
			if ip, ok := netip.AddrFromSlice(prefix.IP); ok && ip.Unmap() == addr {
				return true
			}
		}
	}
	return false
}

// orDefault is list, or defaults when list is empty.
func orDefault(list, defaults []string) []string {
	if len(list) == 0 {
		return defaults
	}
	return list
}

// tunAddresses are the addresses of the TUN that settings describe, with their subnets.
func tunAddresses(settings config.TUN) []netip.Prefix {
	return tunConfig(nil, settings).Addresses
}

// networks parses each entry of a validated list, skipping any that does not parse.
func networks(list []string, parse func(string) (netip.Prefix, error)) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, entry := range list {
		if prefix, err := parse(entry); err == nil {
			prefixes = append(prefixes, prefix)
		}
	}
	return prefixes
}
