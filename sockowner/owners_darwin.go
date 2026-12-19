//go:build darwin

package sockowner

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strconv"

	"golang.org/x/sys/unix"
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

// lookup lists with lsof the sockets on the ports of sockets alone, and picks the owners of sockets among them.
func lookup(ctx context.Context, sockets []Socket) (map[Socket]Process, error) {
	if len(sockets) == 0 {
		return map[Socket]Process{}, nil
	}
	listed, err := runLsof(ctx, lsofSelectors(sockets)...)
	if err != nil {
		return nil, err
	}
	owners := make(map[Socket]Process, len(listed))
	for _, socket := range listed {
		owners[Socket{socket.network, socket.local}] = socket.process
	}
	return pick(owners, sockets), nil
}

// executable returns the whole path of the executable of the process pid, as the kern.procargs2 sysctl tells it
// without a process to run, which it tells of the processes of the same user alone without root, as lsof finds; for
// another it asks ps.
func executable(ctx context.Context, pid int) (string, error) {
	if pid <= 0 {
		return "", errors.New("no such process")
	}
	if data, err := unix.SysctlRaw("kern.procargs2", pid); err == nil {
		if path, err := procArgsPath(data); err == nil {
			return path, nil
		}
	}
	return psExecutable(ctx, pid)
}

// psExecutable returns the whole path of the executable of the process pid, as ps tells it.
func psExecutable(ctx context.Context, pid int) (string, error) {
	output, err := exec.CommandContext(ctx, "/bin/ps", "-o", "comm=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return "", err
	}
	path := string(bytes.TrimSpace(output))
	if path == "" {
		return "", errors.New("the process is gone")
	}
	return path, nil
}
