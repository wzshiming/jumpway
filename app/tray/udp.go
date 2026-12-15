package tray

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/udp"
	"github.com/wzshiming/permuteproxy"
)

// localNetwork reaches the networks of this machine by name, as cmd runs the commands of cmd: and nc: hops.
var localNetwork = chain.Local

// directBase is the first-hop base; its net.Dialer connects a udp conn to its peer, as chain.Local does not.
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

// newDirectUDP gives each direct UDP session one socket of this machine.
var newDirectUDP = func() netflow.PacketListener {
	return &net.ListenConfig{}
}

// newUDPListenConfig opens the sockets of rule's UDP sessions by policy's udp options: through dialer, its TCP
// dialer, for mode proxy; from policy's base for mode direct or without a way, accounted by account unless nil; or none.
func newUDPListenConfig(rule config.Rule, policy exit, dialer bridge.Dialer, account func(context.Context, net.PacketConn) net.PacketConn) netflow.PacketListener {
	options := policy.udp
	idle := time.Duration(options.Idle) * time.Second
	switch {
	case options.Mode == config.UDPModeBlock:
		return udpBlocked(rule.Name)
	case options.Mode == config.UDPModeDirect || rule.Forward.Target() == "" && len(rule.Forward.Way) == 0:
		if options.NAT == config.NATSymmetric {
			return udpListenConfig{PacketListener: udp.Proxied(policy.base, udp.ProxiedOptions{Symmetric: true, IdleTimeout: idle}), account: account}
		}
		return udpListenConfig{PacketListener: newDirectUDP(), account: account}
	case rule.Forward.Target() != "":
		return udpUnsupported(rule.Name)
	}
	// buildDialer shunts these rules per destination, so by default their UDP stays symmetric to follow it.
	symmetric := options.NAT == config.NATSymmetric ||
		options.NAT == "" && (chain.OnlyProxy != nil || chain.NoProxy != nil || len(policy.noProxy) != 0)
	return udpListenConfig{PacketListener: udp.Proxied(dialer, udp.ProxiedOptions{Symmetric: symmetric, IdleTimeout: idle})}
}

// udpListenConfig gives each UDP session of a rule one socket from PacketListener, accounted by account unless nil.
type udpListenConfig struct {
	netflow.PacketListener
	account func(context.Context, net.PacketConn) net.PacketConn
}

func (l udpListenConfig) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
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
