package metrics

import (
	"context"
	"net"
	"net/netip"
	"testing"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/proxy"
	"golang.org/x/net/dns/dnsmessage"
)

func TestRegistryNamesTargetsByDNSReplies(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "tun"}}, "tun", ttTUNPrefixes)
	registry.lookup = nil
	name := dnsmessage.MustNewName("Example.COM.")
	reply, err := (&dnsmessage.Message{
		Header:    dnsmessage.Header{Response: true},
		Questions: []dnsmessage.Question{{Name: name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}},
		Answers: []dnsmessage.Resource{
			{Header: dnsmessage.ResourceHeader{Name: name, Class: dnsmessage.ClassINET}, Body: &dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName("edge.example.net.")}},
			{Header: dnsmessage.ResourceHeader{Name: name, Class: dnsmessage.ClassINET}, Body: &dnsmessage.AResource{A: [4]byte{192, 0, 2, 80}}},
			{Header: dnsmessage.ResourceHeader{Name: name, Class: dnsmessage.ClassINET}, Body: &dnsmessage.AAAAResource{AAAA: netip.MustParseAddr("2001:db8::80").As16()}},
		},
	}).Pack()
	if err != nil {
		t.Fatal(err)
	}
	registry.RecordDNS(reply)
	registry.RecordDNS([]byte("not dns"))
	ctx := proxy.WithClientAddr(context.Background(), net.UDPAddrFromAddrPort(netip.MustParseAddrPort("198.18.0.1:50000")))
	for _, target := range []string{"192.0.2.80:443", "[2001:db8::80]:443", "192.0.2.81:443"} {
		conn := registry.Rule("tun").WrapPacketConn(ctx, &ttPacketConn{reads: make(chan ttPacket)})
		if _, err := conn.WriteTo([]byte("x"), net.UDPAddrFromAddrPort(netip.MustParseAddrPort(target))); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]string{"192.0.2.80:443": "example.com", "[2001:db8::80]:443": "example.com", "192.0.2.81:443": ""}
	rule := registry.Snapshot().Rules[0]
	for _, connection := range rule.Connections {
		if connection.Host != want[connection.Target] {
			t.Errorf("connection to %s has host %q, want %q", connection.Target, connection.Host, want[connection.Target])
		}
	}
	for _, target := range rule.Targets {
		if target.Host != want[target.Address] {
			t.Errorf("target %s has host %q, want %q", target.Address, target.Host, want[target.Address])
		}
	}
	if len(rule.Connections) != 3 || len(rule.Targets) != 3 {
		t.Fatalf("connections %+v and targets %+v, want three each", rule.Connections, rule.Targets)
	}
}
