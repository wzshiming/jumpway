//go:build linux

package sockowner

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// readProcNet reads the established TCP sockets.
func readProcNet() ([]procSocket, error) {
	data, err := os.ReadFile("/proc/net/tcp")
	if err != nil {
		return nil, err
	}
	sockets := parseProcNet(bytes.NewReader(data), "01")
	if data, err := os.ReadFile("/proc/net/tcp6"); err == nil {
		sockets = append(sockets, parseProcNet(bytes.NewReader(data), "01")...)
	}
	return sockets, nil
}

// readProcNetUDP reads the UDP sockets, connected or not.
func readProcNetUDP() []procSocket {
	var sockets []procSocket
	for _, name := range []string{"/proc/net/udp", "/proc/net/udp6"} {
		if data, err := os.ReadFile(name); err == nil {
			sockets = append(sockets, parseProcNet(bytes.NewReader(data), "")...)
		}
	}
	return sockets
}

// scanProcesses calls visit for every socket descriptor of every process it
// may inspect, until visit returns false. It reports whether any process's
// descriptors were hidden by permissions.
func scanProcesses(ctx context.Context, visit func(pid int, root string, target string) bool) (denied bool, err error) {
	entries, _ := os.ReadDir("/proc")
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return denied, err
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 || !entry.IsDir() {
			continue
		}
		root := filepath.Join("/proc", entry.Name())
		fds, err := os.ReadDir(filepath.Join(root, "fd"))
		if err != nil {
			if errors.Is(err, fs.ErrPermission) {
				denied = true
			}
			continue
		}
		for _, fd := range fds {
			target, err := os.Readlink(filepath.Join(root, "fd", fd.Name()))
			if err != nil || !strings.HasPrefix(target, "socket:[") {
				continue
			}
			if !visit(pid, root, target) {
				return denied, nil
			}
		}
	}
	return denied, nil
}

func processAt(pid int, root string) Process {
	name, _ := os.ReadFile(filepath.Join(root, "comm"))
	return Process{PID: pid, Name: strings.TrimSpace(string(name))}
}

// Owners returns the visible established TCP and bound UDP socket owners, keyed by local socket.
func Owners(ctx context.Context) (map[Socket]Process, error) {
	tcp, err := readProcNet()
	if err != nil {
		return nil, err
	}
	addresses := make(map[string]Socket)
	for network, sockets := range map[string][]procSocket{"tcp": tcp, "udp": readProcNetUDP()} {
		for _, socket := range sockets {
			addresses["socket:["+strconv.FormatUint(socket.inode, 10)+"]"] = Socket{network, socket.local}
		}
	}
	owners := make(map[Socket]Process)
	processes := make(map[int]Process)
	_, err = scanProcesses(ctx, func(pid int, root string, target string) bool {
		if address, ok := addresses[target]; ok {
			process, ok := processes[pid]
			if !ok {
				process = processAt(pid, root)
				processes[pid] = process
			}
			owners[address] = process
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	return owners, nil
}

func lookup(ctx context.Context, local, remote netip.AddrPort) (Process, error) {
	sockets, err := readProcNet()
	if err != nil {
		return Process{}, err
	}
	targets := make(map[string]bool)
	for _, socket := range sockets {
		if socket.matches(local, remote) {
			targets["socket:["+strconv.FormatUint(socket.inode, 10)+"]"] = true
		}
	}
	if len(targets) == 0 {
		return Process{}, ErrNotFound
	}
	var found Process
	denied, err := scanProcesses(ctx, func(pid int, root string, target string) bool {
		if targets[target] {
			found = processAt(pid, root)
			return false
		}
		return true
	})
	if err != nil {
		return Process{}, err
	}
	if found.PID != 0 {
		return found, nil
	}
	if denied {
		return Process{}, ErrPermission
	}
	// The socket closed between reading the table and scanning the processes.
	return Process{}, ErrNotFound
}
