package testutil

import (
	"context"
	"errors"
	"go/build"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func TestImportsNoPackageOfTheModule(t *testing.T) {
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, imported := range pkg.Imports {
		if strings.HasPrefix(imported, "github.com/wzshiming/jumpway") {
			t.Errorf("testutil imports %s, want the standard library and outside modules only", imported)
		}
	}
}

func TestUDPEchoAnswersEachDatagram(t *testing.T) {
	conn, err := net.DialUDP("udp4", nil, UDPEcho(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 16)
	for _, payload := range []string{"first", "second"} {
		if _, err := conn.Write([]byte(payload)); err != nil {
			t.Fatal(err)
		}
		if n, err := conn.Read(buf); err != nil || string(buf[:n]) != payload {
			t.Fatalf("echo = %q, %v; want %q", buf[:n], err, payload)
		}
	}
}

func TestTCPEchoAnswersEachConnection(t *testing.T) {
	address := TCPEcho(t).String()
	for _, payload := range []string{"first", "second"} {
		conn, err := net.Dial("tcp", address)
		if err != nil {
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		got := make([]byte, len(payload))
		if _, err := io.WriteString(conn, payload); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(conn, got); err != nil || string(got) != payload {
			t.Fatalf("echo = %q, %v; want %q", got, err, payload)
		}
		conn.Close()
	}
}

func TestReservePortIsFreeOverTCPAndUDP(t *testing.T) {
	address := ReservePort(t)
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	listener.Close()
	packet, err := net.ListenPacket("udp", address)
	if err != nil {
		t.Fatal(err)
	}
	packet.Close()
}

func TestEventuallyReturnsOnceReady(t *testing.T) {
	var polls atomic.Int32
	Eventually(t, 5*time.Second, "the third poll", func() bool { return polls.Add(1) == 3 })
	if polls.Load() != 3 {
		t.Fatalf("polled %d times, want 3", polls.Load())
	}
}

func TestDeviceReadsInboundUntilClosed(t *testing.T) {
	device := NewDevice("tt9")
	if name, _ := device.Name(); name != "tt9" {
		t.Fatalf("Name = %q, want tt9", name)
	}
	go func() { device.Inbound <- []byte("packet") }()
	bufs, sizes := [][]byte{make([]byte, 32)}, make([]int, 1)
	if n, err := device.Read(bufs, sizes, 4); n != 1 || err != nil || string(bufs[0][4:4+sizes[0]]) != "packet" {
		t.Fatalf("Read = %d, %v, %q; want the packet at the offset", n, err, bufs[0][4:4+sizes[0]])
	}
	select {
	case <-device.Reads:
	default:
		t.Fatal("Reads is open after a Read")
	}
	if device.Closed() {
		t.Fatal("Closed before Close")
	}
	device.Close()
	if _, err := device.Read(bufs, sizes, 0); !errors.Is(err, os.ErrClosed) || !device.Closed() {
		t.Fatalf("Read after Close = %v, Closed %v; want it closed", err, device.Closed())
	}
}

func TestDNSMessagesAnswerTheQuery(t *testing.T) {
	query, reply := DNSMessages(0x1234, dnsmessage.TypeAAAA)
	var asked, answered dnsmessage.Message
	if err := asked.Unpack(query); err != nil {
		t.Fatal(err)
	}
	if err := answered.Unpack(reply); err != nil {
		t.Fatal(err)
	}
	if asked.ID != 0x1234 || answered.ID != 0x1234 || !answered.Response || len(answered.Answers) != 1 || answered.Answers[0].Header.Type != dnsmessage.TypeAAAA {
		t.Fatalf("query %+v, reply %+v; want an AAAA answered under 0x1234", asked.Header, answered)
	}
	if err := asked.Unpack(DNSQuery()); err != nil || asked.ID != 0x4242 || asked.Questions[0].Type != dnsmessage.TypeA {
		t.Fatalf("DNSQuery = %+v, %v; want example.com A under 0x4242", asked, err)
	}
}

func TestRulesParsesEachText(t *testing.T) {
	rules := Rules(t, "udp", "pass->192.0.2.0/24")
	if len(rules) != 2 {
		t.Fatalf("Rules = %v, want two", rules)
	}
}

func TestListenUDPAndTCPSharesOnePort(t *testing.T) {
	packet, stream := ListenUDPAndTCP(t)
	udp := packet.LocalAddr().(*net.UDPAddr)
	tcp := stream.Addr().(*net.TCPAddr)
	if udp.Port != tcp.Port || !udp.IP.Equal(tcp.IP) {
		t.Fatalf("UDP on %v and TCP on %v, want one address", udp, tcp)
	}
}

func TestDNSZoneAnswersOverUDPAndTCP(t *testing.T) {
	server := DNSZone(t, map[string][]netip.Addr{"app.test": {netip.MustParseAddr("192.0.2.7")}})
	for network, address := range map[string]netip.AddrPort{"udp": server.UDP, "tcp": server.TCP} {
		resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, address.String())
		}}
		addrs, err := resolver.LookupNetIP(context.Background(), "ip4", "app.test")
		if err != nil || len(addrs) != 1 || addrs[0] != netip.MustParseAddr("192.0.2.7") {
			t.Fatalf("lookup over %s = %v, %v", network, addrs, err)
		}
		if _, err := resolver.LookupNetIP(context.Background(), "ip4", "missing.test"); err == nil {
			t.Fatalf("lookup of a missing domain over %s succeeded", network)
		}
	}
	if server.Queries.Load() == 0 {
		t.Fatal("the zone counted no query")
	}
}
