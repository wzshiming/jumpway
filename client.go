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

type localAddrKey struct{}

// WithLocalAddr returns ctx carrying addr, the local address of the client's connection a dial is made for: the address
// of the listener the client reached.
func WithLocalAddr(ctx context.Context, addr net.Addr) context.Context {
	return context.WithValue(ctx, localAddrKey{}, addr)
}

// LocalAddr is the local address WithLocalAddr put in ctx, or nil.
func LocalAddr(ctx context.Context) net.Addr {
	addr, _ := ctx.Value(localAddrKey{}).(net.Addr)
	return addr
}
