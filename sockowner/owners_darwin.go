//go:build darwin

package sockowner

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"os/exec"
	"strconv"
)

// runLsof lists established TCP sockets the caller may inspect, normally those
// of the same user without root. An extra selector narrows the listing.
func runLsof(ctx context.Context, selector string) ([]lsofSocket, error) {
	output, err := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", selector, "-sTCP:ESTABLISHED", "-F", "pcn").Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if len(output) != 0 {
		return parseLsof(bytes.NewReader(output)), nil
	}
	// lsof exits 1 when nothing matches.
	var exitError *exec.ExitError
	if err != nil && !errors.As(err, &exitError) {
		return nil, err
	}
	return nil, nil
}

// Owners returns established TCP owners the caller may inspect, keyed by local
// address; normally only the same user's without root.
func Owners(ctx context.Context) (map[netip.AddrPort]Process, error) {
	sockets, err := runLsof(ctx, "-iTCP")
	if err != nil {
		return nil, err
	}
	owners := make(map[netip.AddrPort]Process, len(sockets))
	for _, socket := range sockets {
		owners[socket.local] = socket.process
	}
	return owners, nil
}

func lookup(ctx context.Context, local, remote netip.AddrPort) (Process, error) {
	sockets, err := runLsof(ctx, "-iTCP:"+strconv.Itoa(int(local.Port())))
	if err != nil {
		return Process{}, err
	}
	for _, socket := range sockets {
		if socket.matches(local, remote) {
			return socket.process, nil
		}
	}
	return Process{}, ErrNotFound
}
