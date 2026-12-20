//go:build windows || darwin

package tunproxy

import (
	"context"
	"fmt"
	"net"
	"strconv"

	tproxybypass "github.com/wzshiming/tproxy/bypass"
)

// bindAttempts is how often another reserved port is tried when the one picked is taken, as package bypass of tproxy does.
const bindAttempts = 128

// dialMarked dials with dialer from a port of the reserved ports of mark, which tell the socket apart here as well as,
// on macOS, the type of service its Control sets. The port cannot be bound from Control: on Windows ConnectEx needs a
// socket that is bound already.
func dialMarked(ctx context.Context, mark tproxybypass.Mark, dialer net.Dialer, network, address string) (net.Conn, error) {
	var err error
	for range bindAttempts {
		dialer.LocalAddr = mark.LocalAddr(network)
		var conn net.Conn
		if conn, err = dialer.DialContext(ctx, network, address); err == nil {
			return conn, nil
		}
		if !portTaken(err) {
			return nil, err
		}
	}
	ports := mark.OrDefault().Ports
	return nil, fmt.Errorf("bypass: bind a local port between %d and %d: %w", ports.First, ports.Last, err)
}

// listenMarked opens a packet socket with config on a port of the reserved ports of mark, unless address names a port.
func listenMarked(ctx context.Context, mark tproxybypass.Mark, config net.ListenConfig, network, address string) (net.PacketConn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if port != "" && port != "0" {
		return config.ListenPacket(ctx, network, address)
	}
	for range bindAttempts {
		local, ok := mark.LocalAddr(network).(*net.UDPAddr)
		if !ok {
			return config.ListenPacket(ctx, network, address)
		}
		var conn net.PacketConn
		if conn, err = config.ListenPacket(ctx, network, net.JoinHostPort(host, strconv.Itoa(local.Port))); err == nil {
			return conn, nil
		}
		if !portTaken(err) {
			return nil, err
		}
	}
	ports := mark.OrDefault().Ports
	return nil, fmt.Errorf("bypass: bind a local port between %d and %d: %w", ports.First, ports.Last, err)
}
