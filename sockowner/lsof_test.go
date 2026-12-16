package sockowner

import (
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"testing"
)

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

func TestLsofSelectors(t *testing.T) {
	sockets := []Socket{
		{"tcp", netip.MustParseAddrPort("127.0.0.1:443")},
		{"udp", netip.MustParseAddrPort("127.0.0.1:53")},
		{"tcp", netip.MustParseAddrPort("[::1]:8080")},
		{"tcp", netip.MustParseAddrPort("198.18.0.1:443")},
	}
	if got, want := lsofSelectors(sockets), []string{"-iTCP:443,8080", "-iUDP:53"}; !slices.Equal(got, want) {
		t.Fatalf("lsofSelectors = %q, want %q", got, want)
	}
	if got := lsofSelectors(sockets[1:2]); !slices.Equal(got, []string{"-iUDP:53"}) {
		t.Fatalf("lsofSelectors of a UDP socket = %q", got)
	}
}
