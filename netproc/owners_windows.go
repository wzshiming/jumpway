//go:build windows

package netproc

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

// rows are the rows of table, a count followed by rows of T.
func rows[T any](table []byte) []T {
	size := int(unsafe.Sizeof(*new(T)))
	if len(table) < 4+size {
		return nil
	}
	count := min(uint64(binary.LittleEndian.Uint32(table[:4])), uint64((len(table)-4)/size))
	return unsafe.Slice((*T)(unsafe.Pointer(&table[4])), int(count))
}

// Owners returns the visible established TCP and bound UDP socket owners.
func Owners(ctx context.Context) (map[Socket]Process, error) {
	var tables [4][]byte
	for index, kind := range []struct {
		proc          *windows.LazyProc
		family, class uint32
	}{
		{getExtendedTCPTable, windows.AF_INET, tcpTableOwnerPIDConnections},
		{getExtendedTCPTable, windows.AF_INET6, tcpTableOwnerPIDConnections},
		{getExtendedUDPTable, windows.AF_INET, udpTableOwnerPID},
		{getExtendedUDPTable, windows.AF_INET6, udpTableOwnerPID},
	} {
		table, err := readTable(ctx, kind.proc, kind.family, kind.class)
		if err != nil {
			return nil, err
		}
		tables[index] = table
	}
	owners := make(map[Socket]Process)
	names := make(map[uint32]string)
	add := func(network string, address netip.Addr, port uint32, pid uint32) {
		name, ok := names[pid]
		if !ok {
			handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
			if err == nil {
				buffer := make([]uint16, 32768)
				size := uint32(len(buffer))
				if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err == nil {
					name = filepath.Base(windows.UTF16ToString(buffer[:size]))
				}
				windows.CloseHandle(handle)
			}
			names[pid] = name
		}
		// The port is in network byte order in the low 16 bits.
		swapped := uint16(port)
		owners[Socket{network, netip.AddrPortFrom(address.Unmap(), swapped>>8|swapped<<8)}] = Process{PID: int(pid), Name: name}
	}
	for _, row := range rows[tcpRow](tables[0]) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if row.State == 5 {
			add("tcp", netip.AddrFrom4(row.LocalAddr), row.LocalPort, row.PID)
		}
	}
	for _, row := range rows[tcp6Row](tables[1]) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if row.State == 5 {
			add("tcp", netip.AddrFrom16(row.LocalAddr), row.LocalPort, row.PID)
		}
	}
	for _, row := range rows[udpRow](tables[2]) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		add("udp", netip.AddrFrom4(row.LocalAddr), row.LocalPort, row.PID)
	}
	for _, row := range rows[udp6Row](tables[3]) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		add("udp", netip.AddrFrom16(row.LocalAddr), row.LocalPort, row.PID)
	}
	return owners, nil
}
