package jumpway

import (
	"context"
	"net"
)

type clientAddrKey struct{}

type clientAddr struct {
	network, address string
}

func WithClientAddr(ctx context.Context, addr net.Addr) context.Context {
	var client clientAddr
	if addr != nil {
		client = clientAddr{addr.Network(), addr.String()}
	}
	return context.WithValue(ctx, clientAddrKey{}, client)
}

func ClientAddr(ctx context.Context) string {
	client, _ := ctx.Value(clientAddrKey{}).(clientAddr)
	return client.address
}

// ClientNetwork is the network of the client address in ctx, such as "tcp" or "udp".
func ClientNetwork(ctx context.Context) string {
	client, _ := ctx.Value(clientAddrKey{}).(clientAddr)
	return client.network
}
