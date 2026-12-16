package tunproxy

import (
	"context"
	"errors"
	"io"
	"net"

	"github.com/wzshiming/netflow"
)

type ttDial struct{ network, address, client string }

// ttRecordingDialer sends each dial, with the captured flow's client, to its channel unless full, and fails it.
type ttRecordingDialer chan ttDial

func (dials ttRecordingDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	select {
	case dials <- ttDial{network: network, address: address, client: ttClient(ctx)}:
	default:
	}
	return nil, errors.New("refused")
}

// ttRecordingListenConfig sends each packet listen, with the captured session's client, to its channel and fails it.
type ttRecordingListenConfig chan ttDial

func (listens ttRecordingListenConfig) Listen(ctx context.Context, network, address string) (net.Listener, error) {
	return nil, errors.ErrUnsupported
}

func (listens ttRecordingListenConfig) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	_, err := ttRecordingDialer(listens).DialContext(ctx, network, address)
	return nil, err
}

// ttClient is the captured flow's client in ctx, or empty.
func ttClient(ctx context.Context) string {
	if client := netflow.ClientAddr(ctx); client != nil {
		return client.String()
	}
	return ""
}

// ttPipeDialer connects every dial to a pipe whose far end reads and drops what is sent, answering nothing.
type ttPipeDialer struct{}

func (ttPipeDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	conn, far := net.Pipe()
	go func() {
		defer far.Close()
		io.Copy(io.Discard, far)
	}()
	return conn, nil
}
