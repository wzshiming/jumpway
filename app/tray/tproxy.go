package tray

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"slices"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/permuteproxy"
	"github.com/wzshiming/tproxy"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
)

var serveTPROXYCapture = tunproxy.ServeTProxy

// tproxySupported reports whether this platform has a packet filter backend for the TPROXY entry.
var tproxySupported = tunSupported

// tproxyBase is the first-hop base while a TPROXY capture runs, and the listen config of direct UDP: their sockets go through escape, out of the redirection.
func tproxyBase(escape *tunproxy.Escape) (permuteproxy.Network, netflow.PacketListener) {
	return localBase{Network: localNetwork, dialer: escape, packet: escape}, escape
}

// tproxyConfig captures through the settings' backend what the settings' rules, or JumpWay's default rules, capture;
// the set no_proxy holds the IPs and CIDRs of noProxy. Without any, a rule leaves no_proxy out, see withoutNoProxy.
func tproxyConfig(noProxy []string, settings config.TPROXY) tproxy.Config {
	cfg := tproxy.Config{Backend: settings.Backend}
	set := func(name string, prefixes []netip.Prefix) {
		if cfg.Sets == nil {
			cfg.Sets = tproxy.Sets{}
		}
		cfg.Sets[name] = prefixes
	}
	for name, list := range settings.Sets {
		set(name, networks(list, config.ParseNetwork))
	}
	noProxySet := tunproxy.BypassPrefixes(noProxy)
	if len(noProxySet) != 0 {
		set(config.NoProxySet, noProxySet)
	}
	for _, text := range orDefault(settings.Rules, config.DefaultTPROXYRules) {
		rule, err := tproxy.ParseRule(text)
		if err != nil {
			continue
		}
		if len(noProxySet) == 0 {
			var ok bool
			if rule, ok = withoutNoProxy(rule); !ok {
				continue
			}
		}
		cfg.Rules = append(cfg.Rules, rule)
	}
	return cfg
}

// withoutNoProxy returns rule without the set no_proxy among its destinations and its sources, for want of no_proxy
// networks; ok is false when the rule named no other destination, or no other source, which it would then match all.
func withoutNoProxy(rule tproxy.Rule) (_ tproxy.Rule, ok bool) {
	isNoProxy := func(name string) bool { return name == config.NoProxySet }
	if slices.Contains(rule.Sets, config.NoProxySet) {
		rule.Sets = slices.DeleteFunc(slices.Clone(rule.Sets), isNoProxy)
		if len(rule.Sets) == 0 {
			if len(rule.Destinations) == 0 && len(rule.Domains) == 0 && !rule.Local {
				return rule, false
			}
			rule.Sets = nil
		}
	}
	if slices.Contains(rule.SourceSets, config.NoProxySet) {
		rule.SourceSets = slices.DeleteFunc(slices.Clone(rule.SourceSets), isNoProxy)
		if len(rule.SourceSets) == 0 {
			if len(rule.Sources) == 0 {
				return rule, false
			}
			rule.SourceSets = nil
		}
	}
	return rule, true
}

// selectTPROXY serves the TPROXY entry from the named rule, or from none when name is empty, turning the TUN entry off, and restarts the rules it moves between.
func (a *App) selectTPROXY(name string) {
	a.proxyMu.Lock()
	if a.stopped {
		a.proxyMu.Unlock()
		return
	}
	a.mu.Lock()
	previous, previousTUN := a.tproxyRule, a.tunRule
	a.tproxyRule = name
	if name != "" {
		a.tunRule = ""
	}
	a.mu.Unlock()
	// reload rebuilds the menu, which takes proxyMu again.
	a.proxyMu.Unlock()
	log.Info(i18n.TPROXY(), "rule", name)
	if err := a.reload(); errors.As(err, new(configError)) {
		// Nothing was applied, so a later reload must not pick up this selection.
		a.mu.Lock()
		a.tproxyRule, a.tunRule = previous, previousTUN
		a.mu.Unlock()
		a.updateStatus()
	}
}

// syncTPROXYSelection clears a selection whose rule is no longer enabled or local, and returns the effective one.
func (a *App) syncTPROXYSelection(rules []config.Rule) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tproxyRule == "" {
		return ""
	}
	if slices.ContainsFunc(rules, func(rule config.Rule) bool {
		return rule.Name == a.tproxyRule && !rule.Disabled && newRuleState(rule).tunCapable()
	}) {
		return a.tproxyRule
	}
	log.Info("TPROXY rule removed", "rule", a.tproxyRule)
	a.tproxyRule = ""
	return ""
}

// serveTPROXY runs the packet filter capture for the rule with run, which prompts for administrator privileges, and serves it until ctx ends; the error explains an earlier stop.
func (a *App) serveTPROXY(ctx context.Context, run func(context.Context, []string, io.Writer, tproxyelevated.RunFunc) error, rule config.Rule, state *ruleState, dialer bridge.Dialer, listen netflow.PacketListener, policy exit) error {
	udp, dns := policy.udp, policy.dns
	up := false
	cfg := tproxyConfig(policy.noProxy, policy.tproxySettings)
	err := serveTPROXYCapture(ctx, tunproxy.TProxyOptions{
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
		Log: func(line string) { log.Info(i18n.TPROXY(), "rule", rule.Name, "log", line) },
		Flows: tunproxy.Options{
			Dialer:       tunDialer{inner: dialer},
			ListenConfig: listen,
			TunnelUDP:    policy.directUDP(),
			UDPIdle:      time.Duration(udp.Idle) * time.Second,
			DNS: tunproxy.DNS{
				AsUDP: dns.Mode == config.DNSModeUDP, Server: dns.Server, Idle: time.Duration(dns.Idle) * time.Second,
				Direct: dnsDirect(cfg), DirectDialer: &a.tproxyEscape,
			},
			NoIPv4:   policy.ip.DisableIPv4,
			NoIPv6:   policy.ip.DisableIPv6,
			WrapConn: a.metrics.Rule(rule.Name).WrapConn,
			DNSReply: a.metrics.RecordDNS,
		},
	})
	if !up {
		message := i18n.TPROXYUnavailable()
		if errors.Is(err, tproxyelevated.ErrDenied) {
			message = i18n.TPROXYDenied()
		}
		return fmt.Errorf("%s: %w", message, err)
	}
	a.mu.Lock()
	state.tproxy = ""
	a.mu.Unlock()
	return fmt.Errorf("%s: %w", i18n.TPROXYUnavailable(), err)
}

// dnsDirect tells the DNS servers the rules of cfg let a TCP connection to port 53 of reach, as those of the reserved
// blocks, the machine itself and no_proxy by default: the queries captured to them are relayed over TCP from this
// machine, since the far side of the way cannot reach them, and through the way to every other server.
func dnsDirect(cfg tproxy.Config) func(netip.AddrPort) bool {
	// The rules that capture port 53 alone are those of the DNS queries themselves, such as tcp->53: they tell
	// nothing of how the server is reached.
	cfg.Rules = slices.DeleteFunc(slices.Clone(cfg.Rules), func(rule tproxy.Rule) bool {
		return rule.Action == tproxy.ActionCapture && len(rule.Ports) == 1 && rule.Ports[0].First == 53 && rule.Ports[0].Last == 53
	})
	return func(server netip.AddrPort) bool {
		addr := server.Addr().Unmap()
		traffic := tproxy.Traffic{Network: tproxy.TCP, Dst: netip.AddrPortFrom(addr, server.Port()), Local: localAddr(addr)}
		return cfg.Decide(traffic) == tproxy.ActionPass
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
