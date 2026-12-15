package engine

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"sync"
	"testing"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/bridge/chain"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/jumpway/routing"
)

// routeHop is an HTTP CONNECT proxy that counts the tunnels it opens to each target.
type routeHop struct {
	listener net.Listener
	mu       sync.Mutex
	targets  map[string]int
}

func startRouteHop(test *testing.T) *routeHop {
	test.Helper()
	hop := &routeHop{listener: occupyPort(test), targets: map[string]int{}}
	go func() {
		for {
			client, err := hop.listener.Accept()
			if err != nil {
				return
			}
			go hop.serve(client)
		}
	}()
	return hop
}

func (hop *routeHop) serve(client net.Conn) {
	defer client.Close()
	reader := bufio.NewReader(client)
	request, err := http.ReadRequest(reader)
	if err != nil || request.Method != http.MethodConnect {
		return
	}
	hop.mu.Lock()
	hop.targets[request.Host]++
	hop.mu.Unlock()
	remote, err := net.Dial("tcp", request.Host)
	if err != nil {
		io.WriteString(client, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
		return
	}
	defer remote.Close()
	io.WriteString(client, "HTTP/1.1 200 Connection established\r\n\r\n")
	go io.Copy(remote, reader)
	io.Copy(client, remote)
}

func (hop *routeHop) url() string { return "http://" + hop.listener.Addr().String() }

func (hop *routeHop) count(target string) int {
	hop.mu.Lock()
	defer hop.mu.Unlock()
	return hop.targets[target]
}

func (hop *routeHop) total() int {
	hop.mu.Lock()
	defer hop.mu.Unlock()
	total := 0
	for _, n := range hop.targets {
		total += n
	}
	return total
}

// TestRouteSplitsAProxyRule sends the requests to a plain proxy rule's HTTP and SOCKS5 listener through its own way,
// directly, through an outbound of another rule's way or one of its own, or refuses them, as its routes say.
func TestRouteSplitsAProxyRule(test *testing.T) {
	previousNoProxy, previousOnlyProxy := chain.NoProxy, chain.OnlyProxy
	chain.NoProxy, chain.OnlyProxy = nil, nil
	test.Cleanup(func() { chain.NoProxy, chain.OnlyProxy = previousNoProxy, previousOnlyProxy })

	own, office, us := startRouteHop(test), startRouteHop(test), startRouteHop(test)
	proxied, direct, viaRule, viaWay, refused := ttHTTPTarget(test), ttHTTPTarget(test), ttHTTPTarget(test), ttHTTPTarget(test), ttHTTPTarget(test)
	host := func(target string) string { return target[len("http://"):] }
	port, entry := ttFreePort(test)
	officePort, _ := ttFreePort(test)
	conf := &config.Config{
		Rules: []config.Rule{
			{Name: "entry", Listen: config.Listen{Host: "127.0.0.1", Port: port}, Forward: config.Forward{Way: []bridgeconfig.Node{{LB: []string{own.url()}}}}},
			// Disabled, its forward way still serves the outbound office.
			{Name: "office", Disabled: true, Listen: config.Listen{Host: "127.0.0.1", Port: officePort}, Forward: config.Forward{Way: []bridgeconfig.Node{{LB: []string{office.url()}}}}},
		},
		Route: config.Route{
			// Every target is in the set lab: the routes before it decide first.
			Rules: []string{
				"reject->" + host(refused.URL),
				"direct->" + host(direct.URL),
				"us:tcp->" + host(viaWay.URL),
				"office->@lab",
			},
			Sets: map[string][]string{"lab": {"127.0.0.1"}},
			Outbounds: map[string]config.Outbound{
				"office": {Rule: "office"},
				"us":     {Way: []bridgeconfig.Node{{LB: []string{us.url()}}}},
			},
		},
	}
	app := newTestApp(test, conf)
	ttStart(test, app)

	for _, scheme := range []string{"http", "socks5"} {
		test.Run(scheme, func(test *testing.T) {
			proxy := &url.URL{Scheme: scheme, Host: entry}
			if code, err := requestThrough(test, proxy, refused.URL); err == nil && code == http.StatusOK {
				test.Fatal("a rejected target answered")
			}
			for _, scenario := range []struct {
				name, target string
				hop          *routeHop
			}{
				{name: "direct", target: direct.URL},
				{name: "outbound of a rule", target: viaRule.URL, hop: office},
				{name: "outbound of a way", target: viaWay.URL, hop: us},
			} {
				test.Run(scenario.name, func(test *testing.T) {
					hops := []*routeHop{own, office, us}
					before := make([]int, len(hops))
					for i, hop := range hops {
						before[i] = hop.count(host(scenario.target))
					}
					code, err := requestThrough(test, proxy, scenario.target)
					if err != nil || code != http.StatusOK {
						test.Fatalf("request: %d %v", code, err)
					}
					for i, hop := range hops {
						want := before[i]
						if hop == scenario.hop {
							want++
						}
						if got := hop.count(host(scenario.target)); got != want {
							test.Fatalf("hop %d carried %d tunnels to %s, want %d", i, got, scenario.target, want)
						}
					}
				})
			}
		})
	}
	if own.total() != 0 || office.count(host(refused.URL)) != 0 || us.count(host(refused.URL)) != 0 {
		test.Fatalf("the rule's own way carried %d tunnels, all were routed elsewhere", own.total())
	}

	// Once no route matches, the rule's own way carries the request.
	conf.Route.Sets["lab"] = []string{"192.0.2.1"}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	ttStart(test, app)
	if code, err := requestThrough(test, &url.URL{Scheme: "http", Host: entry}, proxied.URL); err != nil || code != http.StatusOK {
		test.Fatalf("request: %d %v", code, err)
	}
	if n := own.count(host(proxied.URL)); n != 1 {
		test.Fatalf("the rule's own way carried %d tunnels to the unrouted target, want 1", n)
	}
}

// TestRouteRulesOfARule lets a rule's forward.routes replace the global routes for it alone.
func TestRouteRulesOfARule(test *testing.T) {
	previousNoProxy, previousOnlyProxy := chain.NoProxy, chain.OnlyProxy
	chain.NoProxy, chain.OnlyProxy = nil, nil
	test.Cleanup(func() { chain.NoProxy, chain.OnlyProxy = previousNoProxy, previousOnlyProxy })

	own := startRouteHop(test)
	target := ttHTTPTarget(test)
	smartPort, smart := ttFreePort(test)
	globalPort, global := ttFreePort(test)
	way := []bridgeconfig.Node{{LB: []string{own.url()}}}
	conf := &config.Config{
		Rules: []config.Rule{
			{Name: "smart", Listen: config.Listen{Host: "127.0.0.1", Port: smartPort}, Forward: config.Forward{Way: way}},
			{Name: "global", Listen: config.Listen{Host: "127.0.0.1", Port: globalPort}, Forward: config.Forward{Way: way, Routes: []string{"proxy"}}},
		},
		Route: config.Route{Rules: []string{"direct->@reserved"}},
	}
	app := newTestApp(test, conf)
	ttStart(test, app)
	if code, err := requestThrough(test, &url.URL{Scheme: "http", Host: smart}, target.URL); err != nil || code != http.StatusOK || own.total() != 0 {
		test.Fatalf("through the routed rule: %d %v, %d tunnels through its way, want none", code, err, own.total())
	}
	if code, err := requestThrough(test, &url.URL{Scheme: "http", Host: global}, target.URL); err != nil || code != http.StatusOK || own.total() != 1 {
		test.Fatalf("through the rule of its own routes: %d %v, %d tunnels through its way, want 1", code, err, own.total())
	}
}

func TestRouteDialerReportsTheRejectingRoute(test *testing.T) {
	rules, err := routing.Validate([]string{"reject->*.ads.example"}, nil, nil)
	if err != nil {
		test.Fatal(err)
	}
	dialer := &routeDialer{rule: "entry", table: routing.NewTable(rules, nil, routing.Options{}), outbounds: map[string]bridge.Dialer{}}
	_, err = dialer.DialContext(context.Background(), "tcp", "x.ads.example:443")
	rejected, ok := err.(*RouteRejectedError)
	if !ok || rejected.Route != "reject->*.ads.example" || rejected.Rule != "entry" {
		test.Fatalf("err = %v, want the route that rejected", err)
	}
	if want := fmt.Sprintf("rule %q: route %q rejects %s", "entry", "reject->*.ads.example", "x.ads.example:443"); err.Error() != want {
		test.Fatalf("err = %q, want %q", err, want)
	}
}

func TestDecideRoute(test *testing.T) {
	way := []bridgeconfig.Node{{LB: []string{"http://user:secret@127.0.0.1:1"}}}
	conf := &config.Config{
		Rules: []config.Rule{
			{Name: "entry", Disabled: true, Listen: config.Listen{Port: 1}, Forward: config.Forward{Way: way}},
			{Name: "lan", Disabled: true, Listen: config.Listen{Port: 2}, Forward: config.Forward{Way: way, Routes: []string{"direct"}}},
		},
		Route: config.Route{
			Rules:     []string{"reject:udp->443", "office->10.8.0.0/16", "direct->@reserved", "proxy->*.example"},
			Outbounds: map[string]config.Outbound{"office": {Way: []bridgeconfig.Node{{LB: []string{"socks5://10.8.0.1:1080"}}}}},
		},
	}
	app := newTestApp(test, conf)
	for _, scenario := range []struct {
		query api.RouteQuery
		want  api.RouteDecision
	}{
		{query: api.RouteQuery{Address: "10.8.1.1:22"}, want: api.RouteDecision{Index: 1, Route: "office->10.8.0.0/16", Outbound: "office", Via: []string{"socks5://10.8.0.1:1080"}, Addrs: []string{"10.8.1.1"}, Addr: "10.8.1.1"}},
		{query: api.RouteQuery{Network: "udp", Address: "8.8.8.8:443"}, want: api.RouteDecision{Index: 0, Route: "reject:udp->443", Outbound: "reject", Addrs: []string{"8.8.8.8"}}},
		{query: api.RouteQuery{Address: "192.168.1.1:80"}, want: api.RouteDecision{Index: 2, Route: "direct->@reserved", Outbound: "direct", Addrs: []string{"192.168.1.1"}, Addr: "192.168.1.1"}},
		{query: api.RouteQuery{Rule: "entry", Address: "8.8.8.8:443", Domain: "www.example"}, want: api.RouteDecision{Index: 3, Route: "proxy->*.example", Outbound: "proxy", Via: []string{"http://user:xxxxx@127.0.0.1:1"}, Domain: "www.example", Addrs: []string{"8.8.8.8"}}},
		{query: api.RouteQuery{Rule: "lan", Address: "8.8.8.8:443"}, want: api.RouteDecision{Index: 0, Route: "direct", Outbound: "direct", Addrs: []string{"8.8.8.8"}}},
		{query: api.RouteQuery{Address: "8.8.8.8:443", Route: &config.Route{Rules: []string{"direct->8.8.8.8"}}}, want: api.RouteDecision{Index: 0, Route: "direct->8.8.8.8", Outbound: "direct", Addrs: []string{"8.8.8.8"}, Addr: "8.8.8.8"}},
	} {
		got, err := app.DecideRoute(scenario.query)
		if err != nil {
			test.Fatal(err)
		}
		if !reflect.DeepEqual(got, scenario.want) {
			test.Fatalf("DecideRoute(%+v) = %+v, want %+v", scenario.query, got, scenario.want)
		}
	}
	for _, query := range []api.RouteQuery{
		{Rule: "missing", Address: "8.8.8.8:443"},
		{Address: "8.8.8.8"},
		{Network: "icmp", Address: "8.8.8.8:0"},
		{Address: "8.8.8.8:1", Route: &config.Route{Rules: []string{"nowhere"}}},
	} {
		if _, err := app.DecideRoute(query); err == nil {
			test.Fatalf("DecideRoute(%+v) did not fail", query)
		}
	}
}

// TestRouteRoutersBehindVirtualChannels has two entries without routes forward to two routers on virtual channels, whose
// routes decide independently, by the source the entries' clients connect from, which the channels carry.
func TestRouteRoutersBehindVirtualChannels(test *testing.T) {
	previousNoProxy, previousOnlyProxy := chain.NoProxy, chain.OnlyProxy
	chain.NoProxy, chain.OnlyProxy = nil, nil
	test.Cleanup(func() { chain.NoProxy, chain.OnlyProxy = previousNoProxy, previousOnlyProxy })

	hopA, hopB := startRouteHop(test), startRouteHop(test)
	target := ttHTTPTarget(test)
	host := target.URL[len("http://"):]
	portA, entryA := ttFreePort(test)
	portB, entryB := ttFreePort(test)
	conf := &config.Config{
		Rules: []config.Rule{
			{Name: "entry-a", Listen: config.Listen{Host: "127.0.0.1", Port: portA}, Forward: config.Forward{Virtual: "router-a"}},
			{Name: "entry-b", Listen: config.Listen{Host: "127.0.0.1", Port: portB}, Forward: config.Forward{Virtual: "router-b"}},
			// Router a sends its clients on this machine directly, those of elsewhere through its way.
			{Name: "router-a", Listen: config.Listen{Virtual: "router-a"}, Forward: config.Forward{
				Way:    []bridgeconfig.Node{{LB: []string{hopA.url()}}},
				Routes: []string{"reject<-192.0.2.0/24", "direct<-127.0.0.1"},
			}},
			// Router b sends everything through its way, whatever the global routes say.
			{Name: "router-b", Listen: config.Listen{Virtual: "router-b"}, Forward: config.Forward{
				Way:    []bridgeconfig.Node{{LB: []string{hopB.url()}}},
				Routes: []string{"proxy"},
			}},
		},
		Route: config.Route{Rules: []string{"reject"}},
	}
	app := newTestApp(test, conf)
	ttStart(test, app)

	for _, entry := range []string{entryA, entryB} {
		if code, err := requestThrough(test, &url.URL{Scheme: "http", Host: entry}, target.URL); err != nil || code != http.StatusOK {
			test.Fatalf("request through %s: %d %v", entry, code, err)
		}
	}
	if hopA.total() != 0 || hopB.count(host) != 1 {
		test.Fatalf("tunnels through router a's way %d, router b's %d; want 0 and 1", hopA.total(), hopB.count(host))
	}
	// A router counts a connection from the entry's client, not from the channel, and finds its process.
	echo := startEchoServer(test)
	connection, err := net.Dial("tcp", entryA)
	if err != nil {
		test.Fatal(err)
	}
	defer connection.Close()
	fmt.Fprintf(connection, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", echo.Addr(), echo.Addr())
	reader := bufio.NewReader(connection)
	if response, err := http.ReadResponse(reader, nil); err != nil || response.StatusCode != http.StatusOK {
		test.Fatalf("CONNECT through %s: %v %v", entryA, response, err)
	}
	assertTunnelEcho(test, connection, reader, "routed\n")
	snapshot := waitForSnapshot(test, app, func(snapshot metrics.Snapshot) bool {
		return len(snapshot.Rules) == 4 && len(snapshot.Rules[2].Connections) == 1 && snapshot.Rules[2].Connections[0].Process != nil
	})
	if live := snapshot.Rules[2].Connections[0]; live.Client != connection.LocalAddr().String() {
		test.Fatalf("router a counts its connection from %q, want the entry's client %s", live.Client, connection.LocalAddr())
	}
}
