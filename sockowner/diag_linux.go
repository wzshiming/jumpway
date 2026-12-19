//go:build linux

package sockowner

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"os"

	"golang.org/x/sys/unix"
)

// The sockets are read with a sock_diag dump over netlink, see sock_diag(7), which leaves out in the kernel the TCP
// sockets in states other than established, such as the many in TIME_WAIT, where /proc/net/tcp prints each as text.

const (
	// inetDiagReqV2Size and inetDiagMsgSize are the sizes of struct inet_diag_req_v2 and struct inet_diag_msg.
	inetDiagReqV2Size = 56
	inetDiagMsgSize   = 72
	// tcpEstablished is TCP_ESTABLISHED, the state of an established socket, as the bit of a state mask.
	tcpEstablished = 1
	// allStates is the state mask of every socket.
	allStates = 0xffffffff

	// inetDiagReqBytecode is INET_DIAG_REQ_BYTECODE, the attribute of a request that carries a filter.
	inetDiagReqBytecode = 1
	// inetDiagBCJmp and inetDiagBCSCond are the codes INET_DIAG_BC_JMP and INET_DIAG_BC_S_COND of struct
	// inet_diag_bc_op.
	inetDiagBCJmp   = 1
	inetDiagBCSCond = 7
	// bcOpSize is the size of struct inet_diag_bc_op, and bcCondSize that of an S_COND op followed by its struct
	// inet_diag_hostcond, of family AF_UNSPEC, which has no address after it.
	bcOpSize   = 4
	bcCondSize = bcOpSize + 8
	// maxFilterPorts bounds the ports of a filter: the kernel runs the filter on every socket, and the attribute
	// that carries it is at most 64 KiB; a dump for more ports takes every socket, and is filtered here.
	maxFilterPorts = 256
)

// readDiag reads the sockets of protocol, unix.IPPROTO_TCP or unix.IPPROTO_UDP, of both families, in the states
// of the mask states.
func readDiag(protocol uint8, states uint32) ([]procSocket, error) {
	return readDiagFiltered([]uint8{unix.AF_INET, unix.AF_INET6}, protocol, states, nil)
}

// readDiagFiltered reads the sockets of protocol of families, in the states of the mask states, and, unless ports is
// nil, on a local port among ports alone, as the kernel filters them with portFilter; past maxFilterPorts ports it
// reads them all, for the caller to filter.
func readDiagFiltered(families []uint8, protocol uint8, states uint32, ports []uint16) ([]procSocket, error) {
	var filter []byte
	if ports != nil {
		if len(ports) == 0 {
			return nil, nil
		}
		if len(ports) <= maxFilterPorts {
			filter = portFilter(ports)
		}
	}
	fd, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.NETLINK_SOCK_DIAG)
	if err != nil {
		return nil, os.NewSyscallError("socket", err)
	}
	defer unix.Close(fd)
	if err := unix.Bind(fd, &unix.SockaddrNetlink{Family: unix.AF_NETLINK}); err != nil {
		return nil, os.NewSyscallError("bind", err)
	}
	var sockets []procSocket
	buf := make([]byte, 64<<10)
	for seq, family := range families {
		if err := unix.Sendto(fd, diagRequest(uint32(seq+1), family, protocol, states, filter), 0, &unix.SockaddrNetlink{Family: unix.AF_NETLINK}); err != nil {
			return nil, os.NewSyscallError("sendto", err)
		}
		if sockets, err = readDiagReplies(fd, buf, uint32(seq+1), sockets); err != nil {
			return nil, err
		}
	}
	return sockets, nil
}

// diagRequest is the netlink message that dumps the sockets of family and protocol in states, which filter, unless
// empty, the bytecode of an INET_DIAG_REQ_BYTECODE attribute, narrows further.
func diagRequest(seq uint32, family, protocol uint8, states uint32, filter []byte) []byte {
	size := unix.NLMSG_HDRLEN + inetDiagReqV2Size
	if len(filter) != 0 {
		size += unix.SizeofNlAttr + len(filter)
	}
	msg := make([]byte, size)
	binary.NativeEndian.PutUint32(msg[0:], uint32(len(msg)))
	binary.NativeEndian.PutUint16(msg[4:], unix.SOCK_DIAG_BY_FAMILY)
	binary.NativeEndian.PutUint16(msg[6:], unix.NLM_F_REQUEST|unix.NLM_F_DUMP)
	binary.NativeEndian.PutUint32(msg[8:], seq)
	req := msg[unix.NLMSG_HDRLEN:]
	req[0], req[1] = family, protocol
	binary.NativeEndian.PutUint32(req[4:], states)
	if len(filter) != 0 {
		attr := req[inetDiagReqV2Size:]
		binary.NativeEndian.PutUint16(attr[0:], uint16(unix.SizeofNlAttr+len(filter)))
		binary.NativeEndian.PutUint16(attr[2:], inetDiagReqBytecode)
		copy(attr[unix.SizeofNlAttr:], filter)
	}
	return msg
}

// portFilter is the inet_diag bytecode that keeps the sockets whose local port is among ports, as `ss sport = :A or sport = :B` compiles it.
//
// The kernel runs the bytecode as a program: each op, a struct inet_diag_bc_op, moves on by its yes or its no field,
// in bytes, as its condition holds or not, and the socket is kept if the program ends exactly at its end, and left out
// if it jumps past it. The kernel checks, before it runs it, that each yes moves on to the op right after, as the
// chain of yes jumps must reach every op a no jumps to. So each port is an S_COND op, whose struct
// inet_diag_hostcond of family AF_UNSPEC and prefix length 0 compares the port alone; it holds on to a JMP op, which
// always takes its no to the end, keeping the socket, and on its no skips that JMP to the next port. The last port has
// no JMP after it: it holds on to the end, and its no jumps past the end, by 4 bytes, as the kernel lets a no do.
// S_COND is used rather than S_EQ, which compares the port alone too, as S_EQ came only with Linux 4.16.
func portFilter(ports []uint16) []byte {
	size := len(ports)*(bcCondSize+bcOpSize) - bcOpSize
	bc := make([]byte, size)
	op := func(at int, code uint8, yes uint8, no uint16) {
		bc[at], bc[at+1] = code, yes
		binary.NativeEndian.PutUint16(bc[at+2:], no)
	}
	at := 0
	for _, port := range ports {
		// The condition holds on to what follows, and skips its JMP when it does not.
		op(at, inetDiagBCSCond, bcCondSize, bcCondSize+bcOpSize)
		cond := bc[at+bcOpSize:]
		cond[0], cond[1] = unix.AF_UNSPEC, 0
		binary.NativeEndian.PutUint32(cond[4:], uint32(port))
		at += bcCondSize
		if at < size {
			op(at, inetDiagBCJmp, bcOpSize, uint16(size-at))
			at += bcOpSize
		}
	}
	return bc
}

// readDiagReplies reads the replies to the dump of seq until its end, appending their sockets to sockets.
func readDiagReplies(fd int, buf []byte, seq uint32, sockets []procSocket) ([]procSocket, error) {
	for {
		n, _, err := unix.Recvfrom(fd, buf, 0)
		if err != nil {
			return nil, os.NewSyscallError("recvfrom", err)
		}
		for msg := buf[:n]; len(msg) >= unix.NLMSG_HDRLEN; {
			size := int(binary.NativeEndian.Uint32(msg[0:]))
			if size < unix.NLMSG_HDRLEN || size > len(msg) {
				return nil, errors.New("sock_diag: malformed reply")
			}
			kind, data := binary.NativeEndian.Uint16(msg[4:]), msg[unix.NLMSG_HDRLEN:size]
			if binary.NativeEndian.Uint32(msg[8:]) == seq {
				switch kind {
				case unix.NLMSG_DONE:
					return sockets, nil
				case unix.NLMSG_ERROR:
					if len(data) >= 4 {
						if errno := -int32(binary.NativeEndian.Uint32(data)); errno != 0 {
							return nil, os.NewSyscallError("sock_diag", unix.Errno(errno))
						}
					}
					return nil, errors.New("sock_diag: error reply")
				case unix.SOCK_DIAG_BY_FAMILY:
					if socket, ok := parseDiagMsg(data); ok {
						sockets = append(sockets, socket)
					}
				}
			}
			msg = msg[min(len(msg), (size+unix.NLMSG_ALIGNTO-1)&^(unix.NLMSG_ALIGNTO-1)):]
		}
	}
}

// parseDiagMsg reads the local and remote addresses and the inode of a struct inet_diag_msg.
func parseDiagMsg(data []byte) (procSocket, bool) {
	if len(data) < inetDiagMsgSize {
		return procSocket{}, false
	}
	family := data[0]
	id := data[4:52]
	address := func(port, addr []byte) netip.AddrPort {
		var ip netip.Addr
		if family == unix.AF_INET {
			ip = netip.AddrFrom4([4]byte(addr[:4]))
		} else {
			ip = netip.AddrFrom16([16]byte(addr[:16])).Unmap()
		}
		return netip.AddrPortFrom(ip, binary.BigEndian.Uint16(port))
	}
	inode := binary.NativeEndian.Uint32(data[68:72])
	return procSocket{
		socket: socket{local: address(id[0:2], id[4:20]), remote: address(id[2:4], id[20:36])},
		inode:  uint64(inode),
	}, true
}
