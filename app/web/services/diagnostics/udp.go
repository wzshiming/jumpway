package diagnostics

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/wzshiming/jumpway/engine/api"
)

// STUNServers are the STUN servers POST /udp asks for the address of its socket: two, of different addresses, so
// that the mappings they see tell what NAT the way goes out through.
var STUNServers = []string{"stun.l.google.com:19302", "stun.cloudflare.com:3478"}

const (
	// stunTries are how many times a binding request is sent to a server before it is given up, UDP losing some.
	stunTries = 3
	// stunWait is how long an answer is waited for, after each try.
	stunWait = time.Second
	// stunMagic is the magic cookie of RFC 5389.
	stunMagic = 0x2112A442
)

// STUNMapping is the address a STUN server saw a datagram through a way come from.
type STUNMapping struct {
	// Server is the STUN server, host:port.
	Server string `json:"server"`
	// Mapped is the address, ip:port; empty when the server did not answer.
	Mapped string `json:"mapped,omitempty"`
	// RTT is how long the answer took to come, in milliseconds.
	RTT float64 `json:"rtt,omitempty"`
	// Error is why the server did not answer.
	Error string `json:"error,omitempty"`
}

// UDPTest is what the STUN servers saw of the datagrams of one socket through a way.
type UDPTest struct {
	Via      api.ProbeVia  `json:"via"`
	Mappings []STUNMapping `json:"mappings"`
	// NAT is how the way maps the socket: cone when every server saw the same address, the mapping not depending on
	// where the datagrams go, as games and calls work best through; symmetric when they saw different ones; empty when
	// fewer than two servers answered.
	NAT string `json:"nat,omitempty"`
	// Error is why no datagram could be sent.
	Error string `json:"error,omitempty"`
}

// TestUDP sends STUN binding requests through the way of a rule, a node or directly, from one socket to two servers,
// and tells whether UDP passes, the address it comes from and the kind of NAT the way maps it by
// #route:"POST /udp"#
func (s *DiagnosticsService) TestUDP(ctx context.Context, request *ViaRequest) (test *UDPTest, err error) {
	if request == nil {
		return nil, errors.New("no way to test")
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	result := &UDPTest{Via: request.Via, Mappings: []STUNMapping{}}
	conn, err := s.prober.ProbePacket(ctx, request.Via)
	if err != nil {
		result.Error = err.Error()
		return result, nil
	}
	defer conn.Close()
	// The socket is read apart, so that a way that drops the datagrams, or a socket that keeps no read deadline,
	// cannot hold a try past its wait; closing the socket ends the reading.
	packets := readPackets(conn)
	// The names of the servers are resolved over DNS over HTTPS through the way, as a fake address a capture hands
	// this machine's resolver would lead nowhere; see resolveIPv4 for the ways that may ask that resolver.
	transport, _ := s.prober.ProbeTransport(ctx, request.Via)
	for _, server := range STUNServers {
		mapping := STUNMapping{Server: server}
		addr, rtt, err := stunBinding(ctx, conn, packets, transport, request.Via, server)
		if err != nil {
			mapping.Error = probeError(ctx, err)
		} else {
			mapping.Mapped, mapping.RTT = addr.String(), float64(rtt.Microseconds())/1000
		}
		result.Mappings = append(result.Mappings, mapping)
	}
	result.NAT = natKind(result.Mappings)
	return result, nil
}

// natKind tells the NAT by the addresses the servers saw, see UDPTest.NAT.
func natKind(mappings []STUNMapping) string {
	var seen []string
	for _, mapping := range mappings {
		if mapping.Mapped != "" {
			seen = append(seen, mapping.Mapped)
		}
	}
	if len(seen) < 2 {
		return ""
	}
	for _, mapped := range seen[1:] {
		if mapped != seen[0] {
			return "symmetric"
		}
	}
	return "cone"
}

// stunBinding asks server, over conn, the address it sees conn come from, and how long it took to answer.
func stunBinding(ctx context.Context, conn net.PacketConn, packets packetStream, transport http.RoundTripper, via api.ProbeVia, server string) (netip.AddrPort, time.Duration, error) {
	host, port, err := net.SplitHostPort(server)
	if err != nil {
		return netip.AddrPort{}, 0, err
	}
	ip, err := resolveIPv4(ctx, transport, via, host)
	if err != nil {
		return netip.AddrPort{}, 0, err
	}
	addr, err := net.ResolveUDPAddr("udp", net.JoinHostPort(ip.String(), port))
	if err != nil {
		return netip.AddrPort{}, 0, err
	}
	request := make([]byte, 20)
	binary.BigEndian.PutUint16(request[0:], 0x0001)
	binary.BigEndian.PutUint32(request[4:], stunMagic)
	_, _ = rand.Read(request[8:20])
	for range stunTries {
		start := time.Now()
		if _, err := conn.WriteTo(request, addr); err != nil {
			return netip.AddrPort{}, 0, err
		}
		wait := time.NewTimer(stunWait)
	try:
		for {
			select {
			case <-ctx.Done():
				wait.Stop()
				return netip.AddrPort{}, 0, ctx.Err()
			case <-wait.C:
				break try
			case packet, ok := <-packets.ch:
				if !ok {
					wait.Stop()
					return netip.AddrPort{}, 0, packets.err()
				}
				mapped, err := parseSTUN(packet, request[8:20])
				if errors.Is(err, errOtherTransaction) {
					continue
				}
				wait.Stop()
				return mapped, time.Since(start), err
			}
		}
	}
	return netip.AddrPort{}, 0, fmt.Errorf("no answer after %d tries", stunTries)
}

// packetStream are the datagrams a socket reads, closed once reading fails, with why.
type packetStream struct {
	ch   chan []byte
	fail *error
}

// readPackets reads conn until it fails.
func readPackets(conn net.PacketConn) packetStream {
	var failure error
	stream := packetStream{ch: make(chan []byte, 16), fail: &failure}
	go func() {
		defer close(stream.ch)
		for {
			buf := make([]byte, 1500)
			n, _, err := conn.ReadFrom(buf)
			if err != nil {
				failure = err
				return
			}
			select {
			case stream.ch <- buf[:n]:
			default: // Nobody reads so many: the oldest answers are enough.
			}
		}
	}()
	return stream
}

// err is why reading ended, once the stream is closed.
func (s packetStream) err() error {
	if *s.fail == nil {
		return errors.New("the socket closed")
	}
	return *s.fail
}

// DoHURLs, with %s a name, answer its A records as JSON: each is asked when those before it failed.
var DoHURLs = []string{
	"https://cloudflare-dns.com/dns-query?name=%s&type=A",
	"https://dns.google/resolve?name=%s&type=A",
}

// dohWait bounds one question to a server of DoHURLs, so that one that never answers leaves time for the next.
const dohWait = 3 * time.Second

// resolveIPv4 is an IPv4 address of host: by DoHURLs through transport, and, for the direct way alone, by this
// machine's resolver should they fail: through a proxy, a lookup of this machine's own would go around it. What goes as
// another process asks that resolver alone, as the process would; a fake address it answers is one the capture knows.
func resolveIPv4(ctx context.Context, transport http.RoundTripper, via api.ProbeVia, host string) (netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip, nil
	}
	failure := errors.New("the way has no transport")
	if !via.Process && transport != nil {
		for _, server := range DoHURLs {
			ip, err := resolveDoH(ctx, transport, fmt.Sprintf(server, url.QueryEscape(host)))
			if err == nil {
				return ip, nil
			}
			failure = fmt.Errorf("%s: %w", hostOf(server), err)
		}
	}
	if via.Rule != "" || via.Node != "" {
		return netip.Addr{}, fmt.Errorf("resolve %s through the way: %w", host, failure)
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
	if err != nil {
		return netip.Addr{}, err
	}
	return ips[0], nil
}

// resolveDoH is the first A record target answers through transport.
func resolveDoH(ctx context.Context, transport http.RoundTripper, target string) (netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, dohWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return netip.Addr{}, err
	}
	req.Header.Set("Accept", "application/dns-json")
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return netip.Addr{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return netip.Addr{}, fmt.Errorf("answered %s", resp.Status)
	}
	var answer struct {
		Answer []struct {
			Type int    `json:"type"`
			Data string `json:"data"`
		} `json:"Answer"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&answer); err != nil {
		return netip.Addr{}, err
	}
	for _, record := range answer.Answer {
		if ip, err := netip.ParseAddr(record.Data); err == nil && record.Type == 1 && ip.Is4() {
			return ip, nil
		}
	}
	return netip.Addr{}, errors.New("the answer holds no IPv4 address")
}

var errOtherTransaction = errors.New("the answer is of another request")

// parseSTUN reads the mapped address of a binding success response to the request of transaction.
func parseSTUN(msg, transaction []byte) (netip.AddrPort, error) {
	if len(msg) < 20 || binary.BigEndian.Uint32(msg[4:]) != stunMagic || !bytes.Equal(msg[8:20], transaction) {
		return netip.AddrPort{}, errOtherTransaction
	}
	if kind := binary.BigEndian.Uint16(msg[0:]); kind != 0x0101 {
		return netip.AddrPort{}, fmt.Errorf("answered message type %#04x", kind)
	}
	length := int(binary.BigEndian.Uint16(msg[2:]))
	attrs := msg[20:min(len(msg), 20+length)]
	var mapped netip.AddrPort
	for len(attrs) >= 4 {
		kind, size := binary.BigEndian.Uint16(attrs[0:]), int(binary.BigEndian.Uint16(attrs[2:]))
		if len(attrs) < 4+size {
			break
		}
		value := attrs[4 : 4+size]
		switch kind {
		case 0x0020: // XOR-MAPPED-ADDRESS
			if addr, ok := stunAddress(value, true, msg[4:20]); ok {
				return addr, nil
			}
		case 0x0001: // MAPPED-ADDRESS
			if addr, ok := stunAddress(value, false, nil); ok {
				mapped = addr
			}
		}
		attrs = attrs[4+(size+3)&^3:]
	}
	if mapped.IsValid() {
		return mapped, nil
	}
	return netip.AddrPort{}, errors.New("the answer holds no mapped address")
}

// stunAddress reads an address attribute, xored with the magic cookie and the transaction when xor.
func stunAddress(value []byte, xor bool, key []byte) (netip.AddrPort, bool) {
	if len(value) < 8 {
		return netip.AddrPort{}, false
	}
	port := binary.BigEndian.Uint16(value[2:])
	ip := bytes.Clone(value[4:])
	if xor {
		port ^= stunMagic >> 16
		for i := range ip {
			ip[i] ^= key[i]
		}
	}
	switch {
	case value[1] == 0x01 && len(ip) == 4, value[1] == 0x02 && len(ip) == 16:
		addr, _ := netip.AddrFromSlice(ip)
		return netip.AddrPortFrom(addr, port), true
	}
	return netip.AddrPort{}, false
}
