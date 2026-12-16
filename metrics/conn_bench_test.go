package metrics

import (
	"context"
	"net"
	"testing"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
)

// This benchmark uses only the exported API, so that CI runs it on the base of a pull request as well, to compare.

// benchConn reads and writes nothing, at once: what the counting costs alone.
type benchConn struct{ net.Conn }

func (benchConn) Read(p []byte) (int, error)  { return len(p), nil }
func (benchConn) Write(p []byte) (int, error) { return len(p), nil }
func (benchConn) Close() error                { return nil }

// BenchmarkConnTransfer is the counting of a read and a write of 16 KiB on each side of a relayed connection: the
// client's conn, which counts in the rule, and the dialed one, which counts in its target and its live connection.
// Each goroutine relays its own connection, all to one target of one rule, as the connections of a busy rule do.
func BenchmarkConnTransfer(b *testing.B) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
	rule := registry.Rule("rule")
	dialer := rule.WrapDialer(bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
		return benchConn{}, nil
	}))
	buf := make([]byte, 16<<10)
	b.SetBytes(int64(4 * len(buf)))
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		client := rule.WrapConn(benchConn{})
		defer client.Close()
		remote, err := dialer.DialContext(context.Background(), "tcp", "example.com:443")
		if err != nil {
			b.Error(err)
			return
		}
		defer remote.Close()
		for pb.Next() {
			client.Read(buf)
			remote.Write(buf)
			remote.Read(buf)
			client.Write(buf)
		}
	})
}
