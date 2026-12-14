package jumpway

import (
	"context"
	"net"
)

type clientAddrKey struct{}

// WithClientAddr returns ctx carrying addr, the address of the client a dial is made for.
func WithClientAddr(ctx context.Context, addr net.Addr) context.Context {
	return context.WithValue(ctx, clientAddrKey{}, addr)
}

// ClientAddr is the client address WithClientAddr put in ctx, or nil.
func ClientAddr(ctx context.Context) net.Addr {
	addr, _ := ctx.Value(clientAddrKey{}).(net.Addr)
	return addr
}
