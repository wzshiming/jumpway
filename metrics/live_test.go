package metrics

import (
	"context"
	"net"
	"net/netip"
	"reflect"
	"testing"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/proxy"
	"github.com/wzshiming/jumpway/sockowner"
)

func TestLiveClients(t *testing.T) {
	registry := NewRegistry()
	registry.lookup = func(context.Context, []sockowner.Socket) (map[sockowner.Socket]sockowner.Process, error) {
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

func TestLiveConnectionTraffic(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
	rule := registry.Rule("rule")
	first, firstPeer := dialRulePipe(t, rule, "example.com:443")
	second, secondPeer := dialRulePipe(t, rule, "example.com:443")
	start := time.Now()
	registry.tick(start)
	transferBytes(t, first, firstPeer, 3)
	transferBytes(t, firstPeer, first, 5)
	transferBytes(t, second, secondPeer, 7)
	transferBytes(t, secondPeer, second, 11)
	registry.tick(start.Add(time.Second))
	snapshot := registry.Snapshot().Rules[0]
	if len(snapshot.Connections) != 2 {
		t.Fatalf("connections = %+v, want two connections", snapshot.Connections)
	}
	for index, want := range []struct{ up, down int64 }{{3, 5}, {7, 11}} {
		connection := snapshot.Connections[index]
		if connection.Stats.Up != want.up || connection.Stats.Down != want.down || connection.Stats.RateUp != want.up || connection.Stats.RateDown != want.down {
			t.Fatalf("connection %d = %+v, want up/rate_up %d and down/rate_down %d", index, connection, want.up, want.down)
		}
		if connection.Client != "" {
			t.Fatalf("client = %q, want absent address", connection.Client)
		}
	}
	if len(snapshot.Targets) != 1 {
		t.Fatalf("targets = %+v, want one aggregate", snapshot.Targets)
	}
	if stats := snapshot.Targets[0].Stats; stats.Up != 10 || stats.Down != 16 || stats.RateUp != 10 || stats.RateDown != 16 || stats.Active != 2 || stats.Total != 2 {
		t.Fatalf("target stats = %+v, want the sum of both connections", stats)
	}
	registry.tick(start.Add(2 * time.Second))
	for _, connection := range registry.Snapshot().Rules[0].Connections {
		if connection.Stats.RateUp != 0 || connection.Stats.RateDown != 0 {
			t.Fatalf("idle connection rates = %+v, want zero", connection)
		}
	}
}
