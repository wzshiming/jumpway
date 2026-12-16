package tunproxy

import (
	"encoding/binary"
	"net"
)

// appendDNSFrame appends message to dst framed as DNS over TCP frames it: after its length in two big-endian bytes,
// see RFC 1035 section 4.2.2, as the TCP flows to port 53 carry it.
func appendDNSFrame(dst, message []byte) []byte {
	dst = binary.BigEndian.AppendUint16(dst, uint16(len(message)))
	return append(dst, message...)
}

// nextDNSFrame splits the first whole framed message off buf; ok is false while buf does not yet hold one.
func nextDNSFrame(buf []byte) (message, rest []byte, ok bool) {
	if len(buf) < 2 {
		return nil, buf, false
	}
	size := int(binary.BigEndian.Uint16(buf))
	if len(buf) < 2+size {
		return nil, buf, false
	}
	return buf[2 : 2+size], buf[2+size:], true
}

// fromDNSPort reports whether addr, the source of a datagram to a client, is port 53.
func fromDNSPort(addr net.Addr) bool {
	if addr == nil {
		return false
	}
	_, port, err := net.SplitHostPort(addr.String())
	return err == nil && port == "53"
}
