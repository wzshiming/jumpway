// Package netproc identifies the processes that own local TCP and UDP sockets.
package netproc

import "net/netip"

// Process identifies the local process that owns a socket.
type Process struct {
	PID int `json:"pid"`
	// Name may be empty when the process cannot be inspected.
	Name string `json:"name"`
}

// Socket is a local socket address of Network, "tcp" or "udp".
type Socket struct {
	Network string
	Addr    netip.AddrPort
}

// Owner returns the owner of socket; an unconnected UDP socket is known by the wildcard address it is bound to.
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
