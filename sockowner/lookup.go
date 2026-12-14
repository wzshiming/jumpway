package sockowner

import (
	"context"
	"net/netip"
)

// Lookup returns the process that owns the established TCP socket whose local
// address is local. If remote is valid, the socket's remote address must match
// it too, which tells apart sockets that share a local address, such as the
// accepted side of a listener.
//
// For a connection accepted by this program, pass the peer's address
// (conn.RemoteAddr) as local and this program's address (conn.LocalAddr) as
// remote. IPv4-mapped IPv6 addresses are treated as their IPv4 form.
//
// Lookup returns ErrNotFound when no visible socket matches, ErrPermission
// when the socket exists but its owner cannot be inspected, and
// ErrUnsupported on platforms without an implementation. On macOS sockets of
// other users are not visible without root, so they report ErrNotFound.
func Lookup(ctx context.Context, local, remote netip.AddrPort) (Process, error) {
	if !local.IsValid() {
		return Process{}, ErrNotFound
	}
	local = normalize(local)
	if remote.IsValid() {
		remote = normalize(remote)
	}
	return lookup(ctx, local, remote)
}
