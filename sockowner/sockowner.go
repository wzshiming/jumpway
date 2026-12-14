// Package sockowner identifies the processes that own local TCP sockets.
package sockowner

import (
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
)

// Process identifies the local process that owns a TCP socket.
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

// socket is one established TCP socket seen from the local host.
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
