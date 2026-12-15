package engine

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/wzshiming/bridge/chain"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/jumpway/routing"
	"github.com/wzshiming/netflow"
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
	live := &liveRoute{}
	live.state.Store(&routeState{table: routing.NewTable(rules, nil, routing.Options{})})
	dialer := &routeDialer{rule: "entry", live: live}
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

// TestRouteRouterBehindAnEntryRelaysUDP answers a SOCKS5 UDP ASSOCIATE that reaches a router through an entry with the
// entry's address, where the client's datagrams reach the router's relay.
func TestRouteRouterBehindAnEntryRelaysUDP(test *testing.T) {
	envShuntSetenv(test, "", "")
	port, entry := ttFreePort(test)
	app := newTestApp(test, &config.Config{
		Rules: []config.Rule{
			{Name: "entry", Listen: config.Listen{Host: "127.0.0.1", Port: port}, Forward: config.Forward{Virtual: "router"}},
			{Name: "router", Listen: config.Listen{Virtual: "router", Protocols: []config.Protocol{{Type: config.ProtocolSOCKS5}}}, Forward: config.Forward{Routes: []string{"reject:udp<-192.0.2.1", "direct"}}},
		},
		UDP: config.UDP{Mode: config.UDPModeProxy},
	})
	ttStart(test, app)
	conn, control := ttListenerAssociate(test, entry)
	echo := ttUDPPortEcho(test)
	ttListenerSenderPort(test, conn, echo)
	snapshot := waitForSnapshot(test, app, func(snapshot metrics.Snapshot) bool {
		return len(snapshot.Rules) == 2 && len(snapshot.Rules[1].Connections) != 0
	})
	if !slices.ContainsFunc(snapshot.Rules[1].Connections, func(c metrics.Connection) bool {
		return c.Client == control && c.Target == echo.String()
	}) {
		test.Fatalf("router connections = %+v, want one from %s to %s", snapshot.Rules[1].Connections, control, echo)
	}
}

// TestRouteChangesInPlace changes the routes of a running proxy rule without restarting it: a tunnel it carries goes on,
// the next requests follow the new routes, and an outbound whose way stays keeps its dialer.
func TestRouteChangesInPlace(test *testing.T) {
	envShuntSetenv(test, "", "")
	own, hopB, hopC := startRouteHop(test), startRouteHop(test), startRouteHop(test)
	target := ttHTTPTarget(test)
	host := target.URL[len("http://"):]
	port, entry := ttFreePort(test)
	conf := &config.Config{
		Rules: []config.Rule{{Name: "entry", Listen: config.Listen{Host: "127.0.0.1", Port: port}, Forward: config.Forward{Way: []bridgeconfig.Node{{LB: []string{own.url()}}}}}},
		Route: config.Route{
			Rules:     []string{"direct->@reserved", "office->192.0.2.1"},
			Outbounds: map[string]config.Outbound{"office": {Way: []bridgeconfig.Node{{LB: []string{hopB.url()}}}}},
		},
	}
	app := newTestApp(test, conf)
	ttStart(test, app)
	runtime := app.runtimes["entry"]

	echo := startEchoServer(test)
	tunnel, err := net.Dial("tcp", entry)
	if err != nil {
		test.Fatal(err)
	}
	defer tunnel.Close()
	fmt.Fprintf(tunnel, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", echo.Addr(), echo.Addr())
	reader := bufio.NewReader(tunnel)
	if response, err := http.ReadResponse(reader, nil); err != nil || response.StatusCode != http.StatusOK {
		test.Fatalf("CONNECT: %v %v", response, err)
	}
	assertTunnelEcho(test, tunnel, reader, "before\n")
	office := runtime.route.state.Load().outbounds["office"].dialer

	reload := func() {
		test.Helper()
		if err := app.store.Save(conf); err != nil {
			test.Fatal(err)
		}
		if err := app.Reload(); err != nil {
			test.Fatal(err)
		}
		if app.runtimes["entry"] != runtime {
			test.Fatal("changing the routes restarted the rule")
		}
	}
	conf.Route.Rules = []string{"office->@reserved"}
	reload()
	assertTunnelEcho(test, tunnel, reader, "after\n")
	if code, err := requestThrough(test, &url.URL{Scheme: "http", Host: entry}, target.URL); err != nil || code != http.StatusOK || hopB.count(host) != 1 || own.total() != 0 {
		test.Fatalf("request after the change: %d %v, %d through office, %d through the rule's way; want 1 and 0", code, err, hopB.count(host), own.total())
	}
	if runtime.route.state.Load().outbounds["office"].dialer != office {
		test.Fatal("an outbound whose way stayed got a new dialer")
	}

	conf.Route.Outbounds["office"] = config.Outbound{Way: []bridgeconfig.Node{{LB: []string{hopC.url()}}}}
	reload()
	if code, err := requestThrough(test, &url.URL{Scheme: "http", Host: entry}, target.URL); err != nil || code != http.StatusOK || hopC.count(host) != 1 || hopB.count(host) != 1 {
		test.Fatalf("request after the outbound changed: %d %v, %d through the new way, %d through the old; want 1 and 1", code, err, hopC.count(host), hopB.count(host))
	}
	assertTunnelEcho(test, tunnel, reader, "still\n")
}

// TestRouteOfTheDNSRuleLeavesTheCaptureRuleItsOwn has the rule carrying the TUN keep its own routes while its DNS
// queries follow those of dns.rule, and a reload change the latter in place.
func TestRouteOfTheDNSRuleLeavesTheCaptureRuleItsOwn(test *testing.T) {
	proxy := ttConnectRecorder(test)
	alpha := ttTUNRule("alpha", 0)
	alpha.Forward.Routes = []string{"reject"}
	beta := ttTUNRule("beta", 0)
	beta.Forward.Way = []bridgeconfig.Node{{LB: []string{"http://" + proxy.addr}}}
	conf := &config.Config{
		Rules: []config.Rule{alpha, beta},
		DNS:   config.DNS{Servers: []string{"tcp://192.0.2.53"}, Rule: "beta"},
		Route: config.Route{Rules: []string{"proxy"}},
	}
	app, opts := ttSelectTUNOptions(test, conf)
	dial := func(dialer netflow.Dialer, address string) error {
		test.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), ttWait)
		defer cancel()
		conn, err := dialer.DialContext(ctx, "tcp", address)
		if err == nil {
			conn.Close()
		}
		return err
	}
	var rejected *RouteRejectedError
	// Building the DNS way through beta left alpha its own routes, which reject everything.
	if err := dial(opts.Dialer, "192.0.2.80:80"); !errors.As(err, &rejected) || rejected.Rule != "alpha" {
		test.Fatalf("alpha dialed with %v, want its own route to reject it", err)
	}
	if err := dial(opts.DNS.Dialer, "192.0.2.53:53"); err != nil {
		test.Fatalf("the DNS server through beta: %v", err)
	}
	if got := proxy.targets(); !slices.Equal(got, []string{"192.0.2.53:53"}) {
		test.Fatalf("the way of beta was asked to CONNECT %q, want the DNS server", got)
	}

	// The global routes beta follows change; alpha keeps running and its DNS queries follow them at once.
	runtime := app.runtimes["alpha"]
	saved, err := app.store.Load()
	if err != nil {
		test.Fatal(err)
	}
	saved.Route.Rules = []string{"reject->192.0.2.53", "proxy"}
	if err := app.store.Save(saved); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if app.runtimes["alpha"] != runtime {
		test.Fatal("changing the routes of dns.rule restarted the rule carrying the TUN")
	}
	if err := dial(opts.DNS.Dialer, "192.0.2.53:53"); !errors.As(err, &rejected) || rejected.Rule != "beta" {
		test.Fatalf("the DNS server after the reload: %v, want beta's new route to reject it", err)
	}
	if err := dial(opts.Dialer, "192.0.2.80:80"); !errors.As(err, &rejected) || rejected.Rule != "alpha" {
		test.Fatalf("alpha dialed with %v after the reload, want its own route still", err)
	}
}
