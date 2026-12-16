package testutil

import (
	"net/netip"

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
