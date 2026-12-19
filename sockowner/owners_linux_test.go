//go:build linux

package sockowner

import (
	"context"
	"net"
	"net/netip"
	"os"
	"slices"
	"testing"

	"golang.org/x/sys/unix"
)

func TestSocketInode(t *testing.T) {
	for _, test := range []struct {
		link  string
		inode uint64
		ok    bool
	}{
		{"socket:[12345]", 12345, true},
		{"socket:[0]", 0, true},
		{"socket:[]", 0, false},
		{"socket:[12a]", 0, false},
		{"socket:[123", 0, false},
		{"pipe:[123]", 0, false},
		{"/dev/null", 0, false},
	} {
		if inode, ok := socketInode([]byte(test.link)); inode != test.inode || ok != test.ok {
			t.Errorf("socketInode(%q) = %d, %v; want %d, %v", test.link, inode, ok, test.inode, test.ok)
		}
	}
}

func TestRecentPIDs(t *testing.T) {
	var recent recentPIDs
	recent.add([]int{3, 2, 1})
	recent.add([]int{5, 1})
	if got, want := recent.list(), []int{5, 1, 3, 2}; !slices.Equal(got, want) {
		t.Fatalf("recent = %v, want %v", got, want)
	}
	for pid := range 2 * recentPIDsMax {
		recent.add([]int{100 + pid})
	}
	if got := recent.list(); len(got) != recentPIDsMax || got[0] != 100+2*recentPIDsMax-1 {
		t.Fatalf("recent = %v, want the %d newest", got, recentPIDsMax)
	}
}

// TestDiagMatchesProcNet checks that sock_diag reads the sockets of this test as /proc/net lists them. Only those:
// the other processes of the machine open and close sockets between the two reads.
func TestDiagMatchesProcNet(t *testing.T) {
	client, server := dialSelf(t, "tcp4")
	udp, err := net.ListenPacket("udp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	tcp, err := readDiag(unix.IPPROTO_TCP, 1<<tcpEstablished)
	if err != nil {
		t.Skip("no sock_diag:", err)
	}
	udps, err := readDiag(unix.IPPROTO_UDP, allStates)
	if err != nil {
		t.Fatal(err)
	}
	procTCP, err := readProcNet()
	if err != nil {
		t.Fatal(err)
	}
	find := func(sockets []procSocket, local netip.AddrPort) (procSocket, bool) {
		index := slices.IndexFunc(sockets, func(s procSocket) bool { return s.local == local })
		if index < 0 {
			return procSocket{}, false
		}
		return sockets[index], true
	}
	for _, conn := range []net.Conn{client, server} {
		local := addrPort(t, conn.LocalAddr())
		diag, inDiag := find(tcp, local)
		proc, inProc := find(procTCP, local)
		if !inDiag || !inProc || diag != proc || diag.inode == 0 || diag.remote != addrPort(t, conn.RemoteAddr()) {
			t.Errorf("tcp %s: sock_diag %+v (%v), /proc/net %+v (%v); want the same socket, with its inode and peer", local, diag, inDiag, proc, inProc)
		}
	}
	bound := netip.AddrPortFrom(netip.IPv4Unspecified(), uint16(udp.LocalAddr().(*net.UDPAddr).Port))
	diag, inDiag := find(udps, bound)
	proc, inProc := find(readProcNetUDP(), bound)
	if !inDiag || !inProc || diag != proc || diag.inode == 0 {
		t.Errorf("udp %s: sock_diag %+v (%v), /proc/net %+v (%v); want the same socket, with its inode", bound, diag, inDiag, proc, inProc)
	}
}

func TestExecutable(t *testing.T) {
	want, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	got, err := Executable(context.Background(), os.Getpid())
	if err != nil || got != want {
		t.Fatalf("Executable(own pid) = %q, %v, want %q", got, err, want)
	}
	if _, err := Executable(context.Background(), -1); err == nil {
		t.Fatal("the executable of no process was told")
	}
}
