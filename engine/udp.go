package engine

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/udp"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/permuteproxy"
	"github.com/wzshiming/tun/bypass"
)

// localNetwork reaches the networks of this machine by name, as cmd runs the commands of cmd: and nc: hops.
var localNetwork = chain.Local

// directBase is the first-hop base without a TUN; its net.Dialer connects a udp conn to its peer, as chain.Local does not.
var directBase permuteproxy.Network = localBase{Network: localNetwork, dialer: &net.Dialer{}, packet: localNetwork}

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

// newDirectUDP gives each UDP session one socket, bound outside the TUN when its first destination is among the routes
// routes returns then.
var newDirectUDP = func(routes func() netset.Prefixes) netflow.PacketListener {
	return bypass.NewPacketListener(routes)
}

// newUDPListenConfig opens the sockets of rule's UDP sessions by policy's udp options: through dialer, its TCP
// dialer, for mode proxy; from policy's base for mode direct or without a way, accounted by account unless nil; or none.
// captured tells the sessions a TUN or TPROXY entry captures from those of the rule's SOCKS5 listener.
func newUDPListenConfig(rule config.Rule, policy exit, dialer bridge.Dialer, account func(context.Context, net.PacketConn) net.PacketConn, captured bool) netflow.PacketListener {
	options := policy.udp
	idle := time.Duration(options.Idle) * time.Second
	// A rule whose routes send some destinations elsewhere dials each one through them, even without a way of its own.
	routed := policy.route.routed(rule.Forward)
	switch {
	case options.Mode == config.UDPModeBlock:
		return udpBlocked(rule.Name)
	case options.Mode == config.UDPModeDirect || rule.Forward.Target() == "" && len(rule.Forward.Way) == 0 && !routed:
		if options.NAT == config.NATSymmetric {
			return udpListenConfig{PacketListener: udp.Proxied(policy.base, udp.ProxiedOptions{Symmetric: true, IdleTimeout: idle}), account: account}
		}
		return udpListenConfig{PacketListener: policy.directUDP(), account: account}
	case rule.Forward.Target() != "":
		return udpUnsupported(rule.Name)
	}
	// buildDialer shunts these rules per destination, so by default their UDP stays symmetric to follow it. Any
	// no_proxy entry can match the destination of a SOCKS5 association, a domain as an IP; a captured flow's is an IP.
	shunted := len(policy.noProxy) != 0
	if captured {
		shunted = noProxyMatchesCaptured(policy.noProxy)
	}
	symmetric := options.NAT == config.NATSymmetric ||
		options.NAT == "" && (chain.OnlyProxy != nil || chain.NoProxy != nil || shunted || routed)
	return udpListenConfig{PacketListener: udp.Proxied(dialer, udp.ProxiedOptions{Symmetric: symmetric, IdleTimeout: idle})}
}

// directUDP opens the sockets of direct UDP sessions: policy's own while a TPROXY capture runs, else one per session bound out of the TUN's routes.
func (policy exit) directUDP() netflow.PacketListener {
	if policy.packet != nil {
		return policy.packet
	}
	routes := policy.routes
	if routes == nil {
		routes = func() netset.Prefixes { return netset.Prefixes{} }
	}
	return newDirectUDP(routes)
}

// noProxyMatchesCaptured reports whether a "*" or IP:port no_proxy entry can match a captured address.
func noProxyMatchesCaptured(list []string) bool {
	return slices.ContainsFunc(list, func(entry string) bool {
		entry = strings.TrimSpace(entry)
		if entry == "*" {
			return true
		}
		if strings.Contains(entry, "/") {
			return false
		}
		host, _, err := net.SplitHostPort(entry)
		if err != nil {
			return false
		}
		_, err = netip.ParseAddr(host)
		return err == nil
	})
}

// udpListenConfig gives each UDP session of a rule one socket from PacketListener, accounted by account unless nil.
type udpListenConfig struct {
	netflow.PacketListener
	account func(context.Context, net.PacketConn) net.PacketConn
}

// ListenPacket hands a TUN session's client to the rule, so that metrics attribute it to its process; other consumers keep theirs.
func (l udpListenConfig) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	if client := netflow.ClientAddr(ctx); client != nil {
		ctx = jumpway.WithClientAddr(ctx, client)
	}
	conn, err := l.PacketListener.ListenPacket(ctx, network, address)
	if err != nil || l.account == nil {
		return conn, err
	}
	return l.account(ctx, conn), nil
}

// udpUnsupported refuses the UDP sessions of the named rule, whose way cannot carry them.
type udpUnsupported string

func (name udpUnsupported) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	return nil, fmt.Errorf("rule %q cannot carry UDP sessions: %w", string(name), errors.ErrUnsupported)
}

// udpBlocked refuses the UDP sessions of the named rule, whose udp.mode is block, opening nothing.
type udpBlocked string

func (name udpBlocked) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	return nil, fmt.Errorf("rule %q blocks UDP", string(name))
}
