package metrics

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/bridge"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/sockowner"
	"github.com/wzshiming/netflow"
)

func TestRuleDialerTargets(t *testing.T) {
	failure := errors.New("dial failed")
	for _, test := range []struct {
		name string
		role Role
		via  string
		url  string
		err  error
	}{
		{name: "forward chain", role: Forward, url: "ssh://user:secret@exit:22", via: "ssh://exit:22"},
		{name: "listen chain", role: Listen, url: "ssh://user:secret@exit:22"},
		{name: "direct"},
		{name: "failed direct", err: failure},
		{name: "failed chain", role: Forward, url: "ssh://user:secret@exit:22", via: "ssh://exit:22", err: failure},
		{name: "invalid URL", role: Forward, url: "ssh://user:secret@%zz", via: "<invalid url>"},
	} {
		t.Run(test.name, func(t *testing.T) {
			registry := NewRegistry()
			registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
			rule := registry.Rule("rule")
			inner, peer := net.Pipe()
			closeOnCleanup(t, inner)
			closeOnCleanup(t, peer)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			client := &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 12345}
			ctx = netflow.WithClientAddr(ctx, client)
			var base bridge.Dialer = bridge.DialFunc(func(callCtx context.Context, network, address string) (net.Conn, error) {
				if callCtx.Done() != ctx.Done() || network != "tcp" || address != "example.com:443" {
					t.Fatal("outer dialer did not preserve context and arguments")
				}
				if test.err != nil {
					return nil, test.err
				}
				// Outlasts the 15.6 ms Windows clock tick so the dial never measures 0.
				time.Sleep(20 * time.Millisecond)
				return inner, nil
			})
			if test.url != "" {
				wrap := rule.HopWrapper(test.role)
				base = wrap(1, "socks5://entry:1080", base)
				base = wrap(0, test.url, base)
			}
			wrapped := rule.WrapDialer(base)
			before := time.Now()
			connected, err := wrapped.DialContext(ctx, "tcp", "example.com:443")
			after := time.Now()
			if !errors.Is(err, test.err) {
				t.Fatalf("DialContext = %v, want %v", err, test.err)
			}
			if connected != nil {
				closeOnCleanup(t, connected)
				setDeadlines(t, connected, peer)
				done := make(chan error, 1)
				go func() {
					_, err := io.ReadFull(peer, make([]byte, 3))
					done <- err
				}()
				if _, err := connected.Write([]byte("abc")); err != nil {
					t.Fatal(err)
				}
				if err := <-done; err != nil {
					t.Fatal(err)
				}
			}
			snapshot := registry.Snapshot().Rules[0]
			if len(snapshot.Targets) != 1 || snapshot.Targets[0].Address != "example.com:443" || snapshot.Targets[0].Via != test.via {
				t.Fatalf("target trace = %+v, want via %q", snapshot.Targets, test.via)
			}
			target := snapshot.Targets[0].Stats
			if snapshot.Stats.Dials != 1 || target.Dials != 1 || snapshot.Stats.LatencyMs != target.LatencyMs {
				t.Fatal("rule and target dial measurements differ")
			}
			if snapshot.Stats.Total != 0 || snapshot.Stats.Active != 0 || snapshot.Stats.Up != 0 || snapshot.Stats.Down != 0 {
				t.Fatal("outer dialer counted rule bytes or connections")
			}
			if test.err != nil {
				if snapshot.Stats.DialFailures != 1 || target.DialFailures != 1 || target.Total != 0 || target.LatencyMs != 0 {
					t.Fatalf("failed target = %+v", target)
				}
				if snapshot.Connections == nil || len(snapshot.Connections) != 0 {
					t.Fatalf("failed dial connections = %+v, want empty list", snapshot.Connections)
				}
			} else {
				if target.Total != 1 || target.Active != 1 || target.Up != 3 || target.LatencyMs <= 0 || target.AvgLatencyMs != target.LatencyMs {
					t.Fatalf("successful target = %+v", target)
				}
				if len(snapshot.Connections) != 1 {
					t.Fatalf("connections = %+v, want one live connection", snapshot.Connections)
				}
				connection := snapshot.Connections[0]
				if connection.ID != 1 || connection.Client != client.String() || connection.Target != "example.com:443" || connection.Via != test.via {
					t.Fatalf("connection = %+v, want client %q and via %q", connection, client.String(), test.via)
				}
				data, err := json.Marshal(connection)
				if err != nil {
					t.Fatal(err)
				}
				var body struct {
					Path []map[string]any `json:"path"`
				}
				if err := json.Unmarshal(data, &body); err != nil {
					t.Fatal(err)
				}
				path := []map[string]any{}
				if test.role == Forward && test.url != "" {
					path = append(path,
						map[string]any{"index": float64(0), "url": redact(test.url), "dialed": true},
						map[string]any{"index": float64(1), "url": "socks5://entry:1080", "dialed": true},
					)
				}
				if !reflect.DeepEqual(body.Path, path) {
					t.Fatalf("connection path = %+v, want %+v; JSON: %s", body.Path, path, data)
				}
				started, err := time.Parse(time.RFC3339Nano, connection.Started)
				if err != nil || started.Before(before) || started.After(after) || connection.Started != started.UTC().Format(time.RFC3339Nano) {
					t.Fatalf("connection started = %q, want UTC dial time between %v and %v", connection.Started, before, after)
				}
				if err := connected.Close(); err != nil {
					t.Fatal(err)
				}
				if registry.Snapshot().Rules[0].Targets[0].Stats.Active != 0 {
					t.Fatal("target remained active after close")
				}
				if connections := registry.Snapshot().Rules[0].Connections; connections == nil || len(connections) != 0 {
					t.Fatalf("connections after close = %+v, want empty list", connections)
				}
			}
			registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
			if retained := registry.Snapshot().Rules[0].Targets; len(retained) != 1 || retained[0].Stats.Dials != 1 {
				t.Fatal("reload dropped targets")
			}
		})
	}
}

func TestTargetViaUnderFailover(t *testing.T) {
	for _, test := range []struct {
		name    string
		goodErr error
	}{
		{name: "second URL connects"},
		{name: "every URL fails", goodErr: errors.New("offline")},
	} {
		t.Run(test.name, func(t *testing.T) {
			registry := NewRegistry()
			registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
			rule := registry.Rule("rule")
			wrap := rule.HopWrapper(Forward)
			entry := wrap(1, "socks5://entry:1080", bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
				if test.goodErr != nil {
					return nil, test.goodErr
				}
				inner, peer := net.Pipe()
				closeOnCleanup(t, inner)
				closeOnCleanup(t, peer)
				return inner, nil
			}))
			bad := wrap(0, "ssh://user:secret@bad:22", bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
				return nil, errors.New("bad exit")
			}))
			good := wrap(0, "ssh://user:secret@good:22", entry)
			// Mimics bridge's backoffManager: the exit node tries its next LB URL inside one dial.
			node := bridge.DialFunc(func(ctx context.Context, network, address string) (net.Conn, error) {
				if connected, err := bad.DialContext(ctx, network, address); err == nil {
					return connected, nil
				}
				return good.DialContext(ctx, network, address)
			})
			connected, err := rule.WrapDialer(node).DialContext(context.Background(), "tcp", "example.com:443")
			if !errors.Is(err, test.goodErr) {
				t.Fatalf("DialContext = %v, want %v", err, test.goodErr)
			}
			if connected != nil {
				closeOnCleanup(t, connected)
			}
			snapshot := registry.Snapshot().Rules[0]
			targets := snapshot.Targets
			if len(targets) != 1 || targets[0].Via != "ssh://good:22" {
				t.Fatalf("targets = %+v, want via the URL that was tried last", targets)
			}
			if test.goodErr == nil {
				path := []PathHop{
					{Index: 0, URL: "ssh://user:xxxxx@good:22", Dialed: true},
					{Index: 1, URL: "socks5://entry:1080", Dialed: true},
				}
				if len(snapshot.Connections) != 1 || !reflect.DeepEqual(snapshot.Connections[0].Path, path) {
					t.Fatalf("connections = %+v, want path %+v", snapshot.Connections, path)
				}
			}
		})
	}
}

// Exit URLs that differ only in credentials or options are one endpoint, like the Web UI shows them.
func TestTargetViaGroupsByEndpoint(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
	rule := registry.Rule("rule")
	wrap := rule.HopWrapper(Forward)
	base := bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
		connected, peer := net.Pipe()
		closeOnCleanup(t, connected)
		closeOnCleanup(t, peer)
		return connected, nil
	})
	for _, raw := range []string{"ssh://alice:secret@exit:22", "ssh://bob:secret@exit:22?identity_file=%2Fkeys%2Fbob"} {
		connected, err := rule.WrapDialer(wrap(0, raw, base)).DialContext(context.Background(), "tcp", "example.com:443")
		if err != nil {
			t.Fatal(err)
		}
		closeOnCleanup(t, connected)
	}
	snapshot := registry.Snapshot().Rules[0]
	if len(snapshot.Targets) != 1 || snapshot.Targets[0].Via != "ssh://exit:22" || snapshot.Targets[0].Stats.Dials != 2 {
		t.Fatalf("targets = %+v, want one target via ssh://exit:22 with two dials", snapshot.Targets)
	}
	if urls := snapshot.Forward[0].URLs; len(urls) != 2 || urls[0].URL == urls[1].URL {
		t.Fatalf("hop URLs = %+v, want two distinct redacted URLs", urls)
	}
	for _, connection := range snapshot.Connections {
		if connection.Via != "ssh://exit:22" || connection.Path[0].URL == connection.Via {
			t.Fatalf("connection = %+v, want endpoint via and the full redacted URL in the path", connection)
		}
	}
}

func TestConnectionPathCachedTransport(t *testing.T) {
	const exit = "socks5://exit:1080"
	const entry = "ssh://user:secret@entry:22"
	const redacted = "ssh://user:xxxxx@entry:22"
	for _, test := range []struct {
		name string
		urls []string
		url  string
	}{
		{name: "single URL", urls: []string{entry}, url: redacted},
		{name: "multiple URLs", urls: []string{entry, "ssh://other:22"}},
		{name: "duplicate URLs", urls: []string{entry, entry}, url: redacted},
		{name: "duplicate redacted URLs", urls: []string{entry, "ssh://user:other-password@entry:22"}, url: redacted},
		{name: "changed URL", urls: []string{"ssh://other:22"}, url: "ssh://other:22"},
		{name: "no URLs"},
	} {
		t.Run(test.name, func(t *testing.T) {
			registry := NewRegistry()
			configured := config.Rule{Name: "rule", Forward: config.Forward{Way: []bridgeconfig.Node{
				{LB: []string{exit}},
				{LB: []string{entry}},
			}}}
			registry.Sync([]config.Rule{configured}, "", nil)
			rule := registry.Rule("rule")
			wrap := rule.HopWrapper(Forward)
			calls := 0
			inner := wrap(1, entry, bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
				calls++
				connected, peer := net.Pipe()
				closeOnCleanup(t, connected)
				closeOnCleanup(t, peer)
				return connected, nil
			}))
			var cached net.Conn
			outer := wrap(0, exit, bridge.DialFunc(func(ctx context.Context, network, address string) (net.Conn, error) {
				if cached == nil {
					connected, err := inner.DialContext(ctx, network, address)
					if err != nil {
						return nil, err
					}
					cached = connected
				}
				return cached, nil
			}))
			wrapped := rule.WrapDialer(outer)
			first, err := wrapped.DialContext(context.Background(), "tcp", "example.com:443")
			if err != nil {
				t.Fatal(err)
			}
			closeOnCleanup(t, first)
			path := []PathHop{
				{Index: 0, URL: exit, Dialed: true},
				{Index: 1, URL: redacted, Dialed: true},
			}
			before := registry.Snapshot().Rules[0].Connections
			if len(before) != 1 || !reflect.DeepEqual(before[0].Path, path) {
				t.Fatalf("first connections = %+v, want path %+v", before, path)
			}
			configured.Forward.Way[1].LB = test.urls
			registry.Sync([]config.Rule{configured}, "", nil)
			second, err := wrapped.DialContext(context.Background(), "tcp", "other.example:443")
			if err != nil {
				t.Fatal(err)
			}
			closeOnCleanup(t, second)
			if calls != 1 {
				t.Fatalf("entry dial calls = %d, want one reused transport", calls)
			}
			connections := registry.Snapshot().Rules[0].Connections
			if len(connections) != 2 || !reflect.DeepEqual(connections[0].Path, path) {
				t.Fatalf("connections = %+v, want first path retained as %+v", connections, path)
			}
			path[1] = PathHop{Index: 1, URL: test.url, Dialed: false}
			if connections[1].Via != exit || !reflect.DeepEqual(connections[1].Path, path) {
				t.Fatalf("second connection = %+v, want via %q and path %+v", connections[1], exit, path)
			}
			connections[1].Path[1].URL = "changed"
			if !reflect.DeepEqual(registry.Snapshot().Rules[0].Connections[1].Path, path) {
				t.Fatal("snapshot shares live path storage")
			}
		})
	}
}

func TestTargetViaSeparatesSameAddress(t *testing.T) {
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule"}}, "", nil)
	rule := registry.Rule("rule")
	base := bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("offline")
	})
	for _, raw := range []string{"ssh://user:secret@exit-a:22", "ssh://user:secret@exit-b:22", ""} {
		var inner bridge.Dialer = base
		if raw != "" {
			inner = rule.HopWrapper(Forward)(0, raw, inner)
		}
		wrapped := rule.WrapDialer(inner)
		for range 2 {
			if connected, err := wrapped.DialContext(context.Background(), "tcp", "same:443"); connected != nil || err == nil {
				t.Fatalf("expected failed dial, got (%v, %v)", connected, err)
			}
		}
	}
	if targets := registry.Snapshot().Rules[0].Targets; len(targets) != 3 {
		t.Fatalf("target count = %d, want 3", len(targets))
	} else {
		for _, target := range targets {
			if target.Stats.Dials != 2 || target.Stats.DialFailures != 2 {
				t.Fatalf("target attempts = %+v", target)
			}
		}
	}
}

func TestRuleDialerPendingTUNClient(t *testing.T) {
	want := sockowner.Process{PID: 4242, Name: "curl"}
	for _, test := range []struct {
		name    string
		rule    string
		client  string
		pending bool
		// tunRule is the rule Sync selects for TUN: "tun" when empty, none when "none".
		tunRule string
	}{
		{name: "tun address", rule: "tun", client: "198.18.0.1:40000", pending: true},
		{name: "tun IPv6 address", rule: "tun", client: "[fd00:6a77:7761::1]:40000", pending: true},
		{name: "tun subnet peer", rule: "tun", client: "198.18.0.2:40000"},
		{name: "rule without tun", rule: "plain", client: "198.18.0.1:40000"},
		{name: "loopback with tun", rule: "tun", client: "127.0.0.1:40000", pending: true},
		{name: "loopback without tun", rule: "plain", client: "127.0.0.1:40000", pending: true},
		{name: "no tun rule selected", rule: "tun", tunRule: "none", client: "198.18.0.1:40000"},
		{name: "unknown tun rule selected", rule: "tun", tunRule: "missing", client: "198.18.0.1:40000"},
	} {
		t.Run(test.name, func(t *testing.T) {
			tunRule := cmp.Or(test.tunRule, "tun")
			if tunRule == "none" {
				tunRule = ""
			}
			registry := NewRegistry()
			registry.Sync([]config.Rule{{Name: "tun"}, {Name: "plain"}}, tunRule, ttTUNPrefixes)
			client := netip.MustParseAddrPort(test.client)
			var calls atomic.Int32
			registry.lookup = func(context.Context, []sockowner.Socket) (map[sockowner.Socket]sockowner.Process, error) {
				calls.Add(1)
				return map[sockowner.Socket]sockowner.Process{{Network: "tcp", Addr: client}: want}, nil
			}
			inner, peer := net.Pipe()
			closeOnCleanup(t, peer)
			ctx := netflow.WithClientAddr(context.Background(), net.TCPAddrFromAddrPort(client))
			connected, err := registry.Rule(test.rule).WrapDialer(bridge.DialFunc(func(context.Context, string, string) (net.Conn, error) {
				return inner, nil
			})).DialContext(ctx, "tcp", "example.com:443")
			if err != nil {
				t.Fatal(err)
			}
			closeOnCleanup(t, connected)
			var connections []Connection
			for _, rule := range registry.Snapshot().Rules {
				connections = append(connections, rule.Connections...)
			}
			if len(connections) != 1 || connections[0].Client != client.String() {
				t.Fatalf("connections = %+v, want one from %s", connections, client)
			}
			process := connections[0].Process
			if test.pending && (calls.Load() != 1 || process == nil || *process != want) {
				t.Fatalf("lookups = %d, process = %+v; want the %s connection pending and resolved to %+v", calls.Load(), process, test.rule, want)
			}
			if !test.pending && (calls.Load() != 0 || process != nil) {
				t.Fatalf("lookups = %d, process = %+v; want the %s connection not pending", calls.Load(), process, test.rule)
			}
		})
	}
}

func TestRouteCountsTheConnectionsThatLeaveByIt(t *testing.T) {
	routes := []config.Route{{Match: config.Match{Kinds: map[string]config.Values{"domain": {"a.example"}}}, Action: "direct"}}
	registry := NewRegistry()
	registry.Sync([]config.Rule{{Name: "rule", Forward: config.Forward{Routes: routes}}}, "", nil)
	rule := registry.Rule("rule")
	refused := errors.New("refused")
	dial := func(path string, err error) (net.Conn, net.Conn, error) {
		inner, peer := net.Pipe()
		closeOnCleanup(t, inner)
		closeOnCleanup(t, peer)
		wrapped := rule.WrapDialer(bridge.DialFunc(func(ctx context.Context, _, _ string) (net.Conn, error) {
			SetRoute(ctx, path)
			if err != nil {
				return nil, err
			}
			return inner, nil
		}))
		connected, err := wrapped.DialContext(context.Background(), "tcp", "a.example:443")
		if err == nil {
			closeOnCleanup(t, connected)
			setDeadlines(t, connected, peer)
		}
		return connected, peer, err
	}
	first, peer, err := dial("0.1", nil)
	if err != nil {
		t.Fatal(err)
	}
	transferBytes(t, first, peer, 3)
	if _, _, err := dial(RouteNone, refused); !errors.Is(err, refused) {
		t.Fatalf("dial = %v, want %v", err, refused)
	}
	stats := registry.Snapshot().Rules[0]
	// Each route along a path counts the connection: 0 and 0.1 alike.
	var paths []string
	for _, route := range stats.Routes {
		paths = append(paths, route.Path)
	}
	if !reflect.DeepEqual(paths, []string{"*", "0", "0.1"}) {
		t.Fatalf("routes = %+v, want those of paths *, 0 and 0.1", stats.Routes)
	}
	if none := stats.Routes[0].Stats; none.Dials != 1 || none.DialFailures != 1 || none.Total != 0 {
		t.Fatalf("route * = %+v, want one failed dial", none)
	}
	for _, route := range stats.Routes[1:] {
		if route.Stats.Dials != 1 || route.Stats.Total != 1 || route.Stats.Active != 1 || route.Stats.Up != 3 {
			t.Fatalf("route %s = %+v, want one open connection with 3 bytes up", route.Path, route.Stats)
		}
	}
	if connections := stats.Connections; len(connections) != 1 || connections[0].Route == nil || *connections[0].Route != "0.1" {
		t.Fatalf("connections = %+v, want one that took route 0.1", connections)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if route := registry.Snapshot().Rules[0].Routes[1].Stats; route.Active != 0 {
		t.Fatalf("route 0 after close = %+v, want none active", route)
	}
	// The same routes keep their counts; other routes start afresh, as a path names another route.
	registry.Sync([]config.Rule{{Name: "rule", Forward: config.Forward{Routes: routes}}}, "", nil)
	if got := len(registry.Snapshot().Rules[0].Routes); got != 3 {
		t.Fatalf("routes after a reload of the same = %d, want 3", got)
	}
	registry.Reset()
	if route := registry.Snapshot().Rules[0].Routes[1].Stats; route.Total != 0 || route.Up != 0 {
		t.Fatalf("route 0 after reset = %+v, want zero", route)
	}
	registry.Sync([]config.Rule{{Name: "rule", Forward: config.Forward{Routes: append(routes, config.Route{Action: "reject"})}}}, "", nil)
	if got := registry.Snapshot().Rules[0].Routes; len(got) != 0 {
		t.Fatalf("routes after they changed = %+v, want none", got)
	}
}
