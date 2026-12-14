//go:build !darwin && !linux && !windows

package sockowner

import (
	"context"
	"net/netip"
)

// Owners is unsupported on this platform.
func Owners(ctx context.Context) (map[netip.AddrPort]Process, error) {
	return nil, ErrUnsupported
}

func lookup(ctx context.Context, local, remote netip.AddrPort) (Process, error) {
	return Process{}, ErrUnsupported
}
