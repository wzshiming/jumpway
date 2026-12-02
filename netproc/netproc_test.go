package netproc

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestOwnersSelf(t *testing.T) {
	for _, network := range []string{"tcp4", "tcp6"} {
		t.Run(network, func(t *testing.T) {
			address := "127.0.0.1:0"
			if network == "tcp6" {
				address = "[::1]:0"
			}
			listener, err := net.Listen(network, address)
			if err != nil {
				if network == "tcp6" {
					t.Skip(err)
				}
				t.Fatal(err)
			}
			t.Cleanup(func() { listener.Close() })
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			t.Cleanup(cancel)
			dialer := net.Dialer{}
			conn, err := dialer.DialContext(ctx, network, listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { conn.Close() })
			if err := listener.(*net.TCPListener).SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
				t.Fatal(err)
			}
			accepted, err := listener.Accept()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { accepted.Close() })
			owners, err := Owners(ctx)
			if errors.Is(err, errors.ErrUnsupported) {
				t.Skip(err)
			}
			if err != nil {
				t.Fatal(err)
			}
			local := netip.MustParseAddrPort(conn.LocalAddr().String())
			local = netip.AddrPortFrom(local.Addr().Unmap(), local.Port())
			process := owners[Socket{"tcp", local}]
			if process.PID != os.Getpid() || process.Name == "" {
				t.Fatalf("owner of %s = %+v, want PID %d and nonempty name", local, process, os.Getpid())
			}
			t.Logf("owner of %s = %+v", local, process)
		})
	}
}

func TestOwnersSelfUDP(t *testing.T) {
	for _, test := range []struct{ network, bind, client string }{
		{"udp4", "127.0.0.1:0", "127.0.0.1"},
		{"udp4", "0.0.0.0:0", "127.0.0.1"},
		{"udp6", "[::1]:0", "::1"},
		{"udp", "[::]:0", "127.0.0.1"},
	} {
		t.Run(test.network+" "+test.bind, func(t *testing.T) {
			conn, err := net.ListenPacket(test.network, test.bind)
			if err != nil {
				if test.network != "udp4" {
					t.Skip(err)
				}
				t.Fatal(err)
			}
			t.Cleanup(func() { conn.Close() })
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			t.Cleanup(cancel)
			owners, err := Owners(ctx)
			if errors.Is(err, errors.ErrUnsupported) {
				t.Skip(err)
			}
			if err != nil {
				t.Fatal(err)
			}
			port := conn.LocalAddr().(*net.UDPAddr).Port
			local := netip.AddrPortFrom(netip.MustParseAddr(test.client), uint16(port))
			process, ok := Owner(owners, Socket{"udp", local})
			if !ok || process.PID != os.Getpid() || process.Name == "" {
				t.Fatalf("owner of udp %s = %+v, want PID %d and nonempty name", local, process, os.Getpid())
			}
			if _, ok := Owner(owners, Socket{"tcp", local}); ok {
				t.Fatalf("tcp %s has an owner, want only the udp socket known", local)
			}
		})
	}
}

func TestOwner(t *testing.T) {
	tcp := Process{PID: 1, Name: "tcp"}
	bound := Process{PID: 2, Name: "bound"}
	any4 := Process{PID: 3, Name: "any4"}
	any6 := Process{PID: 4, Name: "any6"}
	owners := map[Socket]Process{
		{"tcp", netip.MustParseAddrPort("127.0.0.1:1000")}:  tcp,
		{"udp", netip.MustParseAddrPort("198.18.0.1:2000")}: bound,
		{"udp", netip.MustParseAddrPort("0.0.0.0:2000")}:    any4,
		{"udp", netip.MustParseAddrPort("0.0.0.0:3000")}:    any4,
		{"udp", netip.MustParseAddrPort("[::]:4000")}:       any6,
	}
	for _, test := range []struct {
		socket Socket
		want   Process
	}{
		{Socket{"tcp", netip.MustParseAddrPort("127.0.0.1:1000")}, tcp},
		{Socket{"udp", netip.MustParseAddrPort("127.0.0.1:1000")}, Process{}},
		{Socket{"tcp", netip.MustParseAddrPort("127.0.0.1:3000")}, Process{}},
		{Socket{"udp", netip.MustParseAddrPort("198.18.0.1:2000")}, bound},
		{Socket{"udp", netip.MustParseAddrPort("198.18.0.1:3000")}, any4},
		{Socket{"udp", netip.MustParseAddrPort("198.18.0.1:4000")}, any6},
		{Socket{"udp", netip.MustParseAddrPort("[::1]:3000")}, Process{}},
		{Socket{"udp", netip.MustParseAddrPort("[::1]:4000")}, any6},
	} {
		if got, ok := Owner(owners, test.socket); got != test.want || ok != (test.want != Process{}) {
			t.Errorf("Owner(%+v) = %+v, %v, want %+v", test.socket, got, ok, test.want)
		}
	}
}

func TestParseLsof(t *testing.T) {
	const fixture = `p20102
cCode Helper
f21
tIPv4
PTCP
n127.0.0.1:52912->127.0.0.1:1088
f22
tIPv4
PTCP
n127.0.0.1:59732->127.0.0.1:1088
p42
cnetproc.test
f3
tIPv6
PTCP
n[::1]:52913->[::1]:1088
f4
tIPv6
PTCP
n[::ffff:127.0.0.1]:52914->127.0.0.1:1088
f5
tIPv4
PTCP
n*:1088
f6
tIPv4
PTCP
ngarbage->garbage
f7
tIPv4
PUDP
n*:5353
f8
tIPv6
PUDP
n*:5354
f9
tIPv4
PUDP
n*:*
f10
tIPv4
PUDP
n127.0.0.1:52915->127.0.0.1:53
f11
tIPv6
PUDP
n[::1]:123
`
	want := map[Socket]Process{
		{"tcp", netip.MustParseAddrPort("127.0.0.1:52912")}: {PID: 20102, Name: "Code Helper"},
		{"tcp", netip.MustParseAddrPort("127.0.0.1:59732")}: {PID: 20102, Name: "Code Helper"},
		{"tcp", netip.MustParseAddrPort("[::1]:52913")}:     {PID: 42, Name: "netproc.test"},
		{"tcp", netip.MustParseAddrPort("127.0.0.1:52914")}: {PID: 42, Name: "netproc.test"},
		{"udp", netip.MustParseAddrPort("0.0.0.0:5353")}:    {PID: 42, Name: "netproc.test"},
		{"udp", netip.MustParseAddrPort("[::]:5354")}:       {PID: 42, Name: "netproc.test"},
		{"udp", netip.MustParseAddrPort("127.0.0.1:52915")}: {PID: 42, Name: "netproc.test"},
		{"udp", netip.MustParseAddrPort("[::1]:123")}:       {PID: 42, Name: "netproc.test"},
	}
	if got := parseLsof(strings.NewReader(fixture)); !reflect.DeepEqual(got, want) {
		t.Fatalf("owners = %+v, want %+v", got, want)
	}
}

func TestParseProcNet(t *testing.T) {
	if binary.NativeEndian.Uint32([]byte{1, 0, 0, 0}) != 1 {
		t.Skip("fixtures use little-endian words")
	}
	const tcp = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:D431 0100007F:0440 01 00000000:00000000 00:00000000 00000000 1000 0 123456 1 0000000000000000 20 4 30 10 -1
   1: 0100007F:0440 00000000:0000 0A 00000000:00000000 00:00000000 00000000 1000 0 123457 1 0000000000000000 100 0 0 10 0
`
	want := map[uint64]netip.AddrPort{123456: netip.MustParseAddrPort("127.0.0.1:54321")}
	if got := parseProcNet(strings.NewReader(tcp), "01"); !reflect.DeepEqual(got, want) {
		t.Fatalf("tcp = %+v, want %+v", got, want)
	}
	const tcp6 = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000000000000000000001000000:D431 00000000000000000000000001000000:0440 01 00000000:00000000 00:00000000 00000000 1000 0 123458 1
   1: 0000000000000000FFFF00000100007F:D431 0000000000000000FFFF00000100007F:0440 01 00000000:00000000 00:00000000 00000000 1000 0 123459 1
`
	want = map[uint64]netip.AddrPort{
		123458: netip.MustParseAddrPort("[::1]:54321"),
		123459: netip.MustParseAddrPort("127.0.0.1:54321"),
	}
	if got := parseProcNet(strings.NewReader(tcp6), "01"); !reflect.DeepEqual(got, want) {
		t.Fatalf("tcp6 = %+v, want %+v", got, want)
	}
	const udp = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode ref pointer drops
   0: 00000000:14E9 00000000:0000 07 00000000:00000000 00:00000000 00000000 1000 0 223456 2 0000000000000000 0
   1: 0100007F:D431 0100007F:0035 01 00000000:00000000 00:00000000 00000000 1000 0 223457 2 0000000000000000 0
`
	want = map[uint64]netip.AddrPort{
		223456: netip.MustParseAddrPort("0.0.0.0:5353"),
		223457: netip.MustParseAddrPort("127.0.0.1:54321"),
	}
	if got := parseProcNet(strings.NewReader(udp), ""); !reflect.DeepEqual(got, want) {
		t.Fatalf("udp = %+v, want %+v", got, want)
	}
}
