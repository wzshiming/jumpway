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

func TestLookupSelf(t *testing.T) {
	tcp, _ := dialSelf(t, "tcp4")
	udp, err := net.ListenPacket("udp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { udp.Close() })
	// A socket no process holds: the port of a listener closed again.
	closed, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()

	tcpSocket := Socket{"tcp", addrPort(t, tcp.LocalAddr())}
	// The unconnected UDP socket is asked for by an address it receives on, and found by its wildcard binding.
	udpSocket := Socket{"udp", netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), uint16(udp.LocalAddr().(*net.UDPAddr).Port))}
	closedSocket := Socket{"tcp", addrPort(t, closed.Addr())}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Twice: the second time the process is among the recent owners.
	for range 2 {
		owners, err := Lookup(ctx, []Socket{tcpSocket, udpSocket, closedSocket})
		if errors.Is(err, ErrUnsupported) {
			t.Skip(err)
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, socket := range []Socket{tcpSocket, udpSocket} {
			if process := owners[socket]; process.PID != os.Getpid() || process.Name == "" {
				t.Fatalf("owner of %+v = %+v, want PID %d and nonempty name", socket, process, os.Getpid())
			}
		}
		if process, ok := owners[closedSocket]; ok || len(owners) != 2 {
			t.Fatalf("owners = %+v, want the closed socket %+v without an owner (it has %+v)", owners, closedSocket, process)
		}
	}
}

func TestLookupNothing(t *testing.T) {
	owners, err := Lookup(context.Background(), nil)
	if errors.Is(err, ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil || len(owners) != 0 {
		t.Fatalf("Lookup(nil) = %+v, %v; want no owners", owners, err)
	}
}

func TestPick(t *testing.T) {
	any4 := Process{PID: 3, Name: "any4"}
	owners := map[Socket]Process{{"udp", netip.MustParseAddrPort("0.0.0.0:3000")}: any4}
	asked := Socket{"udp", netip.MustParseAddrPort("198.18.0.1:3000")}
	missing := Socket{"tcp", netip.MustParseAddrPort("198.18.0.1:3000")}
	if picked := pick(owners, []Socket{asked, missing}); len(picked) != 1 || picked[asked] != any4 {
		t.Fatalf("pick = %+v, want only %+v owned by %+v", picked, asked, any4)
	}
}
