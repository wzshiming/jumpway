package tray

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/permuteproxy"
	"github.com/wzshiming/tun"
	"github.com/wzshiming/tun/bypass"
	"github.com/wzshiming/tun/stack"
)

var newBypassDialer = bypass.NewDialer

var serveTUNDevice = tunproxy.Serve

// tunAddresses are the TUN device's own addresses with their subnets.
var tunAddresses = []netip.Prefix{netip.MustParsePrefix("198.18.0.1/30"), netip.MustParsePrefix("fd00:6a77:7761::1/64")}

const tunMTU = 1500

// tunName names the TUN interface: jumpway0 and up on Linux, the JumpWay adapter on Windows; macOS picks a utunN.
func tunName() string {
	if runtime.GOOS == "windows" {
		return "JumpWay"
	}
	return "jumpway"
}

// tunSupported reports whether this platform can open a TUN; tun.Open returns ErrUnsupported elsewhere.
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

// selectTUN serves the TUN from the named rule, or from none when name is empty, and restarts the rules it moves between.
func (a *App) selectTUN(name string) {
	a.proxyMu.Lock()
	if a.stopped {
		a.proxyMu.Unlock()
		return
	}
	a.mu.Lock()
	previous := a.tunRule
	a.tunRule = name
	a.mu.Unlock()
	// reload rebuilds the menu, which takes proxyMu again.
	a.proxyMu.Unlock()
	log.Info(i18n.TUN(), "rule", name)
	if err := a.reload(); errors.As(err, new(configError)) {
		// Nothing was applied, so a later reload must not pick up this selection.
		a.mu.Lock()
		a.tunRule = previous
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
func (a *App) serveTUN(ctx context.Context, open func(context.Context, tun.Config) (*tun.Device, error), rule config.Rule, state *ruleState, dialer bridge.Dialer, listen stack.ListenConfig, noProxy []string) error {
	up := false
	dns := rule.Forward.DNS
	err := serveTUNDevice(ctx, tunproxy.Options{
		Config:       tunConfig(noProxy),
		Open:         open,
		Dialer:       tunDialer{inner: dialer},
		ListenConfig: listen,
		UDPIdle:      time.Duration(rule.Forward.UDP.Idle) * time.Second,
		DNS:          tunproxy.DNS{AsUDP: dns.Mode == config.DNSModeUDP, Server: dns.Server, Idle: time.Duration(dns.Idle) * time.Second},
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
		if errors.Is(err, tun.ErrDenied) {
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
	return d.inner.DialContext(jumpway.WithClientAddr(ctx, stack.ClientAddr(ctx)), network, address)
}

func tunConfig(noProxy []string) tun.Config {
	return tun.Config{Name: tunName(), Addresses: slices.Clone(tunAddresses), MTU: tunMTU, Bypass: tunproxy.BypassPrefixes(noProxy)}
}
