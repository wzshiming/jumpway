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
	// tcpTableOwnerPIDConnections is TCP_TABLE_OWNER_PID_CONNECTIONS: connected TCP sockets with their PIDs.
	tcpTableOwnerPIDConnections = 4
	// udpTableOwnerPID is UDP_TABLE_OWNER_PID: UDP sockets with their PIDs.
	udpTableOwnerPID = 1
	// mibTCPStateEstab is MIB_TCP_STATE_ESTAB, the State of an established TCP socket.
	mibTCPStateEstab = 5
	// readTableAttempts bounds the retries of a table that keeps outgrowing its buffer.
	readTableAttempts = 5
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
	for range readTableAttempts {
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

// readTCPSockets calls visit for every established TCP socket's local address with its owning PID.
func readTCPSockets(ctx context.Context, visit func(netip.AddrPort, uint32)) error {
	table4, err := readTable(ctx, getExtendedTCPTable, windows.AF_INET, tcpTableOwnerPIDConnections)
	if err != nil {
		return err
	}
	table6, err := readTable(ctx, getExtendedTCPTable, windows.AF_INET6, tcpTableOwnerPIDConnections)
	if err != nil {
		return err
	}
	for _, row := range rows[tcpRow](table4) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if row.State == mibTCPStateEstab {
			visit(netip.AddrPortFrom(netip.AddrFrom4(row.LocalAddr), networkPort(row.LocalPort)), row.PID)
		}
	}
	for _, row := range rows[tcp6Row](table6) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if row.State == mibTCPStateEstab {
			visit(netip.AddrPortFrom(netip.AddrFrom16(row.LocalAddr).Unmap(), networkPort(row.LocalPort)), row.PID)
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
	path, err := executable(context.Background(), int(pid))
	if err != nil {
		return ""
	}
	return filepath.Base(path)
}

// executable returns the whole path of the executable of the process pid.
func executable(_ context.Context, pid int) (string, error) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(handle)
	buffer := make([]uint16, 32768)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buffer[:size]), nil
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
	if err := readTCPSockets(ctx, func(local netip.AddrPort, pid uint32) { add("tcp", local, pid) }); err != nil {
		return nil, err
	}
	if err := readUDPSockets(ctx, func(local netip.AddrPort, pid uint32) { add("udp", local, pid) }); err != nil {
		return nil, err
	}
	return owners, nil
}
