// The /proc/net parser is built on every platform, not just Linux, so that the
// tests cover it everywhere.

package sockowner

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"io"
	"net/netip"
	"strconv"
	"strings"
)

// procTCPEstablished is the st column of an established TCP socket (TCP_ESTABLISHED).
const procTCPEstablished = "01"

// procSocket is a socket from a /proc/net table, such as /proc/net/tcp or /proc/net/udp6.
type procSocket struct {
	socket
	inode uint64
}

// parseProcNet reads the sockets of a /proc/net table; state, unless empty, keeps only those in
// that state, as procTCPEstablished the established TCP sockets.
func parseProcNet(reader io.Reader, state string) []procSocket {
	var sockets []procSocket
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 || state != "" && fields[3] != state {
			continue
		}
		local, ok := parseProcAddress(fields[1])
		if !ok {
			continue
		}
		remote, ok := parseProcAddress(fields[2])
		if !ok {
			continue
		}
		inode, err := strconv.ParseUint(fields[9], 10, 64)
		if err != nil {
			continue
		}
		sockets = append(sockets, procSocket{socket: socket{local: local, remote: remote}, inode: inode})
	}
	return sockets
}

func parseProcAddress(field string) (netip.AddrPort, bool) {
	host, portText, ok := strings.Cut(field, ":")
	if !ok || (len(host) != 8 && len(host) != 32) || len(portText) != 4 {
		return netip.AddrPort{}, false
	}
	addressBytes, err := hex.DecodeString(host)
	if err != nil {
		return netip.AddrPort{}, false
	}
	port, err := strconv.ParseUint(portText, 16, 16)
	if err != nil {
		return netip.AddrPort{}, false
	}
	for offset := 0; offset < len(addressBytes); offset += 4 {
		word := addressBytes[offset : offset+4]
		binary.BigEndian.PutUint32(word, binary.NativeEndian.Uint32(word))
	}
	var address netip.Addr
	if len(addressBytes) == 4 {
		address = netip.AddrFrom4([4]byte(addressBytes))
	} else {
		address = netip.AddrFrom16([16]byte(addressBytes))
	}
	return netip.AddrPortFrom(address.Unmap(), uint16(port)), true
}
