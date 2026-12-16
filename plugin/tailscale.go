package plugin

import (
	"bytes"
	"encoding/binary"
	"net"
)

// TailscaleNetworks are the blocks Tailscale and other overlay networks put their hosts in: the shared address space
// 100.64.0.0/10, where MagicDNS answers at 100.100.100.100, and the IPv6 block of Tailscale, fd7a:115c:a1e0::/48.
var TailscaleNetworks = []string{"100.64.0.0/10", "fd7a:115c:a1e0::/48"}

// Tailscale lets Tailscale and other overlay networks run beside the captures. It is off by default: the config's
// plugins turn it on with tailscale: true. Then:
//   - The TUN lets the set tailscale, TailscaleNetworks, through, which keeps them out of its routes whatever its own
//     rules: their own interfaces route them, so that the connections of this machine, JumpWay's to a hop or to MagicDNS
//     included, reach those hosts through them. The default rules of both entries already let the reserved blocks,
//     which hold TailscaleNetworks, through.
//   - A captured UDP session that sends a WireGuard message or a disco message of Tailscale leaves the machine out of
//     the capture whatever its port, see IsTailscaleDatagram and Plugin.Tunnel.
//
// The rules of the TPROXY capture name the set as @tailscale.
var Tailscale = Plugin{
	Name:     "tailscale",
	Sets:     map[string][]string{"tailscale": TailscaleNetworks},
	TUNRules: []string{"pass->@tailscale"},
	Tunnel:   IsTailscaleDatagram,
}

func init() { Register(Tailscale) }

// IsTailscaleDatagram reports whether b is a datagram of the transport of Tailscale, whatever its destination: a
// WireGuard message, see IsWireGuardMessage, or a disco message, which finds the paths of its WireGuard tunnels.
func IsTailscaleDatagram(b []byte, _ net.Addr) bool {
	return bytes.HasPrefix(b, discoMagic) || IsWireGuardMessage(b)
}

// discoMagic starts the disco messages of Tailscale: "TS💬".
var discoMagic = []byte("TS\xf0\x9f\x92\xac")

// IsWireGuardMessage reports whether b is a WireGuard message, by its type, its three reserved zero bytes and the
// length of its type.
func IsWireGuardMessage(b []byte) bool {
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
