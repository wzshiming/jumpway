//go:build linux

package sockowner

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

// socketLinkPrefix starts the target of a /proc/PID/fd link to a socket.
const socketLinkPrefix = "socket:["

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

// readSockets reads the established TCP and the UDP sockets with sock_diag, or from /proc/net where netlink is
// unavailable, as in some sandboxes.
func readSockets() (tcp, udp []procSocket, err error) {
	if tcp, err = readDiag(unix.IPPROTO_TCP, 1<<tcpEstablished); err == nil {
		if udp, err = readDiag(unix.IPPROTO_UDP, allStates); err == nil {
			return tcp, udp, nil
		}
	}
	if tcp, err = readProcNet(); err != nil {
		return nil, nil, err
	}
	return tcp, readProcNetUDP(), nil
}

// readInodes returns the inode of every established TCP and bound UDP socket, keyed by local socket.
func readInodes() (map[Socket]uint64, error) {
	tcp, udp, err := readSockets()
	if err != nil {
		return nil, err
	}
	inodes := make(map[Socket]uint64, len(tcp)+len(udp))
	for _, socket := range tcp {
		inodes[Socket{"tcp", socket.local}] = socket.inode
	}
	for _, socket := range udp {
		inodes[Socket{"udp", socket.local}] = socket.inode
	}
	return inodes, nil
}

// socketInode returns the inode of the socket that link, the target of a /proc/PID/fd link, names.
func socketInode(link []byte) (uint64, bool) {
	rest, ok := bytes.CutPrefix(link, []byte(socketLinkPrefix))
	if !ok || len(rest) < 2 || rest[len(rest)-1] != ']' {
		return 0, false
	}
	var inode uint64
	for _, c := range rest[:len(rest)-1] {
		if c < '0' || c > '9' {
			return 0, false
		}
		inode = inode*10 + uint64(c-'0')
	}
	return inode, true
}

// scanSockets calls visit for every socket descriptor of every process it may inspect, those of first before the
// others, until visit reports that it is done.
func scanSockets(ctx context.Context, first []int, visit func(pid int, inode uint64) (done bool)) error {
	link := make([]byte, 64)
	scan := func(pid int) (bool, error) {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		dir, err := os.Open("/proc/" + strconv.Itoa(pid) + "/fd")
		if err != nil {
			return false, nil
		}
		defer dir.Close()
		names, _ := dir.Readdirnames(-1)
		fd := int(dir.Fd())
		for _, name := range names {
			n, err := unix.Readlinkat(fd, name, link)
			if err != nil {
				continue
			}
			if inode, ok := socketInode(link[:n]); ok && visit(pid, inode) {
				return true, nil
			}
		}
		return false, nil
	}
	for _, pid := range first {
		if done, err := scan(pid); done || err != nil {
			return err
		}
	}
	entries, _ := os.ReadDir("/proc")
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 || !entry.IsDir() || slices.Contains(first, pid) {
			continue
		}
		if done, err := scan(pid); done || err != nil {
			return err
		}
	}
	return nil
}

func processAt(pid int) Process {
	name, _ := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "comm"))
	return Process{PID: pid, Name: strings.TrimSpace(string(name))}
}

// recentOwners are the processes that owned the sockets Lookup found lately, most recent first: the next sockets
// are most likely theirs too, so Lookup looks at them first.
var recentOwners recentPIDs

// recentPIDsMax bounds recentPIDs.
const recentPIDsMax = 32

type recentPIDs struct {
	mu   sync.Mutex
	pids []int
}

func (r *recentPIDs) list() []int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.pids)
}

func (r *recentPIDs) add(pids []int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pids = slices.DeleteFunc(r.pids, func(pid int) bool { return slices.Contains(pids, pid) })
	r.pids = append(slices.Clone(pids), r.pids...)
	r.pids = r.pids[:min(len(r.pids), recentPIDsMax)]
}

// owners finds the processes of the sockets of wanted, keyed by inode, and gives each to found, stopping once every
// inode of wanted has been found unless all is set; it returns the processes it found, newest first.
func owners(ctx context.Context, wanted map[uint64][]Socket, all bool, first []int, found func(Socket, Process)) ([]int, error) {
	processes := make(map[int]Process)
	var pids []int
	remaining := len(wanted)
	err := scanSockets(ctx, first, func(pid int, inode uint64) bool {
		sockets, ok := wanted[inode]
		if !ok {
			return false
		}
		delete(wanted, inode)
		process, ok := processes[pid]
		if !ok {
			process = processAt(pid)
			processes[pid] = process
			pids = append(pids, pid)
		}
		for _, socket := range sockets {
			found(socket, process)
		}
		remaining--
		return !all && remaining == 0
	})
	slices.Reverse(pids)
	return pids, err
}

// Owners returns the visible established TCP and bound UDP socket owners, keyed by local socket.
func Owners(ctx context.Context) (map[Socket]Process, error) {
	inodes, err := readInodes()
	if err != nil {
		return nil, err
	}
	wanted := make(map[uint64][]Socket, len(inodes))
	for socket, inode := range inodes {
		wanted[inode] = append(wanted[inode], socket)
	}
	found := make(map[Socket]Process)
	if _, err := owners(ctx, wanted, true, nil, func(socket Socket, process Process) { found[socket] = process }); err != nil {
		return nil, err
	}
	return found, nil
}

// lookup finds the inodes of sockets, and then the processes holding them: those that held the sockets found
// lately first, stopping once it has them all.
func lookup(ctx context.Context, sockets []Socket) (map[Socket]Process, error) {
	inodes, err := readInodes()
	if err != nil {
		return nil, err
	}
	wanted := make(map[uint64][]Socket)
	for _, socket := range sockets {
		if inode, ok := find(inodes, socket); ok {
			wanted[inode] = append(wanted[inode], socket)
		}
	}
	found := make(map[Socket]Process, len(sockets))
	if len(wanted) == 0 {
		return found, nil
	}
	pids, err := owners(ctx, wanted, false, recentOwners.list(), func(socket Socket, process Process) { found[socket] = process })
	if err != nil {
		return nil, err
	}
	recentOwners.add(pids)
	return found, nil
}

// executable returns the whole path of the executable of the process pid, as /proc links it.
func executable(_ context.Context, pid int) (string, error) {
	path, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "exe"))
	if err != nil {
		return "", err
	}
	// The executable was replaced or removed since the process started it.
	return strings.TrimSuffix(path, " (deleted)"), nil
}
