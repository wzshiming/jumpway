package processes

import (
	"net/netip"
	"syscall"

	gnet "github.com/shirou/gopsutil/v4/net"
)

// socket is a parsed TCP or UDP socket with a visible owner.
type socket struct {
	pid    int32
	proto  string
	family int
	state  string
	local  netip.AddrPort
	remote netip.AddrPort
}

func parseSocket(stat gnet.ConnectionStat) (socket, bool) {
	s := socket{pid: stat.Pid, state: stat.Status}
	switch stat.Type {
	case syscall.SOCK_STREAM:
		s.proto = "tcp"
	case syscall.SOCK_DGRAM:
		s.proto = "udp"
		s.state = ""
	default:
		return socket{}, false
	}
	switch stat.Family {
	case syscall.AF_INET:
		s.family = 4
	case syscall.AF_INET6:
		s.family = 6
	default:
		return socket{}, false
	}
	s.local = parseAddr(stat.Laddr, s.family)
	s.remote = parseAddr(stat.Raddr, s.family)
	if s.state == "NONE" {
		s.state = ""
	}
	return s, s.local.IsValid()
}

// parseAddr reads an address, treating "*" and an empty IP as unspecified.
// It returns an invalid AddrPort for an unconnected peer.
func parseAddr(addr gnet.Addr, family int) netip.AddrPort {
	ip, err := netip.ParseAddr(addr.IP)
	if err != nil {
		if addr.IP != "" && addr.IP != "*" {
			return netip.AddrPort{}
		}
		ip = netip.IPv4Unspecified()
		if family == 6 {
			ip = netip.IPv6Unspecified()
		}
	}
	if ip.IsUnspecified() && addr.Port == 0 {
		return netip.AddrPort{}
	}
	return netip.AddrPortFrom(ip.Unmap().WithZone(""), uint16(addr.Port))
}

// unattributed reports whether a socket without a visible owner should be
// counted as hidden. TIME_WAIT sockets belong to no process.
func unattributed(stat gnet.ConnectionStat) bool {
	return stat.Pid == 0 && stat.Status != "TIME_WAIT" && (stat.Type == syscall.SOCK_STREAM || stat.Type == syscall.SOCK_DGRAM)
}

func (s socket) listening() bool {
	if s.proto == "tcp" {
		return s.state == "LISTEN"
	}
	return !s.remote.IsValid()
}

// observable reports whether a direct socket is a connection to its peer: an established TCP
// socket, which leaves out a dial still in progress or a connection closing, or a connected UDP socket.
func observable(s socket) bool {
	if !s.remote.IsValid() {
		return false
	}
	return s.proto == "udp" || s.state == "ESTABLISHED"
}

// addrKey is an address on this machine or a peer's, and its transport: tcp or udp.
type addrKey struct {
	network string
	addr    netip.AddrPort
}
