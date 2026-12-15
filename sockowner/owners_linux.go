//go:build linux

package sockowner

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// socketLinkPrefix starts the target of a /proc/PID/fd link to a socket.
const socketLinkPrefix = "socket:["

// socketLink is the target of a /proc/PID/fd link to the socket with inode.
func socketLink(inode uint64) string {
	return socketLinkPrefix + strconv.FormatUint(inode, 10) + "]"
}

// readProcNet reads the established TCP sockets.
func readProcNet() ([]procSocket, error) {
	data, err := os.ReadFile("/proc/net/tcp")
	if err != nil {
		return nil, err
	}
	sockets := parseProcNet(bytes.NewReader(data), procTCPEstablished)
	if data, err := os.ReadFile("/proc/net/tcp6"); err == nil {
		sockets = append(sockets, parseProcNet(bytes.NewReader(data), procTCPEstablished)...)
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
// may inspect; target is the descriptor's link, as socketLink makes it.
func scanProcesses(ctx context.Context, visit func(pid int, root string, target string)) error {
	entries, _ := os.ReadDir("/proc")
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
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
		for _, fd := range fds {
			target, err := os.Readlink(filepath.Join(root, "fd", fd.Name()))
			if err != nil || !strings.HasPrefix(target, socketLinkPrefix) {
				continue
			}
			visit(pid, root, target)
		}
	}
	return nil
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
			addresses[socketLink(socket.inode)] = Socket{network, socket.local}
		}
	}
	owners := make(map[Socket]Process)
	processes := make(map[int]Process)
	err = scanProcesses(ctx, func(pid int, root string, target string) {
		if address, ok := addresses[target]; ok {
			process, ok := processes[pid]
			if !ok {
				process = processAt(pid, root)
				processes[pid] = process
			}
			owners[address] = process
		}
	})
	if err != nil {
		return nil, err
	}
	return owners, nil
}
