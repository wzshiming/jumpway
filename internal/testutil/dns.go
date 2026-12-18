package testutil

import (
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

// DNSMessages are a query for example.com of qtype under id, and the reply answering it with one record of TTL 300.
func DNSMessages(id uint16, qtype dnsmessage.Type) (query, reply []byte) {
	question := dnsmessage.Question{Name: dnsmessage.MustNewName("example.com."), Type: qtype, Class: dnsmessage.ClassINET}
	answer := dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: question.Name, Type: qtype, Class: dnsmessage.ClassINET, TTL: 300}}
	if qtype == dnsmessage.TypeAAAA {
		answer.Body = &dnsmessage.AAAAResource{AAAA: netip.MustParseAddr("2001:db8::80").As16()}
	} else {
		answer.Body = &dnsmessage.AResource{A: [4]byte{192, 0, 2, 80}}
	}
	query, err := (&dnsmessage.Message{Header: dnsmessage.Header{ID: id, RecursionDesired: true}, Questions: []dnsmessage.Question{question}}).Pack()
	if err != nil {
		panic(err)
	}
	reply, err = (&dnsmessage.Message{
		Header:    dnsmessage.Header{ID: id, Response: true, RecursionDesired: true, RecursionAvailable: true},
		Questions: []dnsmessage.Question{question},
		Answers:   []dnsmessage.Resource{answer},
	}).Pack()
	if err != nil {
		panic(err)
	}
	return query, reply
}

// DNSQuery is a well-formed DNS query for example.com A under ID 0x4242, which a DNS handler asks upstream; one that
// does not parse it answers itself.
func DNSQuery() []byte {
	query, _ := DNSMessages(0x4242, dnsmessage.TypeA)
	return query
}

// A DNSServer serves the A and AAAA records of a zone on the loopback, see DNSZone.
type DNSServer struct {
	// UDP and TCP are where it answers over each, at ports of their own: a port free over both is not found on every
	// machine, as Windows keeps ranges of TCP ports out of reach.
	UDP, TCP netip.AddrPort
	// Queries counts the queries it got, over either.
	Queries atomic.Int32
}

// DNSZone serves the A and AAAA records of zone, its domains in lower case without their trailing dot, over UDP and
// TCP on the loopback until t ends: each domain of zone gets its addresses of the family asked, with a TTL of 300, and
// every other domain NXDOMAIN.
func DNSZone(t testing.TB, zone map[string][]netip.Addr) *DNSServer {
	t.Helper()
	packet, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { packet.Close() })
	stream, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stream.Close() })
	server := &DNSServer{
		UDP: netip.MustParseAddrPort(packet.LocalAddr().String()),
		TCP: netip.MustParseAddrPort(stream.Addr().String()),
	}
	answer := func(query []byte) []byte {
		server.Queries.Add(1)
		return zoneReply(zone, query)
	}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, addr, err := packet.ReadFrom(buf)
			if err != nil {
				return
			}
			if reply := answer(buf[:n]); reply != nil {
				packet.WriteTo(reply, addr)
			}
		}
	}()
	go func() {
		for {
			conn, err := stream.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				for {
					var size [2]byte
					if _, err := io.ReadFull(conn, size[:]); err != nil {
						return
					}
					query := make([]byte, binary.BigEndian.Uint16(size[:]))
					if _, err := io.ReadFull(conn, query); err != nil {
						return
					}
					if reply := answer(query); reply != nil {
						conn.Write(binary.BigEndian.AppendUint16(nil, uint16(len(reply))))
						conn.Write(reply)
					}
				}
			}()
		}
	}()
	return server
}

// zoneReply is the reply of zone to query, see DNSZone, nil for a query that does not parse.
func zoneReply(zone map[string][]netip.Addr, query []byte) []byte {
	var p dnsmessage.Parser
	header, err := p.Start(query)
	if err != nil {
		return nil
	}
	question, err := p.Question()
	if err != nil {
		return nil
	}
	reply := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: header.ID, Response: true, RecursionDesired: header.RecursionDesired, RecursionAvailable: true},
		Questions: []dnsmessage.Question{question},
	}
	addrs, ok := zone[strings.TrimSuffix(strings.ToLower(question.Name.String()), ".")]
	if !ok {
		reply.RCode = dnsmessage.RCodeNameError
	}
	for _, addr := range addrs {
		h := dnsmessage.ResourceHeader{Name: question.Name, Type: question.Type, Class: dnsmessage.ClassINET, TTL: 300}
		switch {
		case addr.Is4() && question.Type == dnsmessage.TypeA:
			reply.Answers = append(reply.Answers, dnsmessage.Resource{Header: h, Body: &dnsmessage.AResource{A: addr.As4()}})
		case addr.Is6() && question.Type == dnsmessage.TypeAAAA:
			reply.Answers = append(reply.Answers, dnsmessage.Resource{Header: h, Body: &dnsmessage.AAAAResource{AAAA: addr.As16()}})
		}
	}
	packed, err := reply.Pack()
	if err != nil {
		return nil
	}
	return packed
}
