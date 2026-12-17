package metrics

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/netflow"
)

// These benchmarks use only the exported API, so that CI runs them on the base of a pull request as well, to compare.

var benchPacketPeer = net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.1:443"))

// benchPacketConn reads and writes nothing, at once: what the counting costs alone.
type benchPacketConn struct{ net.PacketConn }

func (benchPacketConn) ReadFrom(p []byte) (int, net.Addr, error)  { return len(p), benchPacketPeer, nil }
func (benchPacketConn) WriteTo(p []byte, _ net.Addr) (int, error) { return len(p), nil }
func (benchPacketConn) Close() error                              { return nil }

// benchPacketSession is a UDP session of rule, from its own client port, started by a first packet to the peer.
func benchPacketSession(b *testing.B, rule *Rule, port uint16) net.PacketConn {
	client := net.UDPAddrFromAddrPort(netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port))
	conn := rule.WrapPacketConn(netflow.WithClientAddr(context.Background(), client), benchPacketConn{})
	if _, err := conn.WriteTo(nil, benchPacketPeer); err != nil {
		b.Fatal(err)
	}
	return conn
}

func benchPacketRule() *Rule {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
	return registry.Rule("rule")
}

// BenchmarkPacketTransfer is the counting of a datagram of 1500 bytes sent and one received by a UDP session. Each
// goroutine has a session of its own, all to one peer of one rule, as the sessions of a busy rule are.
func BenchmarkPacketTransfer(b *testing.B) {
	rule := benchPacketRule()
	var ports sync.Mutex
	port := uint16(50000)
	buf := make([]byte, 1500)
	b.SetBytes(int64(2 * len(buf)))
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		ports.Lock()
		port++
		conn := benchPacketSession(b, rule, port)
		ports.Unlock()
		defer conn.Close()
		read := make([]byte, len(buf))
		for pb.Next() {
			conn.WriteTo(buf, benchPacketPeer)
			conn.ReadFrom(read)
		}
	})
}

// BenchmarkPacketTransferDuplex is the counting of a datagram of 1500 bytes sent and one received by one UDP session
// at once, by a goroutine each, as a relay sends and receives.
func BenchmarkPacketTransferDuplex(b *testing.B) {
	conn := benchPacketSession(b, benchPacketRule(), 50000)
	defer conn.Close()
	buf := make([]byte, 1500)
	read := make([]byte, len(buf))
	b.SetBytes(int64(2 * len(buf)))
	b.ReportAllocs()
	b.ResetTimer()
	var wg sync.WaitGroup
	wg.Go(func() {
		for range b.N {
			conn.ReadFrom(read)
		}
	})
	for range b.N {
		conn.WriteTo(buf, benchPacketPeer)
	}
	wg.Wait()
}
