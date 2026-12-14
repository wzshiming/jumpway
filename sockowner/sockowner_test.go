package sockowner

import (
	"context"
	"encoding/binary"
	"errors"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// dialSelf opens a loopback TCP connection to this process and returns both ends.
func dialSelf(t *testing.T, network string) (client, server net.Conn) {
	t.Helper()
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
	client, err = dialer.DialContext(ctx, network, listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	if err := listener.(*net.TCPListener).SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	server, err = listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	return client, server
}

func addrPort(t *testing.T, address net.Addr) netip.AddrPort {
	t.Helper()
	return normalize(netip.MustParseAddrPort(address.String()))
}

func TestOwnersSelf(t *testing.T) {
	for _, network := range []string{"tcp4", "tcp6"} {
		t.Run(network, func(t *testing.T) {
			client, _ := dialSelf(t, network)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			owners, err := Owners(ctx)
			if errors.Is(err, ErrUnsupported) {
				t.Skip(err)
			}
			if err != nil {
				t.Fatal(err)
			}
			local := addrPort(t, client.LocalAddr())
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
			if errors.Is(err, ErrUnsupported) {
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

func TestLookupSelf(t *testing.T) {
	for _, network := range []string{"tcp4", "tcp6"} {
		t.Run(network, func(t *testing.T) {
			client, server := dialSelf(t, network)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			clientAddress := addrPort(t, client.LocalAddr())
			serverAddress := addrPort(t, server.LocalAddr())
			unused := netip.AddrPortFrom(serverAddress.Addr(), 1)
			for _, test := range []struct {
				name          string
				local, remote netip.AddrPort
				want          error
			}{
				{name: "client side", local: clientAddress, remote: serverAddress},
				{name: "accepted side", local: serverAddress, remote: clientAddress},
				{name: "any remote", local: clientAddress},
				{name: "mapped", local: netip.AddrPortFrom(netip.AddrFrom16(clientAddress.Addr().As16()), clientAddress.Port()), remote: serverAddress},
				{name: "wrong remote", local: clientAddress, remote: unused, want: ErrNotFound},
				{name: "no socket", local: unused, want: ErrNotFound},
				{name: "invalid", want: ErrNotFound},
			} {
				t.Run(test.name, func(t *testing.T) {
					if test.name == "mapped" && !clientAddress.Addr().Is4() {
						t.Skip("only IPv4 addresses have a mapped form")
					}
					process, err := Lookup(ctx, test.local, test.remote)
					if errors.Is(err, ErrUnsupported) {
						t.Skip(err)
					}
					if test.want != nil {
						if !errors.Is(err, test.want) {
							t.Fatalf("Lookup(%s, %s) = %+v, %v; want %v", test.local, test.remote, process, err, test.want)
						}
						return
					}
					if err != nil {
						t.Fatal(err)
					}
					if process.PID != os.Getpid() || process.Name == "" {
						t.Fatalf("Lookup(%s, %s) = %+v, want PID %d and nonempty name", test.local, test.remote, process, os.Getpid())
					}
				})
			}
		})
	}
}

func TestLookupCanceled(t *testing.T) {
	client, server := dialSelf(t, "tcp4")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Lookup(ctx, addrPort(t, client.LocalAddr()), addrPort(t, server.LocalAddr()))
	if errors.Is(err, ErrUnsupported) {
		t.Skip(err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestErrPermission(t *testing.T) {
	if !errors.Is(ErrPermission, fs.ErrPermission) {
		t.Fatal("ErrPermission does not match fs.ErrPermission")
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
csockowner.test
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
	helper := Process{PID: 20102, Name: "Code Helper"}
	test := Process{PID: 42, Name: "sockowner.test"}
	entry := func(network, local, remote string, process Process) lsofSocket {
		var remoteAddress netip.AddrPort
		if remote != "" {
			remoteAddress = netip.MustParseAddrPort(remote)
		}
		return lsofSocket{network, socket{netip.MustParseAddrPort(local), remoteAddress}, process}
	}
	want := []lsofSocket{
		entry("tcp", "127.0.0.1:52912", "127.0.0.1:1088", helper),
		entry("tcp", "127.0.0.1:59732", "127.0.0.1:1088", helper),
		entry("tcp", "[::1]:52913", "[::1]:1088", test),
		entry("tcp", "127.0.0.1:52914", "127.0.0.1:1088", test),
		entry("udp", "0.0.0.0:5353", "", test),
		entry("udp", "[::]:5354", "", test),
		entry("udp", "127.0.0.1:52915", "127.0.0.1:53", test),
		entry("udp", "[::1]:123", "", test),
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
	entry := func(local, remote string, inode uint64) procSocket {
		return procSocket{socket{netip.MustParseAddrPort(local), netip.MustParseAddrPort(remote)}, inode}
	}
	want := []procSocket{entry("127.0.0.1:54321", "127.0.0.1:1088", 123456)}
	if got := parseProcNet(strings.NewReader(tcp), "01"); !reflect.DeepEqual(got, want) {
		t.Fatalf("tcp = %+v, want %+v", got, want)
	}
	const tcp6 = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000000000000000000001000000:D431 00000000000000000000000001000000:0440 01 00000000:00000000 00:00000000 00000000 1000 0 123458 1
   1: 0000000000000000FFFF00000100007F:D431 0000000000000000FFFF00000100007F:0440 01 00000000:00000000 00:00000000 00000000 1000 0 123459 1
`
	want = []procSocket{
		entry("[::1]:54321", "[::1]:1088", 123458),
		entry("127.0.0.1:54321", "127.0.0.1:1088", 123459),
	}
	if got := parseProcNet(strings.NewReader(tcp6), "01"); !reflect.DeepEqual(got, want) {
		t.Fatalf("tcp6 = %+v, want %+v", got, want)
	}
	const udp = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode ref pointer drops
   0: 00000000:14E9 00000000:0000 07 00000000:00000000 00:00000000 00000000 1000 0 223456 2 0000000000000000 0
   1: 0100007F:D431 0100007F:0035 01 00000000:00000000 00:00000000 00000000 1000 0 223457 2 0000000000000000 0
`
	want = []procSocket{
		entry("0.0.0.0:5353", "0.0.0.0:0", 223456),
		entry("127.0.0.1:54321", "127.0.0.1:53", 223457),
	}
	if got := parseProcNet(strings.NewReader(udp), ""); !reflect.DeepEqual(got, want) {
		t.Fatalf("udp = %+v, want %+v", got, want)
	}
}
