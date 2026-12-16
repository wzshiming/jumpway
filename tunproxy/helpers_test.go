package tunproxy

import (
	"encoding/binary"
	"net/netip"
	"testing"
	"time"

	"github.com/wzshiming/tun"
)

// ttWait bounds every wait for something that must happen.
const ttWait = 5 * time.Second

// ttConfig is the device config every Serve test opens.
var ttConfig = tun.Config{Name: "tt", Addresses: []netip.Prefix{netip.MustParsePrefix("198.18.0.1/30")}, MTU: 1500}

// ttClientAddr is the client of the flows and sessions the tests make.
var ttClientAddr = netip.MustParseAddrPort("198.18.0.2:50000")

// ttWithin receives from ch, failing the test when nothing comes within ttWait.
func ttWithin[T any](test *testing.T, ch <-chan T, what string) T {
	test.Helper()
	select {
	case got := <-ch:
		return got
	case <-time.After(ttWait):
		test.Fatalf("%s did not come within %v", what, ttWait)
		var zero T
		return zero
	}
}

// ttUDPPacket is an IPv4 UDP datagram from source to target, without a UDP checksum.
func ttUDPPacket(source, target netip.AddrPort, payload []byte) []byte {
	packet := make([]byte, 28+len(payload))
	packet[0] = 0x45
	binary.BigEndian.PutUint16(packet[2:], uint16(len(packet)))
	packet[8] = 64
	packet[9] = 17
	from, to := source.Addr().As4(), target.Addr().As4()
	copy(packet[12:16], from[:])
	copy(packet[16:20], to[:])
	var sum uint32
	for index := 0; index < 20; index += 2 {
		sum += uint32(binary.BigEndian.Uint16(packet[index:]))
	}
	for sum>>16 != 0 {
		sum = sum&0xffff + sum>>16
	}
	binary.BigEndian.PutUint16(packet[10:], ^uint16(sum))
	binary.BigEndian.PutUint16(packet[20:], source.Port())
	binary.BigEndian.PutUint16(packet[22:], target.Port())
	binary.BigEndian.PutUint16(packet[24:], uint16(8+len(payload)))
	copy(packet[28:], payload)
	return packet
}
