package tunproxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/wzshiming/jumpway/internal/testutil"
	"github.com/wzshiming/netflow"
	"golang.org/x/net/dns/dnsmessage"
)

func TestHandlerAsksUDPServersAndTruncatedRepliesAgainOverTCP(test *testing.T) {
	query, reply := testutil.DNSMessages(0x1357, dnsmessage.TypeA)
	truncated := bytes.Clone(reply[:12])
	truncated[2] |= 0x02
	binary.BigEndian.PutUint16(truncated[6:], 0)
	for _, scenario := range []struct {
		name string
		// truncate has the UDP server answer truncated, for the query to be asked again over TCP.
		truncate bool
		// listen gives DNS a ListenConfig; without it the UDP server is dialled with network udp.
		listen bool
	}{
		{name: "from a socket", listen: true},
		{name: "dialled"},
		{name: "truncated", truncate: true, listen: true},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			// UDP and TCP on one port: the TCP side answers the query asked again in full.
			packet, stream := testutil.ListenUDPAndTCP(test)
			var datagrams atomic.Int32
			go func() {
				buf := make([]byte, 4096)
				for {
					n, from, err := packet.ReadFrom(buf)
					if err != nil {
						return
					}
					datagrams.Add(1)
					answer := bytes.Clone(reply)
					if scenario.truncate {
						answer = bytes.Clone(truncated)
					}
					copy(answer, buf[:min(n, 2)])
					packet.WriteTo(answer, from)
				}
			}()
			address := packet.LocalAddr().String()
			tcpServer := &ttDNSServer{reply: reply}
			go func() {
				for {
					conn, err := stream.Accept()
					if err != nil {
						return
					}
					go tcpServer.serve(conn)
				}
			}()
			var mu sync.Mutex
			var dialed []string
			dialer := netflow.DialFunc(func(ctx context.Context, network, address string) (net.Conn, error) {
				mu.Lock()
				dialed = append(dialed, network)
				mu.Unlock()
				var direct net.Dialer
				return direct.DialContext(ctx, network, address)
			})
			options := DNS{Servers: []DNSServer{{Address: address, Protocol: DNSOverUDP}}, Dialer: dialer}
			if scenario.listen {
				options.ListenConfig = netflow.ListenPacketFunc(func(_ context.Context, network, address string) (net.PacketConn, error) {
					return net.ListenPacket(network, address)
				})
			}
			// Options.Dialer is the rule's; DNS.Dialer takes its place for the queries.
			handler := Handler(Options{Dialer: ttRecordingDialer(nil), DNS: options})
			if got := ttAsk(test, handler, "udp", ttClientAddr, query); !bytes.Equal(got, reply) {
				test.Fatalf("reply %x, want the full answer %x", got, reply)
			}
			if datagrams.Load() != 1 {
				test.Fatalf("the UDP server read %d datagrams, want the query once", datagrams.Load())
			}
			mu.Lock()
			defer mu.Unlock()
			var want []string
			if !scenario.listen {
				want = append(want, "udp")
			}
			if scenario.truncate {
				want = append(want, "tcp")
			}
			if asked := tcpServer.frames.Load() == 1; !slices.Equal(dialed, want) || asked != scenario.truncate {
				test.Fatalf("dialed %q and asked over TCP %d times, want %q", dialed, tcpServer.frames.Load(), want)
			}
		})
	}
}
