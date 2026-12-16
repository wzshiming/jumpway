//go:build linux

package sockowner

import (
	"net"
	"net/netip"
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

// TestDiagMatchesProcNet checks that sock_diag reads the sockets /proc/net lists.
func TestDiagMatchesProcNet(t *testing.T) {
	client, _ := dialSelf(t, "tcp4")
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
	set := func(sockets []procSocket) map[procSocket]bool {
		set := make(map[procSocket]bool)
		for _, socket := range sockets {
			set[socket] = true
		}
		return set
	}
	for name, sides := range map[string][2][]procSocket{"tcp": {tcp, procTCP}, "udp": {udps, readProcNetUDP()}} {
		diag := set(sides[0])
		for socket := range set(sides[1]) {
			if !diag[socket] {
				t.Errorf("%s socket %+v of /proc/net missing from sock_diag", name, socket)
			}
		}
	}
	local := addrPort(t, client.LocalAddr())
	if !slices.ContainsFunc(tcp, func(s procSocket) bool { return s.local == local && s.inode != 0 }) {
		t.Errorf("sock_diag has no established socket at %s", local)
	}
	bound := netip.AddrPortFrom(netip.IPv4Unspecified(), uint16(udp.LocalAddr().(*net.UDPAddr).Port))
	if !slices.ContainsFunc(udps, func(s procSocket) bool { return s.local == bound }) {
		t.Errorf("sock_diag has no UDP socket at %s", bound)
	}
}
