package proxy

import (
	"context"
	"net"

	"github.com/wzshiming/netflow"
)

// clientContext is ctx carrying the address of conn's client, as netflow.WithClientAddr carries it, the context a
// server serves conn with, so the dials made for conn are attributed to its client as those of a captured flow are.
func clientContext(ctx context.Context, conn net.Conn) context.Context {
	return netflow.WithClientAddr(ctx, conn.RemoteAddr())
}
