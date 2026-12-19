//go:build linux

package sockowner

import (
	"bytes"
	"encoding/binary"
	"net"
	"net/netip"
	"slices"
	"testing"

	"golang.org/x/sys/unix"
)

// auditFilter checks bc as the kernel does before it runs it, see inet_diag_bc_audit, for the ops portFilter uses.
func auditFilter(bc []byte) bool {
	// validTarget is valid_cc: whether the op cc bytes before the end is one the chain of yes jumps reaches.
	validTarget := func(cc int) bool {
		for at, size := 0, len(bc); size >= 0; {
			if cc > size {
				return false
			}
			if cc == size {
				return true
			}
			yes := int(bc[at+1])
			if yes < bcOpSize || yes&3 != 0 {
				return false
			}
			size -= yes
			at += yes
		}
		return false
	}
	for at, size := 0, len(bc); size > 0; {
		if size < bcOpSize {
			return false
		}
		code, yes, no := bc[at], int(bc[at+1]), int(binary.NativeEndian.Uint16(bc[at+2:]))
		minSize := bcOpSize
		switch code {
		case inetDiagBCSCond:
			// valid_hostcond, for a condition of family AF_UNSPEC, which has no address.
			if size < bcCondSize || bc[at+bcOpSize] != unix.AF_UNSPEC || bc[at+bcOpSize+1] != 0 {
				return false
			}
			minSize = bcCondSize
		case inetDiagBCJmp:
		default:
			return false
		}
		if no < minSize || no > size+4 || no&3 != 0 || no < size && !validTarget(size-no) {
			return false
		}
		if yes < minSize || yes > size+4 || yes&3 != 0 {
			return false
		}
		at += yes
		size -= yes
	}
	return true
}

// runFilter reports whether bc keeps a socket on the local port port, as inet_diag_bc_run runs it.
func runFilter(bc []byte, port uint16) bool {
	at, size := 0, len(bc)
	for size > 0 {
		code, yes, no := bc[at], int(bc[at+1]), int(binary.NativeEndian.Uint16(bc[at+2:]))
		holds := true
		switch code {
		case inetDiagBCJmp:
			holds = false
		case inetDiagBCSCond:
			if want := int32(binary.NativeEndian.Uint32(bc[at+bcOpSize+4:])); want != -1 && want != int32(port) {
				holds = false
			}
		}
		if holds {
			at, size = at+yes, size-yes
		} else {
			at, size = at+no, size-no
		}
	}
	return size == 0
}

func TestPortFilter(t *testing.T) {
	op := func(code, yes uint8, no uint16) []byte {
		return binary.NativeEndian.AppendUint16([]byte{code, yes}, no)
	}
	cond := func(port uint32) []byte {
		b := append(op(inetDiagBCSCond, 12, 16), unix.AF_UNSPEC, 0, 0, 0)
		return binary.NativeEndian.AppendUint32(b, port)
	}
	if got, want := portFilter([]uint16{443}), cond(443); !bytes.Equal(got, want) {
		t.Errorf("portFilter(443) = %x, want %x", got, want)
	}
	want := slices.Concat(cond(80), op(inetDiagBCJmp, 4, 32), cond(443), op(inetDiagBCJmp, 4, 16), cond(8080))
	if got := portFilter([]uint16{80, 443, 8080}); !bytes.Equal(got, want) {
		t.Errorf("portFilter(80, 443, 8080) = %x, want %x", got, want)
	}

	for _, count := range []int{1, 2, 3, 17, maxFilterPorts} {
		var ports []uint16
		for i := range count {
			ports = append(ports, uint16(1000+7*i))
		}
		bc := portFilter(ports)
		if !auditFilter(bc) {
			t.Fatalf("the filter of %d ports does not pass the kernel's audit: %x", count, bc)
		}
		for port := range uint16(1000 + 7*count + 10) {
			if kept, want := runFilter(bc, port), slices.Contains(ports, port); kept != want {
				t.Fatalf("the filter of %d ports keeps port %d: %v, want %v", count, port, kept, want)
			}
		}
	}
}

func TestDiagRequestFilter(t *testing.T) {
	filter := portFilter([]uint16{53, 443})
	msg := diagRequest(7, unix.AF_INET6, unix.IPPROTO_UDP, allStates, filter)
	if size := int(binary.NativeEndian.Uint32(msg)); size != len(msg) || size != unix.NLMSG_HDRLEN+inetDiagReqV2Size+unix.SizeofNlAttr+len(filter) {
		t.Fatalf("the request is %d bytes, says %d", len(msg), size)
	}
	attr := msg[unix.NLMSG_HDRLEN+inetDiagReqV2Size:]
	if size, kind := binary.NativeEndian.Uint16(attr), binary.NativeEndian.Uint16(attr[2:]); int(size) != unix.SizeofNlAttr+len(filter) ||
		kind != inetDiagReqBytecode || !bytes.Equal(attr[unix.SizeofNlAttr:], filter) {
		t.Fatalf("the attribute is %x, want the filter %x as INET_DIAG_REQ_BYTECODE", attr, filter)
	}
	if plain := diagRequest(7, unix.AF_INET6, unix.IPPROTO_UDP, allStates, nil); !bytes.Equal(plain[4:], msg[4:len(plain)]) ||
		int(binary.NativeEndian.Uint32(plain)) != len(plain) {
		t.Fatalf("the request without a filter %x is not the one with it %x but for the filter", plain, msg)
	}
}

// TestDiagFiltered dumps with a filter of the ports of sockets this test opened, and finds them alone.
func TestDiagFiltered(t *testing.T) {
	client, server := dialSelf(t, "tcp4")
	other, _ := dialSelf(t, "tcp4")
	udp, err := net.ListenPacket("udp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	local := addrPort(t, server.LocalAddr())
	families := []uint8{unix.AF_INET, unix.AF_INET6}
	tcp, err := readDiagFiltered(families, unix.IPPROTO_TCP, 1<<tcpEstablished, []uint16{local.Port()})
	if err != nil {
		t.Skip("no sock_diag:", err)
	}
	// The connection to the listener has its two ends on the port, the accepted one locally, the other as its peer.
	if len(tcp) != 1 || tcp[0].local != local || tcp[0].remote != addrPort(t, client.LocalAddr()) || tcp[0].inode == 0 {
		t.Errorf("tcp sockets on port %d = %+v, want the accepted %s alone", local.Port(), tcp, local)
	}
	ports := []uint16{local.Port(), addrPort(t, client.LocalAddr()).Port(), addrPort(t, other.LocalAddr()).Port()}
	if tcp, err = readDiagFiltered(families, unix.IPPROTO_TCP, 1<<tcpEstablished, ports); err != nil {
		t.Fatal(err)
	}
	for _, socket := range tcp {
		if !slices.Contains(ports, socket.local.Port()) {
			t.Errorf("tcp socket %+v is on none of the ports %v", socket, ports)
		}
	}
	if len(tcp) != 3 {
		t.Errorf("tcp sockets on ports %v = %+v, want 3", ports, tcp)
	}
	bound := netip.AddrPortFrom(netip.IPv4Unspecified(), uint16(udp.LocalAddr().(*net.UDPAddr).Port))
	udps, err := readDiagFiltered(families, unix.IPPROTO_UDP, allStates, []uint16{bound.Port()})
	if err != nil {
		t.Fatal(err)
	}
	if len(udps) != 1 || udps[0].local != bound || udps[0].inode == 0 {
		t.Errorf("udp sockets on port %d = %+v, want %s alone", bound.Port(), udps, bound)
	}
	if none, err := readDiagFiltered(families, unix.IPPROTO_UDP, allStates, []uint16{}); err != nil || len(none) != 0 {
		t.Errorf("the sockets of no port = %+v, %v; want none", none, err)
	}
}

func TestFilterOf(t *testing.T) {
	filter := filterOf([]Socket{
		{"tcp", netip.MustParseAddrPort("[::1]:443")},
		{"tcp", netip.MustParseAddrPort("[::1]:443")},
		{"tcp", netip.MustParseAddrPort("[::1]:80")},
	})
	if !slices.Equal(filter.tcp, []uint16{443, 80}) || filter.udp != nil || !slices.Equal(filter.families, []uint8{unix.AF_INET6}) {
		t.Errorf("the filter of IPv6 TCP sockets = %+v, want ports 443 and 80 of TCP, IPv6 alone", filter)
	}
	filter = filterOf([]Socket{{"udp", netip.MustParseAddrPort("127.0.0.1:53")}})
	if filter.tcp != nil || !slices.Equal(filter.udp, []uint16{53}) || !slices.Equal(filter.families, []uint8{unix.AF_INET, unix.AF_INET6}) {
		t.Errorf("the filter of an IPv4 UDP socket = %+v, want port 53 of UDP, of both families", filter)
	}
}

// TestProcSocketsFiltered checks that /proc/net, read where sock_diag is not, is filtered as sock_diag filters.
func TestProcSocketsFiltered(t *testing.T) {
	_, server := dialSelf(t, "tcp4")
	udp, err := net.ListenPacket("udp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	local := addrPort(t, server.LocalAddr())
	tcp, udps, err := readProcSockets(filterOf([]Socket{{"tcp", local}}))
	if err != nil {
		t.Fatal(err)
	}
	if len(tcp) != 1 || tcp[0].local != local || len(udps) != 0 {
		t.Errorf("/proc/net sockets of %s = %+v and udp %+v, want it alone", local, tcp, udps)
	}
	bound := netip.AddrPortFrom(netip.IPv4Unspecified(), uint16(udp.LocalAddr().(*net.UDPAddr).Port))
	tcp, udps, err = readProcSockets(filterOf([]Socket{{"udp", netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), bound.Port())}}))
	if err != nil {
		t.Fatal(err)
	}
	if len(tcp) != 0 || len(udps) != 1 || udps[0].local != bound {
		t.Errorf("/proc/net sockets of udp port %d = %+v and tcp %+v, want %s alone", bound.Port(), udps, tcp, bound)
	}
}

// TestDiagSocketsOneProtocol checks that readDiagSockets dumps only the protocol a filter asks for: a TCP-only filter
// returns no UDP socket while one is open, and a UDP-only filter no TCP socket while a connection is.
func TestDiagSocketsOneProtocol(t *testing.T) {
	_, server := dialSelf(t, "tcp4")
	udp, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	local := addrPort(t, server.LocalAddr())
	tcp, udps, err := readDiagSockets(filterOf([]Socket{{"tcp", local}}))
	if err != nil {
		t.Skip("no sock_diag:", err)
	}
	if len(tcp) != 1 || tcp[0].local != local || len(udps) != 0 {
		t.Errorf("sock_diag sockets of tcp %s = %+v and udp %+v, want it alone and no UDP dump", local, tcp, udps)
	}
	bound := addrPort(t, udp.LocalAddr())
	if tcp, udps, err = readDiagSockets(filterOf([]Socket{{"udp", bound}})); err != nil {
		t.Fatal(err)
	}
	if len(tcp) != 0 || len(udps) != 1 || udps[0].local != bound {
		t.Errorf("sock_diag sockets of udp %s = %+v and tcp %+v, want it alone and no TCP dump", bound, udps, tcp)
	}
}
