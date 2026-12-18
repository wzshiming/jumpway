package tunproxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/internal/testutil"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/handler/dns"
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
			options := DNS{Servers: []dns.Upstream{{Network: "udp", Address: address}}, Dialer: dialer}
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

func TestHandlerSendsAQueryLostOverUDPAgain(test *testing.T) {
	query, reply := testutil.DNSMessages(0x2357, dnsmessage.TypeA)
	packet, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { packet.Close() })
	var datagrams atomic.Int32
	go func() {
		buf := make([]byte, 4096)
		for {
			n, from, err := packet.ReadFrom(buf)
			if err != nil {
				return
			}
			// The first datagram is lost on the way, as one over a lossy relay may be.
			if datagrams.Add(1) == 1 {
				continue
			}
			answer := bytes.Clone(reply)
			copy(answer, buf[:min(n, 2)])
			packet.WriteTo(answer, from)
		}
	}()
	// A SERVFAIL to the socket of the queries from elsewhere than the server, while the query awaits its reply, under
	// any ID the query may have there, is no reply.
	stray, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { stray.Close() })
	listen := netflow.ListenPacketFunc(func(_ context.Context, network, address string) (net.PacketConn, error) {
		socket, err := net.ListenPacket(network, address)
		if err == nil {
			time.AfterFunc(200*time.Millisecond, func() {
				for id := range 16 {
					forged := bytes.Clone(reply)
					binary.BigEndian.PutUint16(forged, uint16(id))
					forged[3] = forged[3]&0xf0 | byte(dnsmessage.RCodeServerFailure)
					stray.WriteTo(forged, socket.LocalAddr())
				}
			})
		}
		return socket, err
	})
	handler := Handler(Options{DNS: DNS{
		Servers:      []dns.Upstream{{Network: "udp", Address: packet.LocalAddr().String()}},
		ListenConfig: listen,
	}})
	if got := ttAsk(test, handler, "udp", ttClientAddr, query); !bytes.Equal(got, reply) {
		test.Fatalf("reply %x, want %x", got, reply)
	}
	if datagrams.Load() != 2 {
		test.Fatalf("the server read %d datagrams, want the query lost and then sent again", datagrams.Load())
	}
}

// A server asked over UDP takes its socket from the listener of its path: DNS.DirectListenConfig for a server of
// DNS.Direct, the listener of the way for the rest; a path without a listener has the server dialled with network udp.
func TestHandlerAsksEachUDPServerFromTheListenerOfItsPath(test *testing.T) {
	query, reply := testutil.DNSMessages(0x2468, dnsmessage.TypeA)
	packet, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { packet.Close() })
	go func() {
		buf := make([]byte, 4096)
		for {
			n, from, err := packet.ReadFrom(buf)
			if err != nil {
				return
			}
			answer := bytes.Clone(reply)
			copy(answer, buf[:min(n, 2)])
			packet.WriteTo(answer, from)
		}
	}()
	for _, scenario := range []struct {
		name          string
		direct        bool
		way, directly bool // whether the way and the direct path have a listener
		want          string
	}{
		{name: "direct server", direct: true, way: true, directly: true, want: "direct listen"},
		{name: "server through the way", way: true, directly: true, want: "way listen"},
		{name: "direct server without a direct listener", direct: true, way: true, want: "direct dial"},
		{name: "server through a way without a listener", directly: true, want: "way dial"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			var mu sync.Mutex
			var used []string
			record := func(path string) {
				mu.Lock()
				used = append(used, path)
				mu.Unlock()
			}
			listener := func(path string) netflow.PacketListener {
				return netflow.ListenPacketFunc(func(ctx context.Context, network, address string) (net.PacketConn, error) {
					record(path + " listen")
					var config net.ListenConfig
					return config.ListenPacket(ctx, network, address)
				})
			}
			dialer := func(path string) netflow.Dialer {
				return netflow.DialFunc(func(ctx context.Context, network, address string) (net.Conn, error) {
					record(path + " dial")
					var direct net.Dialer
					return direct.DialContext(ctx, network, address)
				})
			}
			options := DNS{
				Servers:      []dns.Upstream{{Network: "udp", Address: packet.LocalAddr().String()}},
				Dialer:       dialer("way"),
				Direct:       func(netip.AddrPort) bool { return scenario.direct },
				DirectDialer: dialer("direct"),
			}
			if scenario.way {
				options.ListenConfig = listener("way")
			}
			if scenario.directly {
				options.DirectListenConfig = listener("direct")
			}
			if got := ttAsk(test, Handler(Options{DNS: options}), "udp", ttClientAddr, query); !bytes.Equal(got, reply) {
				test.Fatalf("reply %x, want %x", got, reply)
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(used, []string{scenario.want}) {
				test.Fatalf("the server was reached by %q, want %q", used, scenario.want)
			}
		})
	}
}

// With DNS.UDP the queries are still answered, from the cache too, but the server each was sent to is asked over UDP:
// a dialled conn of network udp to that server, or a socket of the listener of the way, rather than a TCP conn.
func TestHandlerAsksTheAddressedServerOverUDP(test *testing.T) {
	query, reply := testutil.DNSMessages(0x3579, dnsmessage.TypeA)
	packet, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { packet.Close() })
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
			copy(answer, buf[:min(n, 2)])
			packet.WriteTo(answer, from)
		}
	}()
	server := packet.LocalAddr().(*net.UDPAddr)
	for _, listen := range []bool{false, true} {
		test.Run(map[bool]string{false: "dialled", true: "from a socket"}[listen], func(test *testing.T) {
			datagrams.Store(0)
			var mu sync.Mutex
			var asked []string
			// Every server dialled is the one listening here, the query sent to 192.0.2.1:53 as ttAsk sends it.
			dialer := netflow.DialFunc(func(ctx context.Context, network, address string) (net.Conn, error) {
				mu.Lock()
				asked = append(asked, "dial "+network+" "+address)
				mu.Unlock()
				var direct net.Dialer
				return direct.DialContext(ctx, network, server.String())
			})
			opts := Options{Dialer: dialer, DNS: DNS{UDP: true}}
			if listen {
				opts.ListenConfig = netflow.ListenPacketFunc(func(ctx context.Context, network, address string) (net.PacketConn, error) {
					mu.Lock()
					asked = append(asked, "listen "+network+" "+address)
					mu.Unlock()
					socket, err := net.ListenPacket(network, address)
					if err != nil {
						return nil, err
					}
					return ttRedirectedPacketConn{PacketConn: socket, to: server}, nil
				})
			}
			handler := Handler(opts)
			for range 2 {
				if got := ttAsk(test, handler, "udp", ttClientAddr, query); !bytes.Equal(got, reply) {
					test.Fatalf("reply %x, want %x", got, reply)
				}
			}
			if datagrams.Load() != 1 {
				test.Fatalf("the server read %d datagrams, want the query once and its repeat answered from the cache", datagrams.Load())
			}
			want := []string{"dial udp 192.0.2.1:53"}
			if listen {
				want = []string{"listen udp4 :0"}
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(asked, want) {
				test.Fatalf("asked the server by %q, want %q", asked, want)
			}
		})
	}
}

// ttRedirectedPacketConn sends every datagram to the address to, and reads those of to as from the addressed server.
type ttRedirectedPacketConn struct {
	net.PacketConn
	to *net.UDPAddr
}

func (conn ttRedirectedPacketConn) WriteTo(b []byte, _ net.Addr) (int, error) {
	return conn.PacketConn.WriteTo(b, conn.to)
}

func (conn ttRedirectedPacketConn) ReadFrom(b []byte) (int, net.Addr, error) {
	n, _, err := conn.PacketConn.ReadFrom(b)
	return n, net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.1:53")), err
}
