package tunproxy

import (
	"encoding/binary"
	"io"
	"net"
)

const (
	// dnsHeaderLen is the length of a DNS message header; a shorter message is no DNS message.
	dnsHeaderLen = 12
	// dnsTruncated is the TC bit in the third byte of a DNS header, set on a reply cut to fit a datagram.
	dnsTruncated = 0x02
)

// appendDNSFrame appends message to dst framed as DNS over TCP frames it: after its length in two big-endian bytes,
// see RFC 1035 section 4.2.2. The conns of this package that carry DNS as a stream frame it so too.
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

// readDNSFrame reads one framed message from r.
func readDNSFrame(r io.Reader) ([]byte, error) {
	var size [2]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return nil, err
	}
	message := make([]byte, binary.BigEndian.Uint16(size[:]))
	if _, err := io.ReadFull(r, message); err != nil {
		return nil, err
	}
	return message, nil
}

// fromDNSPort reports whether addr, the source of a datagram to a client, is port 53.
func fromDNSPort(addr net.Addr) bool {
	if addr == nil {
		return false
	}
	_, port, err := net.SplitHostPort(addr.String())
	return err == nil && port == "53"
}
