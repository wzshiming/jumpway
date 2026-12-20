//go:build !windows && !darwin

package tunproxy

import (
	"context"
	"net"

	tproxybypass "github.com/wzshiming/tproxy/bypass"
)

// dialMarked dials with dialer, whose Control marks the socket: the mark alone tells the socket apart here.
func dialMarked(ctx context.Context, _ tproxybypass.Mark, dialer net.Dialer, network, address string) (net.Conn, error) {
	return dialer.DialContext(ctx, network, address)
}

// listenMarked listens with config, whose Control marks the socket.
func listenMarked(ctx context.Context, _ tproxybypass.Mark, config net.ListenConfig, network, address string) (net.PacketConn, error) {
	return config.ListenPacket(ctx, network, address)
}
