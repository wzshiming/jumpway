//go:build linux

package netproc

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Owners returns the visible established TCP and bound UDP socket owners.
func Owners(ctx context.Context) (map[Socket]Process, error) {
	data, err := os.ReadFile("/proc/net/tcp")
	if err != nil {
		return nil, err
	}
	sockets := make(map[uint64]Socket)
	add := func(network string, data []byte, state string) {
		for inode, address := range parseProcNet(bytes.NewReader(data), state) {
			sockets[inode] = Socket{network, address}
		}
	}
	add("tcp", data, "01")
	if data, err := os.ReadFile("/proc/net/tcp6"); err == nil {
		add("tcp", data, "01")
	}
	for _, name := range []string{"/proc/net/udp", "/proc/net/udp6"} {
		if data, err := os.ReadFile(name); err == nil {
			add("udp", data, "")
		}
	}
	owners := make(map[Socket]Process)
	entries, _ := os.ReadDir("/proc")
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 || !entry.IsDir() {
			continue
		}
		root := filepath.Join("/proc", entry.Name())
		fds, err := os.ReadDir(filepath.Join(root, "fd"))
		if err != nil {
			continue
		}
		name, _ := os.ReadFile(filepath.Join(root, "comm"))
		process := Process{PID: pid, Name: strings.TrimSpace(string(name))}
		for _, fd := range fds {
			target, err := os.Readlink(filepath.Join(root, "fd", fd.Name()))
			if err != nil || !strings.HasPrefix(target, "socket:[") || !strings.HasSuffix(target, "]") {
				continue
			}
			inode, err := strconv.ParseUint(target[len("socket:["):len(target)-1], 10, 64)
			if err != nil {
				continue
			}
			if socket, ok := sockets[inode]; ok {
				owners[socket] = process
			}
		}
	}
	return owners, nil
}
