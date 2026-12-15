package metrics

import (
	"context"
	"net"
	"net/netip"
	"reflect"
	"testing"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/proxy"
	"github.com/wzshiming/jumpway/sockowner"
)

func TestLiveClients(t *testing.T) {
	registry := NewRegistry()
	registry.lookup = func(context.Context) (map[sockowner.Socket]sockowner.Process, error) {
		t.Error("LiveClients resolved processes")
		return nil, nil
	}
	registry.Sync([]config.Rule{{Name: "a"}, {Name: "b"}}, "", nil)
	dial := func(rule *Rule, client net.Addr, target string) {
		inner, peer := net.Pipe()
		closeOnCleanup(t, peer)
		ctx := context.Background()
		if client != nil {
			ctx = proxy.WithClientAddr(ctx, client)
		}
		connected, err := rule.WrapDialer(bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
			return inner, nil
		})).DialContext(ctx, "tcp", target)
		if err != nil {
			t.Fatal(err)
		}
		closeOnCleanup(t, connected)
	}
	dial(registry.Rule("a"), &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 1001}, "example.com:443")
	dial(registry.Rule("b"), &net.TCPAddr{IP: net.ParseIP("::ffff:127.0.0.1"), Port: 1002}, "example.org:80")
	dial(registry.Rule("a"), nil, "example.net:22")
	// A client that reached this machine over UDP, such as a SOCKS5 UDP association, keeps its transport.
	dial(registry.Rule("b"), &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 1003}, "example.org:53")
	want := []LiveClient{
		{ID: 1, Rule: "a", Network: "tcp", Client: netip.MustParseAddrPort("127.0.0.1:1001"), Target: "example.com:443"},
		{ID: 2, Rule: "b", Network: "tcp", Client: netip.MustParseAddrPort("127.0.0.1:1002"), Target: "example.org:80"},
		{ID: 4, Rule: "b", Network: "udp", Client: netip.MustParseAddrPort("127.0.0.1:1003"), Target: "example.org:53"},
	}
	if got := registry.LiveClients(); !reflect.DeepEqual(got, want) {
		t.Fatalf("LiveClients = %+v, want %+v", got, want)
	}
}
