// Package sockowner identifies the processes that own local TCP and UDP sockets.
package sockowner

import (
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
)

// Process identifies the local process that owns a socket.
type Process struct {
	PID int `json:"pid"`
	// Name may be empty when the process cannot be inspected.
	Name string `json:"name"`
}

var (
	// ErrUnsupported reports that this platform cannot map sockets to processes.
	ErrUnsupported = errors.ErrUnsupported
	// ErrNotFound reports that no visible established TCP socket matches the addresses.
	ErrNotFound = errors.New("sockowner: socket not found")
	// ErrPermission reports that the socket exists but its owner cannot be inspected,
	// typically because it belongs to another user. It also matches fs.ErrPermission.
	ErrPermission = fmt.Errorf("sockowner: socket owner not visible: %w", fs.ErrPermission)
)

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
type socket struct {
	local, remote netip.AddrPort
}

func normalize(address netip.AddrPort) netip.AddrPort {
	return netip.AddrPortFrom(address.Addr().Unmap(), address.Port())
}

// matches reports whether s is the socket with the given local address and,
// when remote is valid, the given remote address.
func (s socket) matches(local, remote netip.AddrPort) bool {
	return s.local == local && (!remote.IsValid() || s.remote == remote)
}
