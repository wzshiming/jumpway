package sockowner

import (
	"context"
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
	return find(owners, socket)
}

// find returns the value of socket in m, keyed by local socket as Owners keys its owners, as Owner does.
func find[V any](m map[Socket]V, socket Socket) (V, bool) {
	if v, ok := m[socket]; ok {
		return v, true
	}
	if socket.Network != "udp" {
		var zero V
		return zero, false
	}
	port := socket.Addr.Port()
	if socket.Addr.Addr().Is4() {
		if v, ok := m[Socket{"udp", netip.AddrPortFrom(netip.IPv4Unspecified(), port)}]; ok {
			return v, true
		}
	}
	v, ok := m[Socket{"udp", netip.AddrPortFrom(netip.IPv6Unspecified(), port)}]
	return v, ok
}

// Lookup returns the owners of sockets, keyed by the sockets as given, as Owner finds each in Owners; a socket left
// out has no owner the caller can see. It costs less than Owners where the platform allows: Linux has the kernel
// list only the sockets of the given protocols and ports, and stops once it has found the processes of them all.
func Lookup(ctx context.Context, sockets []Socket) (map[Socket]Process, error) {
	return lookup(ctx, sockets)
}

// Executable returns the whole path of the executable of the process pid, as Owners and Lookup tell it; the platforms
// that cannot tell it report ErrUnsupported.
func Executable(ctx context.Context, pid int) (string, error) {
	return executable(ctx, pid)
}

// pick returns the owners of sockets in owners, as Lookup does.
func pick(owners map[Socket]Process, sockets []Socket) map[Socket]Process {
	picked := make(map[Socket]Process, len(sockets))
	for _, socket := range sockets {
		if process, ok := Owner(owners, socket); ok {
			picked[socket] = process
		}
	}
	return picked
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
