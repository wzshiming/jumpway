package engine

import (
	"context"
	"net"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/permuteproxy"
	"github.com/wzshiming/tun/bypass"
)

// localNetwork reaches the networks of this machine by name, as cmd runs the commands of cmd: and nc: hops.
var localNetwork = chain.Local

// directBase is the first-hop base without a TUN; its net.Dialer connects a udp conn to its peer, as chain.Local does not.
var directBase permuteproxy.Network = localBase{Network: localNetwork, dialer: &net.Dialer{}, packet: localNetwork}

// dialTimeout bounds each dial of tcp or udp from this machine, the first hop of a rule: a target or a hop that drops
// the SYN would otherwise keep the dial for as long as the system tries, over two minutes on Linux, for each retry.
// The dialers of localBase use ctx for the dial alone, so the conn outlives it.
const dialTimeout = 15 * time.Second

// localBase dials tcp and udp through dialer, each within dialTimeout, and opens udp sockets through packet; stream
// listens and every other network, such as cmd, go to Network.
type localBase struct {
	permuteproxy.Network
	dialer bridge.Dialer
	packet bridge.ListenPacketConfig
}

func (base localBase) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	switch network {
	case "tcp", "tcp4", "tcp6", "udp", "udp4", "udp6":
		ctx, cancel := context.WithTimeout(ctx, dialTimeout)
		defer cancel()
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

// directUDP opens the sockets of direct UDP sessions: policy's own while a TPROXY capture runs, else one per session
// bound out of the TUN's routes, or through the block of the kill switch while it holds.
func (policy rulePolicy) directUDP() netflow.PacketListener {
	if policy.packet != nil {
		return policy.packet
	}
	routes := policy.routes
	if routes == nil {
		routes = func() netset.Prefixes { return netset.Prefixes{} }
	}
	if policy.kill != nil {
		return policy.kill.escapePackets(newDirectUDP(routes))
	}
	return newDirectUDP(routes)
}
