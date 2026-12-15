package engine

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
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/proxy"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/permuteproxy"
	"github.com/wzshiming/tun"
	"github.com/wzshiming/tun/bypass"
	tunelevated "github.com/wzshiming/tun/elevated"
)

// newBypassDialer dials outside the TUN whose routes routes returns as they are at each dial.
var newBypassDialer = func(routes func() netset.Prefixes) bridge.Dialer {
	return bypass.NewDialer(routes)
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

// bypassBase is the first-hop base while a TUN captures the routes routes returns: its dials and packet sockets escape the TUN.
func bypassBase(routes func() netset.Prefixes) permuteproxy.Network {
	if !tunSupported {
		return directBase
	}
	return localBase{Network: localNetwork, dialer: newBypassDialer(routes), packet: newDirectUDP(routes)}
}

// selectTUN serves the TUN from the named rule, or from none when name is empty, turning the TPROXY entry off, and restarts the rules it moves between.
func (a *Engine) selectTUN(name string) { a.selectCapture(config.CaptureTUN, i18n.TUN(), name) }

// selectCapture makes name the rule of the capture entry of mode, turning the other entry off, saves the selection in
// the config, and reloads; a selection the config refuses is not saved.
func (a *Engine) selectCapture(mode, label, name string) {
	a.proxyMu.Lock()
	if a.stopped {
		a.proxyMu.Unlock()
		return
	}
	// reload tells the observer, which may take proxyMu again.
	a.proxyMu.Unlock()
	log.Info(label, "rule", name)
	conf, err := a.store.Load()
	if err == nil {
		err = config.Validate(conf)
	}
	if err != nil {
		// Nothing is saved or applied, as a reload of this config would apply nothing.
		_ = a.failReload(err)
		return
	}
	capture := conf.Capture
	switch {
	case name != "":
		capture = config.Capture{Mode: mode, Rule: name}
	case capture.Mode == mode:
		capture = config.Capture{}
	}
	if capture != conf.Capture {
		if err := a.store.SaveCapture(capture); err != nil {
			_ = a.failReload(err)
			return
		}
	}
	// A selection made again is applied again, even one its rule once could not carry.
	a.mu.Lock()
	a.dropped = config.Capture{}
	a.mu.Unlock()
	_ = a.reload()
}

// syncCapture makes the capture of the config the selection of the TUN and the TPROXY entries, and returns them. A
// selection whose rule is not enabled or runs elsewhere selects neither; once it served its entry, it stays off until
// the config's capture changes or it is selected again.
func (a *Engine) syncCapture(capture config.Capture, rules []config.Rule) (tunRule, tproxyRule string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	previous := map[string]string{config.CaptureTUN: a.tunRule, config.CaptureTPROXY: a.tproxyRule}[capture.Mode]
	a.tunRule, a.tproxyRule = "", ""
	if capture != a.dropped {
		a.dropped = config.Capture{}
	}
	if capture.Mode == "" || capture == a.dropped {
		return "", ""
	}
	label := "TUN"
	if capture.Mode == config.CaptureTPROXY {
		label = "TPROXY"
	}
	if !slices.ContainsFunc(rules, func(rule config.Rule) bool {
		return rule.Name == capture.Rule && !rule.Disabled && newRuleState(rule).tunCapable()
	}) {
		if previous == capture.Rule {
			log.Info(label+" rule removed", "rule", capture.Rule)
			a.dropped = capture
		} else {
			log.Info(label+" rule cannot carry the entry", "rule", capture.Rule)
		}
		return "", ""
	}
	switch capture.Mode {
	case config.CaptureTUN:
		a.tunRule = capture.Rule
	case config.CaptureTPROXY:
		a.tproxyRule = capture.Rule
	}
	return a.tunRule, a.tproxyRule
}

// serveTUN opens a TUN for the rule with open and serves it until ctx ends; the error explains an earlier stop.
// Once it is up, live has it take the routes and rules of a reload in place.
func (a *Engine) serveTUN(ctx context.Context, open func(context.Context, tun.Config) (*tun.Device, error), rule config.Rule, state *ruleState, dialer bridge.Dialer, listen netflow.PacketListener, policy exit, live *liveCapture) error {
	up := false
	plan := policy.plan
	direct := newLiveDNSDirect(plan.rules, plan.sets)
	opts, err := a.flowOptions(ctx, rule, dialer, listen, policy, direct.match, policy.base)
	if err != nil {
		return captureError(false, err, tunelevated.ErrDenied, i18n.TUNUnavailable(), i18n.TUNDenied(), i18n.TUNFailed())
	}
	opts.Config = plan.tun
	opts.Stack = plan.stack
	opts.Rules, opts.Sets = plan.rules, plan.sets
	opts.Direct = tunproxy.DirectHandler(policy.base, policy.base)
	opts.Open = open
	opts.Reconfigure = a.reconfigureTUN
	opts.Started = func(c *tunproxy.Capture) {
		live.up(func(ctx context.Context, plan capturePlan) error {
			warnings, err := c.Update(ctx, plan.tun, plan.rules, plan.sets)
			for _, warning := range warnings {
				log.Warn(warning, "rule", rule.Name)
			}
			if err != nil {
				return err
			}
			direct.set(plan.rules, plan.sets)
			log.Info("TUN updated", "rule", rule.Name)
			return nil
		})
	}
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
	err = serveTUNDevice(ctx, opts)
	live.down()
	if up {
		a.mu.Lock()
		state.tun = ""
		a.mu.Unlock()
	}
	return captureError(up, err, tunelevated.ErrDenied, i18n.TUNUnavailable(), i18n.TUNDenied(), i18n.TUNFailed())
}

// flowOptions are the options of the flows a capture entry hands the rule: through its dialer, with the global udp,
// dns and ip settings, and counted in its metrics; direct tells the DNS servers queried from this machine with directDialer.
// The DNS queries go through the way of dns.rule, built with ctx, or from this machine with dns.direct.
func (a *Engine) flowOptions(ctx context.Context, rule config.Rule, dialer bridge.Dialer, listen netflow.PacketListener, policy exit, direct func(netip.AddrPort) bool, directDialer netflow.Dialer) (tunproxy.Options, error) {
	udp, dns := policy.udp, policy.dns
	dnsDialer, dnsListen, err := a.dnsWay(ctx, rule, policy, directDialer)
	if err != nil {
		return tunproxy.Options{}, err
	}
	return tunproxy.Options{
		Dialer:       tunDialer{inner: dialer},
		ListenConfig: listen,
		TunnelUDP:    policy.directUDP(),
		UDPIdle:      time.Duration(udp.Idle) * time.Second,
		DNS: tunproxy.DNS{
			AsUDP: dns.Mode == config.DNSModeUDP, Servers: dnsServers(dns), Idle: time.Duration(dns.Idle) * time.Second,
			Dialer: dnsDialer, ListenConfig: dnsListen,
			Direct: direct, DirectDialer: directDialer, DirectListenConfig: policy.directUDP(),
		},
		NoIPv4:   policy.ip.DisableIPv4,
		NoIPv6:   policy.ip.DisableIPv6,
		WrapConn: a.metrics.Rule(rule.Name).WrapConn,
		DNSReply: a.metrics.RecordDNS,
	}, nil
}

// dnsWay is the dialer and the UDP listen config of the DNS queries a capture carried by rule asks: from this machine
// with dns.direct, through directDialer and the direct UDP sockets; through the way of dns.rule, built with ctx, its UDP
// as udp.mode says; or nil for those of rule itself.
func (a *Engine) dnsWay(ctx context.Context, rule config.Rule, policy exit, directDialer netflow.Dialer) (netflow.Dialer, netflow.PacketListener, error) {
	switch {
	case policy.dns.Direct:
		return directDialer, policy.directUDP(), nil
	case policy.dnsRule == nil || policy.dnsRule.Name == rule.Name:
		return nil, nil, nil
	}
	via := *policy.dnsRule
	metrics := a.metrics.Rule(via.Name)
	dialer, err := a.buildDialer(ctx, via, metrics, policy)
	if err != nil {
		return nil, nil, fmt.Errorf("dns.rule %q: %w", via.Name, err)
	}
	var account func(context.Context, net.PacketConn) net.PacketConn
	if metrics != nil {
		account = metrics.WrapPacketConn
	}
	return tunDialer{inner: dialer}, newUDPListenConfig(via, policy, dialer, account, true), nil
}

// dnsServers are the servers of dns, which Validate checked.
func dnsServers(dns config.DNS) []tunproxy.DNSServer {
	var servers []tunproxy.DNSServer
	for _, server := range dns.DNSServers() {
		servers = append(servers, tunproxy.DNSServer{Address: server.Address, Protocol: server.Protocol, ServerName: server.ServerName})
	}
	return servers
}

// captureError explains why a capture entry stopped: it never came up, denied privileges or not, or it failed later.
// captureError is err of a capture, after the message that tells what happened and how it goes on: denied when the user
// declined the privileges before the capture came up, failed when it starts again by itself, see retriesCapture,
// unavailable otherwise.
func captureError(up bool, err, denied error, unavailable, deniedMessage, failed string) error {
	switch {
	case !up && errors.Is(err, denied):
		return fmt.Errorf("%s: %w", deniedMessage, err)
	case retriesCapture(err):
		return fmt.Errorf("%s: %w", failed, err)
	}
	return fmt.Errorf("%s: %w", unavailable, err)
}

type tunDialer struct{ inner bridge.Dialer }

// DialContext hands the captured flow's source to the rule dialer, so that metrics attribute it to its process.
func (d tunDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return d.inner.DialContext(proxy.WithClientAddr(ctx, netflow.ClientAddr(ctx)), network, address)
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

// tunStack is the stack settings choose, gVisor's when they choose none.
func tunStack(settings config.TUN) tun.Stack {
	return tun.Stack(cmp.Or(settings.Stack, config.TUNStackGVisor))
}

// tunRules are the rules the TUN decides its flows by, the settings' or JumpWay's default rules, and the sets they name,
// the set no_proxy that of the IPs and CIDRs of noProxy, see captureRules.
func tunRules(noProxy []string, settings config.TUN) ([]rule.Rule, rule.Sets) {
	return captureRules(noProxy, orDefault(settings.Rules, config.DefaultTUNRules), settings.Sets)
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

// TUNSupported reports whether this platform can open the TUN of the TUN entry.
func TUNSupported() bool { return tunSupported }
