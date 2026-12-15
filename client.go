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

// clientContext is ctx carrying the address of conn's client, the context a server serves conn with, so the dials
// made for conn are attributed to its client.
func clientContext(ctx context.Context, conn net.Conn) context.Context {
	return WithClientAddr(ctx, conn.RemoteAddr())
}
