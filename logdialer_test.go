package jumpway

import (
	"context"
	"net"
	"sync/atomic"
	"testing"

	"github.com/wzshiming/bridge"
)

func TestLogDialerKeepsListenPacket(t *testing.T) {
	var listens atomic.Int32
	record := make(chan listenPacketCall, 1)
	dialer, ok := NewLogDialer(recordingDialer(&listens, record), func(context.Context, string, string) {}).(bridge.ListenPacketConfig)
	if !ok {
		t.Fatal("NewLogDialer hides the dialer's ListenPacket")
	}
	conn, err := dialer.ListenPacket(context.Background(), "udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if call := receiveCall(t, record); listens.Load() != 1 || net.PacketConn(call.conn) != conn {
		t.Fatalf("base listened %d times, first %v, want only %v", listens.Load(), call.conn, conn)
	}
}
