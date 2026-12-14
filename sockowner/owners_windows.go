//go:build windows

package sockowner

import (
	"context"
	"encoding/binary"
	"net/netip"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	getExtendedTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")
	getExtendedUDPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedUdpTable")
)

const (
	tcpTableOwnerPIDConnections = 4
	udpTableOwnerPID            = 1
)

type tcpRow struct {
	State      uint32
	LocalAddr  [4]byte
	LocalPort  uint32
	RemoteAddr [4]byte
	RemotePort uint32
	PID        uint32
}

type tcp6Row struct {
	LocalAddr   [16]byte
	LocalScope  uint32
	LocalPort   uint32
	RemoteAddr  [16]byte
	RemoteScope uint32
	RemotePort  uint32
	State       uint32
	PID         uint32
}

type udpRow struct {
	LocalAddr [4]byte
	LocalPort uint32
	PID       uint32
}

type udp6Row struct {
	LocalAddr  [16]byte
	LocalScope uint32
	LocalPort  uint32
	PID        uint32
}

func readTable(ctx context.Context, proc *windows.LazyProc, family, class uint32) ([]byte, error) {
	buffer := make([]byte, 4)
	for attempt := 0; attempt < 5; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		size := uint32(len(buffer))
		result, _, _ := proc.Call(
			uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)),
			0, uintptr(family), uintptr(class), 0,
		)
		if result == 0 {
			return buffer[:min(int(size), len(buffer))], nil
		}
		if syscall.Errno(result) != windows.ERROR_INSUFFICIENT_BUFFER {
			return nil, syscall.Errno(result)
		}
		buffer = make([]byte, max(size, 4))
	}
	return nil, windows.ERROR_INSUFFICIENT_BUFFER
}

// readSockets calls visit for every established TCP socket with its owning PID.
func readSockets(ctx context.Context, visit func(socket, uint32) bool) error {
	table4, err := readTable(ctx, getExtendedTCPTable, windows.AF_INET, tcpTableOwnerPIDConnections)
	if err != nil {
		return err
	}
	table6, err := readTable(ctx, getExtendedTCPTable, windows.AF_INET6, tcpTableOwnerPIDConnections)
	if err != nil {
		return err
	}
	if len(table4) >= 4+24 {
		count := min(uint64(binary.LittleEndian.Uint32(table4[:4])), uint64((len(table4)-4)/24))
		for _, row := range unsafe.Slice((*tcpRow)(unsafe.Pointer(&table4[4])), int(count)) {
			if err := ctx.Err(); err != nil {
				return err
			}
			if row.State != 5 {
				continue
			}
			s := socket{
				local:  netip.AddrPortFrom(netip.AddrFrom4(row.LocalAddr), networkPort(row.LocalPort)),
				remote: netip.AddrPortFrom(netip.AddrFrom4(row.RemoteAddr), networkPort(row.RemotePort)),
			}
			if !visit(s, row.PID) {
				return nil
			}
		}
	}
	if len(table6) >= 4+56 {
		count := min(uint64(binary.LittleEndian.Uint32(table6[:4])), uint64((len(table6)-4)/56))
		for _, row := range unsafe.Slice((*tcp6Row)(unsafe.Pointer(&table6[4])), int(count)) {
			if err := ctx.Err(); err != nil {
				return err
			}
			if row.State != 5 {
				continue
			}
			s := socket{
				local:  netip.AddrPortFrom(netip.AddrFrom16(row.LocalAddr).Unmap(), networkPort(row.LocalPort)),
				remote: netip.AddrPortFrom(netip.AddrFrom16(row.RemoteAddr).Unmap(), networkPort(row.RemotePort)),
			}
			if !visit(s, row.PID) {
				return nil
			}
		}
	}
	return nil
}

// networkPort converts a port stored in network byte order in the low 16 bits.
func networkPort(value uint32) uint16 {
	port := uint16(value)
	return port>>8 | port<<8
}

// processName returns the executable's base name, or "" when the process
// cannot be opened.
func processName(pid uint32) string {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(handle)
	buffer := make([]uint16, 32768)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return ""
	}
	return filepath.Base(windows.UTF16ToString(buffer[:size]))
}

// readUDPSockets calls visit for every UDP socket's local address with its owning PID.
func readUDPSockets(ctx context.Context, visit func(netip.AddrPort, uint32)) error {
	table4, err := readTable(ctx, getExtendedUDPTable, windows.AF_INET, udpTableOwnerPID)
	if err != nil {
		return err
	}
	table6, err := readTable(ctx, getExtendedUDPTable, windows.AF_INET6, udpTableOwnerPID)
	if err != nil {
		return err
	}
	for _, row := range rows[udpRow](table4) {
		if err := ctx.Err(); err != nil {
			return err
		}
		visit(netip.AddrPortFrom(netip.AddrFrom4(row.LocalAddr), networkPort(row.LocalPort)), row.PID)
	}
	for _, row := range rows[udp6Row](table6) {
		if err := ctx.Err(); err != nil {
			return err
		}
		visit(netip.AddrPortFrom(netip.AddrFrom16(row.LocalAddr).Unmap(), networkPort(row.LocalPort)), row.PID)
	}
	return nil
}

// rows are the rows of table, a count followed by rows of T.
func rows[T any](table []byte) []T {
	size := int(unsafe.Sizeof(*new(T)))
	if len(table) < 4+size {
		return nil
	}
	count := min(uint64(binary.LittleEndian.Uint32(table[:4])), uint64((len(table)-4)/size))
	return unsafe.Slice((*T)(unsafe.Pointer(&table[4])), int(count))
}

// Owners returns the visible established TCP and bound UDP socket owners, keyed by local socket.
func Owners(ctx context.Context) (map[Socket]Process, error) {
	owners := make(map[Socket]Process)
	names := make(map[uint32]string)
	add := func(network string, local netip.AddrPort, pid uint32) {
		name, ok := names[pid]
		if !ok {
			name = processName(pid)
			names[pid] = name
		}
		owners[Socket{network, local}] = Process{PID: int(pid), Name: name}
	}
	err := readSockets(ctx, func(s socket, pid uint32) bool {
		add("tcp", s.local, pid)
		return true
	})
	if err != nil {
		return nil, err
	}
	if err := readUDPSockets(ctx, func(local netip.AddrPort, pid uint32) { add("udp", local, pid) }); err != nil {
		return nil, err
	}
	return owners, nil
}

// lookup always reports the PID, which the TCP table exposes for every user's
// sockets; Name is empty when the process cannot be opened.
func lookup(ctx context.Context, local, remote netip.AddrPort) (Process, error) {
	var pid uint32
	found := false
	err := readSockets(ctx, func(s socket, owner uint32) bool {
		if s.matches(local, remote) {
			pid, found = owner, true
			return false
		}
		return true
	})
	if err != nil {
		return Process{}, err
	}
	if !found {
		return Process{}, ErrNotFound
	}
	return Process{PID: int(pid), Name: processName(pid)}, nil
}
