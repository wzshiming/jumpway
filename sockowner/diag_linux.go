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
)

// readDiag reads the sockets of protocol, unix.IPPROTO_TCP or unix.IPPROTO_UDP, of both families, in the states
// of the mask states.
func readDiag(protocol uint8, states uint32) ([]procSocket, error) {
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
	for seq, family := range []uint8{unix.AF_INET, unix.AF_INET6} {
		if err := unix.Sendto(fd, diagRequest(uint32(seq+1), family, protocol, states), 0, &unix.SockaddrNetlink{Family: unix.AF_NETLINK}); err != nil {
			return nil, os.NewSyscallError("sendto", err)
		}
		if sockets, err = readDiagReplies(fd, buf, uint32(seq+1), sockets); err != nil {
			return nil, err
		}
	}
	return sockets, nil
}

// diagRequest is the netlink message that dumps the sockets of family and protocol in states.
func diagRequest(seq uint32, family, protocol uint8, states uint32) []byte {
	msg := make([]byte, unix.NLMSG_HDRLEN+inetDiagReqV2Size)
	binary.NativeEndian.PutUint32(msg[0:], uint32(len(msg)))
	binary.NativeEndian.PutUint16(msg[4:], unix.SOCK_DIAG_BY_FAMILY)
	binary.NativeEndian.PutUint16(msg[6:], unix.NLM_F_REQUEST|unix.NLM_F_DUMP)
	binary.NativeEndian.PutUint32(msg[8:], seq)
	req := msg[unix.NLMSG_HDRLEN:]
	req[0], req[1] = family, protocol
	binary.NativeEndian.PutUint32(req[4:], states)
	return msg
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
