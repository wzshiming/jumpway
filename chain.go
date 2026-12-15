package jumpway

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/bridge/config"
)

// HopWrapper decorates the dialer bridge builds for one proxy URL; index is the hop's position in the way.
type HopWrapper func(index int, url string, dialer bridge.Dialer) bridge.Dialer

// NewChainDialer composes a chain with lazy per-URL wrapping.
// It does not apply chain.NewEnvDialer; callers decide whether to enable environment routing.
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

// balancer is one node of a way, choosing among its URLs as bridge's chain does: each try takes the least used URL,
// whose hop is built on first use, and a failed try counts against its URL, for up to half of the URLs and one more.
type balancer struct {
	previous  bridge.Dialer
	addresses []string
	build     bridge.BridgeFunc

	mu   sync.Mutex
	hops []bridge.Dialer
	used []uint64
}

func newBalancer(previous bridge.Dialer, addresses []string, build bridge.BridgeFunc) *balancer {
	return &balancer{
		previous:  previous,
		addresses: addresses,
		build:     build,
		hops:      make([]bridge.Dialer, len(addresses)),
		used:      make([]uint64, len(addresses)),
	}
}

func (b *balancer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return try(ctx, b, func(hop bridge.Dialer) (net.Conn, error) {
		return hop.DialContext(ctx, network, address)
	})
}

func (b *balancer) Listen(ctx context.Context, network, address string) (net.Listener, error) {
	return try(ctx, b, func(hop bridge.Dialer) (net.Listener, error) {
		listen, ok := hop.(bridge.ListenConfig)
		if !ok {
			return nil, fmt.Errorf("the previous proxy %T could not listen", hop)
		}
		return listen.Listen(ctx, network, address)
	})
}

// ListenPacket binds a datagram socket at the far side of the node, as bridge's chain does, so the hops after it
// (such as a SOCKS5 UDP association or QUIC) send their datagrams across it.
func (b *balancer) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	return try(ctx, b, func(hop bridge.Dialer) (net.PacketConn, error) {
		listen, ok := hop.(bridge.ListenPacketConfig)
		if !ok {
			return nil, fmt.Errorf("the previous proxy %T could not listen packet", hop)
		}
		return listen.ListenPacket(ctx, network, address)
	})
}

func try[T any](ctx context.Context, b *balancer, use func(hop bridge.Dialer) (T, error)) (T, error) {
	var errs []error
	for range len(b.addresses)/2 + 1 {
		index, hop, err := b.pick(ctx)
		if err == nil {
			var result T
			if result, err = use(hop); err == nil {
				return result, nil
			}
			b.mu.Lock()
			b.used[index] += 8
			b.mu.Unlock()
		}
		errs = append(errs, err)
	}
	var zero T
	return zero, errors.Join(errs...)
}

// pick takes the least used URL and its hop; a hop that fails to build counts as 16 more uses.
func (b *balancer) pick(ctx context.Context) (int, bridge.Dialer, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	index := 0
	for i, used := range b.used {
		if used < b.used[index] {
			index = i
		}
	}
	b.used[index]++
	if b.hops[index] == nil {
		hop, err := b.build(ctx, b.previous, b.addresses[index])
		if err != nil {
			b.used[index] += 16
			return index, nil, err
		}
		b.hops[index] = hop
	}
	return index, b.hops[index], nil
}

func isSOCKS5(address string) bool {
	hop, err := url.Parse(address)
	if err != nil {
		return false
	}
	switch proxyScheme(hop) {
	case "socks5", "socks5h":
		return true
	}
	return false
}

// proxyScheme is the outermost layer of a hop's scheme, the proxy protocol it speaks, as socks5 is of socks5+tls.
func proxyScheme(hop *url.URL) string {
	scheme, _, _ := strings.Cut(strings.ToLower(hop.Scheme), "+")
	return scheme
}
