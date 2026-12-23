package proxy

import (
	"context"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/config"
	"github.com/wzshiming/permuteproxy"
)

// HopWrapper decorates the dialer bridge builds for one proxy URL; index is the hop's position in the way.
type HopWrapper func(index int, url string, dialer bridge.Dialer) bridge.Dialer

// NewChainDialer composes a chain with lazy per-URL wrapping.
// It does not apply chain.NewEnvDialer; callers decide whether to enable environment routing.
//
// When base can ListenPacket, each SOCKS5 hop opens its UDP relay socket with base's ListenPacket, whatever hops come
// before it: only the TCP control connection goes through them. The chain's own ListenPacket binds a datagram socket
// at way[0], the node nearest the target, see balancer.ListenPacket.
func NewChainDialer(ctx context.Context, base bridge.Dialer, way []config.Node, wrap HopWrapper) (bridge.Dialer, error) {
	return ExtendChainDialer(ctx, base, base, way, nil, wrap)
}

// ExtendChainDialer composes way after trunk, a chain NewChainDialer or ExtendChainDialer made on base, as if its hops
// and those of trunk were one way: the last hop of way is dialed through trunk, and the SOCKS5 hops of way open
// their UDP relay sockets with base's ListenPacket as those of trunk do. Several ways may extend one trunk, whose
// hops they then share. Without hops in way it is trunk.
//
// The hops are built on first use, and again once epoch, nil for never, changed. Those replaced, and all of them once
// ctx ended, close as soon as they carry nothing: an ssh hop would otherwise stay connected.
func ExtendChainDialer(ctx context.Context, base, trunk bridge.Dialer, way []config.Node, epoch *Epoch, wrap HopWrapper) (bridge.Dialer, error) {
	if len(way) == 0 {
		return trunk, nil
	}
	listen, _ := base.(bridge.ListenPacketConfig)
	dialer := trunk
	for index := len(way) - 1; index >= 0; index-- {
		previous := dialer
		build := func(address string) (permuteproxy.Network, error) {
			if listen != nil && isSOCKS5(address) {
				// The relay socket is opened on the previous dialer, so every SOCKS5 hop gets base's.
				return newHop(PacketDialer{Dialer: previous, ListenPacketConfig: listen}, address)
			}
			return newHop(previous, address)
		}
		var wrapHop func(string, bridge.Dialer) bridge.Dialer
		if wrap != nil {
			wrapHop = func(address string, hop bridge.Dialer) bridge.Dialer { return wrap(index, address, hop) }
		}
		dialer = newBalancer(ctx, way[index].LB, epoch, build, wrapHop)
	}
	return dialer, nil
}
