package proxy

import (
	"context"
	"fmt"
	"net/url"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	"github.com/wzshiming/bridge/config"
)

// NewListenConfig listens at the far side of way, on this machine for an empty way. The first hop must be able to
// bind a listener, which a SOCKS hop cannot.
func NewListenConfig(ctx context.Context, base bridge.Dialer, way []config.Node, wrap HopWrapper) (bridge.ListenConfig, error) {
	if len(way) == 0 {
		return chain.Local, nil
	}
	for _, address := range way[0].LB {
		hop, err := url.Parse(address)
		if err != nil {
			return nil, fmt.Errorf("the first hop cannot listen: %w", err)
		}
		switch proxyScheme(hop) {
		case "socks4", "socks4a", "socks5", "socks5h":
			// SOCKS BIND accepts one connection per request and only fails at Accept time.
			return nil, fmt.Errorf("the first hop %q cannot listen: SOCKS BIND is not a listener", hop.Redacted())
		}
	}
	dialer, err := NewChainDialer(ctx, base, way, wrap)
	if err != nil {
		return nil, err
	}
	// The chain always implements Listen; hops that cannot bind fail inside Listen itself.
	listenConfig, ok := dialer.(bridge.ListenConfig)
	if !ok {
		return nil, fmt.Errorf("the first hop %T cannot listen", dialer)
	}
	return listenConfig, nil
}
