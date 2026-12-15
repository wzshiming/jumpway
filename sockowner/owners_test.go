package sockowner

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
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
