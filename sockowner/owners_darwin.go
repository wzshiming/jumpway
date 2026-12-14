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

// runLsof lists the established TCP sockets, and the UDP sockets when selectors ask for them, that
// the caller may inspect, normally those of the same user without root. Selectors narrow the listing.
func runLsof(ctx context.Context, selectors ...string) ([]lsofSocket, error) {
	args := append([]string{"-nP"}, selectors...)
	args = append(args, "-sTCP:ESTABLISHED", "-F", "pctPn")
	output, err := exec.CommandContext(ctx, "/usr/sbin/lsof", args...).Output()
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

// Owners returns the established TCP and the bound UDP socket owners the caller may inspect,
// keyed by local socket; normally only the same user's without root.
func Owners(ctx context.Context) (map[Socket]Process, error) {
	sockets, err := runLsof(ctx, "-iTCP", "-iUDP")
	if err != nil {
		return nil, err
	}
	owners := make(map[Socket]Process, len(sockets))
	for _, socket := range sockets {
		owners[Socket{socket.network, socket.local}] = socket.process
	}
	return owners, nil
}

func lookup(ctx context.Context, local, remote netip.AddrPort) (Process, error) {
	sockets, err := runLsof(ctx, "-iTCP:"+strconv.Itoa(int(local.Port())))
	if err != nil {
		return Process{}, err
	}
	for _, socket := range sockets {
		if socket.network == "tcp" && socket.matches(local, remote) {
			return socket.process, nil
		}
	}
	return Process{}, ErrNotFound
}
