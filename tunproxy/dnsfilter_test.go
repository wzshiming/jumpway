package tunproxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"slices"
	"testing"

	"github.com/wzshiming/jumpway/internal/testutil"
	"golang.org/x/net/dns/dnsmessage"
)

// ttDualReply is a reply for example.com under id answering with one A and one AAAA record, as to an ANY query.
func ttDualReply(id uint16) []byte {
	name := dnsmessage.MustNewName("example.com.")
	header := func(typ dnsmessage.Type) dnsmessage.ResourceHeader {
		return dnsmessage.ResourceHeader{Name: name, Type: typ, Class: dnsmessage.ClassINET, TTL: 300}
	}
	reply, err := (&dnsmessage.Message{
		Header:    dnsmessage.Header{ID: id, Response: true, RecursionDesired: true, RecursionAvailable: true},
		Questions: []dnsmessage.Question{{Name: name, Type: dnsmessage.TypeALL, Class: dnsmessage.ClassINET}},
		Answers: []dnsmessage.Resource{
			{Header: header(dnsmessage.TypeA), Body: &dnsmessage.AResource{A: [4]byte{192, 0, 2, 80}}},
			{Header: header(dnsmessage.TypeAAAA), Body: &dnsmessage.AAAAResource{AAAA: netip.MustParseAddr("2001:db8::80").As16()}},
		},
	}).Pack()
	if err != nil {
		panic(err)
	}
	return reply
}

// ttAnswerTypes are the types of the answers of reply, failing the test if it does not parse.
func ttAnswerTypes(test *testing.T, reply []byte) []dnsmessage.Type {
	test.Helper()
	var parsed dnsmessage.Message
	if err := parsed.Unpack(reply); err != nil {
		test.Fatalf("reply %x does not parse: %v", reply, err)
	}
	var types []dnsmessage.Type
	for _, answer := range parsed.Answers {
		types = append(types, answer.Header.Type)
	}
	return types
}

func TestFamilyFilterTakesOutTheDisabledFamilies(test *testing.T) {
	if familyFilter(false, false) != nil {
		test.Fatal("familyFilter with both families kept is not nil")
	}
	reply := ttDualReply(0x7777)
	for _, scenario := range []struct {
		name           string
		noIPv4, noIPv6 bool
		want           []dnsmessage.Type
	}{
		{name: "without IPv4", noIPv4: true, want: []dnsmessage.Type{dnsmessage.TypeAAAA}},
		{name: "without IPv6", noIPv6: true, want: []dnsmessage.Type{dnsmessage.TypeA}},
		{name: "without both", noIPv4: true, noIPv6: true},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			got := familyFilter(scenario.noIPv4, scenario.noIPv6)(bytes.Clone(reply))
			if types := ttAnswerTypes(test, got); !slices.Equal(types, scenario.want) {
				test.Fatalf("answers of the filtered reply %v, want %v", types, scenario.want)
			}
			if binary.BigEndian.Uint16(got) != 0x7777 {
				test.Fatalf("filtered reply has ID %#x, want the reply's 0x7777", binary.BigEndian.Uint16(got))
			}
		})
	}
	// What is no DNS reply passes as it is.
	garbage := []byte("not a dns message")
	if got := familyFilter(false, true)(garbage); !bytes.Equal(got, garbage) {
		test.Fatalf("filtered %q, want it unchanged", got)
	}
}

// ttUDPDNSDialer dials each UDP destination as a conn that answers every datagram written with reply under its ID.
type ttUDPDNSDialer struct{ reply []byte }

func (dialer ttUDPDNSDialer) DialContext(_ context.Context, network, address string) (net.Conn, error) {
	return &ttUDPDNSConn{reply: dialer.reply, remote: net.UDPAddrFromAddrPort(netip.MustParseAddrPort(address)), answers: make(chan []byte, 4), closed: make(chan struct{})}, nil
}

type ttUDPDNSConn struct {
	net.Conn
	reply   []byte
	remote  net.Addr
	answers chan []byte
	closed  chan struct{}
}

func (conn *ttUDPDNSConn) Write(b []byte) (int, error) {
	answer := bytes.Clone(conn.reply)
	copy(answer[:2], b[:2])
	conn.answers <- answer
	return len(b), nil
}

func (conn *ttUDPDNSConn) Read(b []byte) (int, error) {
	select {
	case answer := <-conn.answers:
		return copy(b, answer), nil
	case <-conn.closed:
		return 0, net.ErrClosed
	}
}

func (conn *ttUDPDNSConn) RemoteAddr() net.Addr { return conn.remote }
func (conn *ttUDPDNSConn) LocalAddr() net.Addr  { return &net.UDPAddr{} }
func (conn *ttUDPDNSConn) Close() error {
	select {
	case <-conn.closed:
	default:
		close(conn.closed)
	}
	return nil
}

func TestHandlerDNSAsUDPKeepsBackTheDisabledFamily(test *testing.T) {
	reply := ttDualReply(0)
	for _, scenario := range []struct {
		name    string
		network string
		opts    Options
		want    []dnsmessage.Type
	}{
		{name: "UDP without IPv6", network: "udp", opts: Options{NoIPv6: true}, want: []dnsmessage.Type{dnsmessage.TypeA}},
		{name: "UDP without IPv4", network: "udp", opts: Options{NoIPv4: true}, want: []dnsmessage.Type{dnsmessage.TypeAAAA}},
		{name: "TCP without IPv6", network: "tcp", opts: Options{NoIPv6: true}, want: []dnsmessage.Type{dnsmessage.TypeA}},
		{name: "UDP with both families", network: "udp", want: []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA}},
		{name: "TCP with both families", network: "tcp", want: []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			opts := scenario.opts
			opts.DNS.AsUDP = true
			var replies [][]byte
			opts.DNSReply = func(reply []byte) { replies = append(replies, bytes.Clone(reply)) }
			if scenario.network == "udp" {
				opts.Dialer = ttUDPDNSDialer{reply: reply}
			} else {
				opts.Dialer = &ttDNSServer{reply: reply}
			}
			query, _ := testutil.DNSMessages(0x6161, dnsmessage.TypeALL)
			got := ttAsk(test, Handler(opts), scenario.network, ttClientAddr, query)
			if types := ttAnswerTypes(test, got); !slices.Equal(types, scenario.want) {
				test.Fatalf("answers %v, want %v", types, scenario.want)
			}
			if binary.BigEndian.Uint16(got) != 0x6161 {
				test.Fatalf("reply ID %#x, want the query's 0x6161", binary.BigEndian.Uint16(got))
			}
			if scenario.network == "udp" && (len(replies) != 1 || !bytes.Equal(replies[0], got)) {
				test.Fatalf("DNSReply saw %d replies, want the one the client got", len(replies))
			}
		})
	}
}

func TestDNSFilterStreamConnFiltersMessagesSplitAcrossWrites(test *testing.T) {
	reply := ttDualReply(0x0102)
	framed := append(binary.BigEndian.AppendUint16(nil, uint16(len(reply))), reply...)
	stream := append(bytes.Clone(framed), framed...)
	client, far := net.Pipe()
	defer client.Close()
	defer far.Close()
	conn := &dnsFilterStreamConn{Conn: client, filter: familyFilter(false, true)}
	go func() {
		// One byte, then the rest of the first message and the start of the second, then the rest.
		for _, chunk := range [][]byte{stream[:1], stream[1 : len(framed)+3], stream[len(framed)+3:]} {
			if n, err := conn.Write(chunk); err != nil || n != len(chunk) {
				test.Errorf("Write of %d bytes = %d, %v; want all of them", len(chunk), n, err)
				return
			}
		}
	}()
	for index := range 2 {
		var size [2]byte
		if _, err := io.ReadFull(far, size[:]); err != nil {
			test.Fatal(err)
		}
		message := make([]byte, binary.BigEndian.Uint16(size[:]))
		if _, err := io.ReadFull(far, message); err != nil {
			test.Fatal(err)
		}
		if types := ttAnswerTypes(test, message); !slices.Equal(types, []dnsmessage.Type{dnsmessage.TypeA}) {
			test.Fatalf("message %d has answers %v, want the A record alone", index, types)
		}
	}
}
