package jumpway

import (
	"context"
	"net"

	"github.com/wzshiming/bridge"
)

type logDialer struct {
	dialer bridge.Dialer
	log    func(ctx context.Context, network, address string)
}

// NewLogDialer logs each dial; it keeps the dialer's ListenPacket, which is not logged.
func NewLogDialer(dialer bridge.Dialer, log func(ctx context.Context, network, address string)) bridge.Dialer {
	if log == nil {
		return dialer
	}
	logged := &logDialer{
		dialer: dialer,
		log:    log,
	}
	if listen, ok := dialer.(bridge.ListenPacketConfig); ok {
		return PacketDialer{Dialer: logged, ListenPacketConfig: listen}
	}
	return logged
}

func (l *logDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	l.log(ctx, network, address)
	return l.dialer.DialContext(ctx, network, address)
}
