package tunproxy

import (
	"bytes"
	"encoding/binary"
	"net"
)

// discoMagic starts the disco messages of Tailscale, which find the paths of its WireGuard tunnels: "TS💬".
var discoMagic = []byte("TS\xf0\x9f\x92\xac")

// isTunnelDatagram reports whether b is a WireGuard message, by its type, its three reserved zero bytes and the length
// of its type, or a disco message of Tailscale, which finds the paths of its WireGuard tunnels. It is the match of
// udp.Split for Options.TunnelUDP.
func isTunnelDatagram(b []byte, _ net.Addr) bool {
	if bytes.HasPrefix(b, discoMagic) {
		return true
	}
	if len(b) < 4 || b[1] != 0 || b[2] != 0 || b[3] != 0 {
		return false
	}
	switch binary.LittleEndian.Uint32(b) {
	case 1: // handshake initiation
		return len(b) == 148
	case 2: // handshake response
		return len(b) == 92
	case 3: // cookie reply
		return len(b) == 64
	case 4: // transport data: a header of 16 bytes, then the payload padded to 16 bytes and its tag of 16
		return len(b) >= 32 && (len(b)-16)%16 == 0
	}
	return false
}
