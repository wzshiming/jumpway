package sockowner

import (
	"encoding/binary"
	"net/netip"
	"reflect"
	"strings"
	"testing"
)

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
