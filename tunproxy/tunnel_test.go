package tunproxy

import (
	"encoding/binary"
	"testing"
)

func wireGuardMessage(typ uint32, size int) []byte {
	b := make([]byte, size)
	binary.LittleEndian.PutUint32(b, typ)
	return b
}

func TestIsTunnelDatagram(t *testing.T) {
	for _, tc := range []struct {
		name string
		b    []byte
		want bool
	}{
		{"handshake initiation", wireGuardMessage(1, 148), true},
		{"handshake response", wireGuardMessage(2, 92), true},
		{"cookie reply", wireGuardMessage(3, 64), true},
		{"transport data", wireGuardMessage(4, 32+16*3), true},
		{"tailscale disco", append([]byte("TS\xf0\x9f\x92\xac"), 1, 2, 3), true},
		{"initiation of the wrong length", wireGuardMessage(1, 149), false},
		{"transport data unpadded", wireGuardMessage(4, 33), false},
		{"reserved bytes set", append([]byte{1, 0, 1, 0}, make([]byte, 144)...), false},
		{"unknown type", wireGuardMessage(5, 64), false},
		{"short", []byte{1, 0}, false},
		{"dns query", []byte{0x12, 0x34, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00}, false},
	} {
		if got := isTunnelDatagram(tc.b, nil); got != tc.want {
			t.Errorf("%s: isTunnelDatagram = %v, want %v", tc.name, got, tc.want)
		}
	}
}
