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
			process := owners[local]
			if process.PID != os.Getpid() || process.Name == "" {
				t.Fatalf("owner of %s = %+v, want PID %d and nonempty name", local, process, os.Getpid())
			}
			t.Logf("owner of %s = %+v", local, process)
		})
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
n127.0.0.1:52912->127.0.0.1:1088
f22
n127.0.0.1:59732->127.0.0.1:1088
p42
csockowner.test
n[::1]:52913->[::1]:1088
n[::ffff:127.0.0.1]:52914->127.0.0.1:1088
n*:1088
ngarbage->garbage
`
	helper := Process{PID: 20102, Name: "Code Helper"}
	test := Process{PID: 42, Name: "sockowner.test"}
	entry := func(local, remote string, process Process) lsofSocket {
		return lsofSocket{socket{netip.MustParseAddrPort(local), netip.MustParseAddrPort(remote)}, process}
	}
	want := []lsofSocket{
		entry("127.0.0.1:52912", "127.0.0.1:1088", helper),
		entry("127.0.0.1:59732", "127.0.0.1:1088", helper),
		entry("[::1]:52913", "[::1]:1088", test),
		entry("127.0.0.1:52914", "127.0.0.1:1088", test),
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
	if got := parseProcNet(strings.NewReader(tcp)); !reflect.DeepEqual(got, want) {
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
	if got := parseProcNet(strings.NewReader(tcp6)); !reflect.DeepEqual(got, want) {
		t.Fatalf("tcp6 = %+v, want %+v", got, want)
	}
}
