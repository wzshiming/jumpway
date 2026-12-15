package jumpway

import "github.com/wzshiming/bridge"

// PacketDialer dials through Dialer and listens for datagrams through ListenPacketConfig.
type PacketDialer struct {
	bridge.Dialer
	bridge.ListenPacketConfig
}
