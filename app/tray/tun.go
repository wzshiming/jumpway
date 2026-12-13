package tray

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/netset"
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

// localNetwork reaches the networks of this machine by name, as cmd runs the commands of cmd: and nc: hops.
var localNetwork = chain.Local

// directBase is the first-hop base without a TUN; its net.Dialer connects a udp conn to its peer, as chain.Local does not.
var directBase permuteproxy.Network = localBase{Network: localNetwork, dialer: &net.Dialer{}, packet: localNetwork}

// bypassBase is the first-hop base while a TUN captures capture: its dials and packet sockets escape the TUN.
func bypassBase(capture []netip.Prefix) permuteproxy.Network {
	if !tunSupported {
		return directBase
	}
	return localBase{Network: localNetwork, dialer: newBypassDialer(capture), packet: newDirectUDP(capture)}
}

// localBase dials tcp and udp through dialer and opens udp sockets through packet; stream listens and every other
// network, such as cmd, go to Network.
type localBase struct {
	permuteproxy.Network
	dialer bridge.Dialer
	packet bridge.ListenPacketConfig
}

func (base localBase) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	switch network {
	case "tcp", "tcp4", "tcp6", "udp", "udp4", "udp6":
		return base.dialer.DialContext(ctx, network, address)
	}
	return base.Network.DialContext(ctx, network, address)
}

func (base localBase) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	switch network {
	case "udp", "udp4", "udp6":
		return base.packet.ListenPacket(ctx, network, address)
	}
	return base.Network.ListenPacket(ctx, network, address)
}

// selectTUN serves the TUN from the named rule, or from none when name is empty, turning the TPROXY entry off, and restarts the rules it moves between.
func (a *App) selectTUN(name string) {
	a.proxyMu.Lock()
	if a.stopped {
		a.proxyMu.Unlock()
		return
	}
	a.mu.Lock()
	previous, previousTPROXY := a.tunRule, a.tproxyRule
	a.tunRule = name
	if name != "" {
		a.tproxyRule = ""
	}
	a.mu.Unlock()
	// reload rebuilds the menu, which takes proxyMu again.
	a.proxyMu.Unlock()
	log.Info(i18n.TUN(), "rule", name)
	if err := a.reload(); errors.As(err, new(configError)) {
		// Nothing was applied, so a later reload must not pick up this selection.
		a.mu.Lock()
		a.tunRule, a.tproxyRule = previous, previousTPROXY
		a.mu.Unlock()
		a.updateStatus()
	}
}

// syncTUNSelection clears a selection whose rule is no longer enabled or TUN-capable, and returns the effective one.
func (a *App) syncTUNSelection(rules []config.Rule) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tunRule == "" {
		return ""
	}
	for _, rule := range rules {
		if rule.Name == a.tunRule && !rule.Disabled && newRuleState(rule).tunCapable() {
			return a.tunRule
		}
	}
	log.Info("TUN rule removed", "rule", a.tunRule)
	a.tunRule = ""
	return ""
}

// serveTUN opens a TUN for the rule with open and serves it until ctx ends; the error explains an earlier stop.
func (a *App) serveTUN(ctx context.Context, open func(context.Context, tun.Config) (*tun.Device, error), rule config.Rule, state *ruleState, dialer bridge.Dialer, listen netflow.PacketListener, policy exit) error {
	udp, dns := policy.udp, policy.dns
	up := false
	err := serveTUNDevice(ctx, tunproxy.Options{
		Config:       tunConfig(policy.noProxy, policy.tunSettings),
		Open:         open,
		Dialer:       tunDialer{inner: dialer},
		ListenConfig: listen,
		TunnelUDP:    policy.directUDP(),
		UDPIdle:      time.Duration(udp.Idle) * time.Second,
		DNS:          tunproxy.DNS{AsUDP: dns.Mode == config.DNSModeUDP, Server: dns.Server, Idle: time.Duration(dns.Idle) * time.Second},
		NoIPv4:       policy.ip.DisableIPv4,
		NoIPv6:       policy.ip.DisableIPv6,
		WrapConn:     a.metrics.Rule(rule.Name).WrapConn,
		DNSReply:     a.metrics.RecordDNS,
		Up: func(dev *tun.Device) {
			up = true
			for _, warning := range dev.Warnings {
				log.Warn(warning, "rule", rule.Name)
			}
			a.mu.Lock()
			state.tun = dev.Interface
			a.mu.Unlock()
			a.updateStatus()
		},
	})
	if !up {
		message := i18n.TUNUnavailable()
		if errors.Is(err, tunelevated.ErrDenied) {
			message = i18n.TUNDenied()
		}
		return fmt.Errorf("%s: %w", message, err)
	}
	a.mu.Lock()
	state.tun = ""
	a.mu.Unlock()
	return fmt.Errorf("%s: %w", i18n.TUNUnavailable(), err)
}

type tunDialer struct{ inner bridge.Dialer }

// DialContext hands the captured flow's source to the rule dialer, so that metrics attribute it to its process.
func (d tunDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return d.inner.DialContext(jumpway.WithClientAddr(ctx, netflow.ClientAddr(ctx)), network, address)
}

// tunConfig is the device settings describe, each unset field tun's default but the name, JumpWay's own, and the
// lists of destinations, JumpWay's: the TUN takes the routes less the exclusions and the no_proxy IPs and CIDRs, plus
// the inclusions, of the families of its addresses.
func tunConfig(noProxy []string, settings config.TUN) tun.Config {
	cfg := tun.DefaultConfig()
	cfg.Name = cmp.Or(settings.Name, tunName())
	if addresses := networks(settings.Addresses, netip.ParsePrefix); len(addresses) != 0 {
		cfg.Addresses = addresses
	}
	if settings.MTU != 0 {
		cfg.MTU = int(settings.MTU)
	}
	families := netset.Families(cfg.Addresses)
	routes := netset.PrefixesOf(networks(orDefault(settings.Routes, config.DefaultTUNRoutes), config.ParseNetwork)...)
	exclude := netset.PrefixesOf(networks(orDefault(settings.Exclude, config.DefaultTUNExclude), config.ParseNetwork)...)
	include := netset.PrefixesOf(networks(orDefault(settings.Include, config.DefaultTUNInclude), config.ParseNetwork)...)
	exclude = exclude.Union(netset.PrefixesOf(tunproxy.BypassPrefixes(noProxy)...))
	cfg.Routes = routes.Difference(exclude).Union(include).Intersection(families).Prefixes()
	cfg.Linux.StrictRoutes = settings.StrictRoutes
	return cfg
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
