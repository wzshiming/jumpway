package engine

import (
	"context"
	"io"
	"net"
	"net/netip"
	"slices"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/permuteproxy"
	"github.com/wzshiming/tproxy"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
)

var startTPROXYCapture = tunproxy.StartTProxy

// tproxySupported reports whether this platform has a packet filter backend for the TPROXY entry.
var tproxySupported = tunSupported

// tproxyBase is the first-hop base while a TPROXY capture runs, and the listen config of direct UDP: their sockets go through escape, out of the redirection.
func tproxyBase(escape *tproxyelevated.Escape) (permuteproxy.Network, netflow.PacketListener) {
	return localBase{Network: localNetwork, dialer: escape, packet: escape}, escape
}

// tproxyConfig captures through the settings' backend what the settings' rules, or JumpWay's default rules, capture;
// the set no_proxy holds the IPs and CIDRs of noProxy. Without any, a rule leaves no_proxy out, see withoutNoProxy.
func tproxyConfig(noProxy []string, settings config.TPROXY) tproxy.Config {
	rules, sets := captureRules(noProxy, orDefault(settings.Rules, config.DefaultTPROXYRules), settings.Sets)
	return tproxy.Config{Backend: settings.Backend, Rules: rules, Sets: sets}
}

// captureRules parses the validated rules of the TUN or the TPROXY entry, skipping any that does not parse, with the sets they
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

// selectTPROXY serves the TPROXY entry from the named rule, or from none when name is empty, turning the TUN entry off, and restarts the rules it moves between.
func (a *Engine) selectTPROXY(name string) {
	a.selectCapture(config.CaptureTPROXY, i18n.TPROXY(), name)
}

// serveTPROXY runs the packet filter capture for the rule with run, which prompts for administrator privileges, and serves it until ctx ends; the error explains an earlier stop.
// Once it is up, live has it take the rules and sets of a reload in place.
func (a *Engine) serveTPROXY(ctx context.Context, run func(context.Context, []string, io.Writer, tproxyelevated.RunFunc) error, rule config.Rule, state *ruleState, dialer bridge.Dialer, listen netflow.PacketListener, policy exit, live *liveCapture) error {
	up := false
	cfg := policy.plan.tproxy
	direct := newLiveDNSDirect(cfg.Rules, cfg.Sets)
	flows, err := a.flowOptions(ctx, rule, dialer, listen, policy, direct.match, &a.tproxyEscape)
	if err != nil {
		return captureError(false, err, tproxyelevated.ErrDenied, i18n.TPROXYUnavailable(), i18n.TPROXYDenied(), i18n.TPROXYFailed())
	}
	c, err := startTPROXYCapture(ctx, tunproxy.TProxyOptions{
		Config: cfg,
		Run:    run,
		Escape: &a.tproxyEscape,
		Up: func(backend string) {
			up = true
			a.mu.Lock()
			state.tproxy = backend
			a.mu.Unlock()
			a.updateStatus()
		},
		Log:   func(line string) { log.Info(i18n.TPROXY(), "rule", rule.Name, "log", line) },
		Flows: flows,
	})
	if err == nil {
		live.up(func(ctx context.Context, plan capturePlan) error {
			// The helper keeps the rules of before when it fails.
			if err := c.Update(ctx, plan.tproxy); err != nil {
				return err
			}
			direct.set(plan.tproxy.Rules, plan.tproxy.Sets)
			log.Info("TPROXY updated", "rule", rule.Name)
			return nil
		})
		err = c.Wait()
		live.down()
	}
	if up {
		a.mu.Lock()
		state.tproxy = ""
		a.mu.Unlock()
	}
	return captureError(up, err, tproxyelevated.ErrDenied, i18n.TPROXYUnavailable(), i18n.TPROXYDenied(), i18n.TPROXYFailed())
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

// TPROXYSupported reports whether this platform has a packet filter backend for the TPROXY entry.
func TPROXYSupported() bool { return tproxySupported }
