package sockowner

import (
	"errors"
	"net/netip"
)

// Process identifies the local process that owns a socket.
type Process struct {
	PID int `json:"pid"`
	// Name may be empty when the process cannot be inspected.
	Name string `json:"name"`
}

// ErrUnsupported reports that this platform cannot map sockets to processes.
var ErrUnsupported = errors.ErrUnsupported

// Socket is a local socket address of Network, "tcp" or "udp".
type Socket struct {
	Network string
	Addr    netip.AddrPort
}

// Owner returns the owner of socket in owners, as Owners returns them; an unconnected UDP socket
// is known by the wildcard address it is bound to.
func Owner(owners map[Socket]Process, socket Socket) (Process, bool) {
	if process, ok := owners[socket]; ok {
		return process, true
	}
	if socket.Network != "udp" {
		return Process{}, false
	}
	port := socket.Addr.Port()
	if socket.Addr.Addr().Is4() {
		if process, ok := owners[Socket{"udp", netip.AddrPortFrom(netip.IPv4Unspecified(), port)}]; ok {
			return process, true
		}
	}
	process, ok := owners[Socket{"udp", netip.AddrPortFrom(netip.IPv6Unspecified(), port)}]
	return process, ok
}

// socket is one TCP or UDP socket seen from the local host; remote is invalid for an unconnected one.
// Owners keys by local alone; the parsers still read remote, and skip a line whose remote is malformed.
type socket struct {
	local, remote netip.AddrPort
}

// normalize turns an IPv4-mapped IPv6 address into its IPv4 form.
func normalize(address netip.AddrPort) netip.AddrPort {
	return netip.AddrPortFrom(address.Addr().Unmap(), address.Port())
}
