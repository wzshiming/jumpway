package jumpway

import (
	"context"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/bridge/config"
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
	if len(way) == 0 {
		return base, nil
	}
	var plain chain.BridgeChain
	listen, _ := base.(bridge.ListenPacketConfig)
	dialer := base
	for index := len(way) - 1; index >= 0; index-- {
		dialer = newBalancer(dialer, way[index].LB, func(ctx context.Context, previous bridge.Dialer, address string) (bridge.Dialer, error) {
			if listen != nil && isSOCKS5(address) {
				// The relay socket is opened on the previous dialer, so every SOCKS5 hop gets base's.
				previous = PacketDialer{Dialer: previous, ListenPacketConfig: listen}
			}
			hop, err := plain.BridgeChainWithConfig(ctx, previous, config.Node{LB: []string{address}})
			if err != nil {
				return nil, err
			}
			if wrap != nil {
				hop = wrap(index, address, hop)
			}
			return hop, nil
		})
	}
	return dialer, nil
}
