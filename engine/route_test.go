package engine

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/hostmatcher"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/fakeip"
	"github.com/wzshiming/jumpway/geoip"
	"github.com/wzshiming/jumpway/lists"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/jumpway/route"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/flowtest"
	"github.com/wzshiming/netflow/sniff"
)

// routeRules are a proxy rule whose forward way forks every way a way can: its routes end the path, leave after the
// hop before the fork, and go on through ways of their own, one of which forks again.
func routeRules() []config.Rule {
	match := func(kind string, values ...string) config.Match {
		return config.Match{Kinds: map[string]config.Values{kind: values}}
	}
	way := func(urls ...string) []bridgeconfig.Node {
		nodes := make([]bridgeconfig.Node, len(urls))
		for i, url := range urls {
			nodes[i] = bridgeconfig.Node{LB: []string{url}}
		}
		return nodes
	}
	return []config.Rule{{
		Name: "auto",
		Forward: config.Forward{
			Way: way("http://gate.hop:1"),
			Routes: []config.Route{
				{Match: match("domain", "ads.example", "*.ads.example"), Action: config.RouteReject},
				{Match: match("domain", "keep.cn.example")},
				{Match: match("list", "cn"), Action: config.RouteDirect},
				{Match: match("geoip", "private"), Action: config.RouteDirect},
				{Match: match("domain", "*.jp.example"), Way: way("http://jp.hop:2"), Routes: []config.Route{
					{Match: match("port", "22"), Action: config.RouteReject},
					// Written as a way is: the hop nearest to the destination first.
					{Match: match("domain", "*.osaka.jp.example"), Way: way("http://osaka-exit.hop:4", "http://osaka.hop:3")},
				}},
				{Match: match("protocol", "http"), Way: way("http://jp.hop:2")},
			},
		},
	}}
}

// routeBase dials nothing: each dial is recorded with the CONNECTs made over it, as "gate.hop:1 > example.com:443",
// the hops a connection crosses, each an HTTP proxy, and its target.
type routeBase struct {
	mu    sync.Mutex
	paths []string
}

func (base *routeBase) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	base.mu.Lock()
	index := len(base.paths)
	base.paths = append(base.paths, address)
	base.mu.Unlock()
	client, server := net.Pipe()
	go func() {
		defer server.Close()
		reader := bufio.NewReader(server)
		for {
			request, err := http.ReadRequest(reader)
			if err != nil || request.Method != http.MethodConnect {
				return
			}
			base.mu.Lock()
			base.paths[index] += " > " + request.Host
			base.mu.Unlock()
			io.WriteString(server, "HTTP/1.1 200 Connection established\r\n\r\n")
		}
	}()
	return client, nil
}

func (base *routeBase) recorded() []string {
	base.mu.Lock()
	defer base.mu.Unlock()
	return slices.Clone(base.paths)
}

// routeEngine is an Engine with what the routes ask of it: no IP location, and the list cn.
func routeEngine(test *testing.T, rules []config.Rule) *Engine {
	test.Helper()
	registry := metrics.NewRegistry()
	registry.Sync(slices.DeleteFunc(slices.Clone(rules), func(rule config.Rule) bool { return rule.Disabled }), "", nil)
	e := &Engine{metrics: registry, geo: geoip.NewResolver(), lists: lists.New(nil, nil)}
	test.Cleanup(e.lists.Close)
	e.lists.Configure(test.TempDir(), map[string]lists.List{"cn": {Entries: []string{"cn.example", "203.0.113.0/24"}}})
	return e
}

// TestRoutesDecideThePathOfEachDial checks that the dialer of a rule sends each connection along the path the routes
// give it through the tree of its forward way: nowhere, from this machine, out after the hops before a fork, as the
// connections no route matches, or on through the way of a route, and of a route after it.
func TestRoutesDecideThePathOfEachDial(test *testing.T) {
	envShuntSetenv(test, "", "")
	rules := routeRules()
	e := routeEngine(test, rules)
	recorder := &routeBase{}
	policy := rulePolicy{base: localBase{Network: localNetwork, dialer: recorder, packet: localNetwork},
		noProxy: []string{"nas.lan"}, matcher: hostmatcher.NewMatcher([]string{"nas.lan"})}
	dialer, err := e.buildDialer(context.Background(), rules[0], e.metrics.Rule("auto"), policy, nil)
	if err != nil {
		test.Fatal(err)
	}
	// The ctx of a captured flow that was sniffed: HTTP, to a domain of no route.
	sniffed := sniffedContext(test, "sniffed.example")
	for _, scenario := range []struct {
		name   string
		ctx    context.Context
		target string
		// want is the path of the connection; empty for one that is refused.
		want string
		// exit is the hop it leaves from, by its index in the tree, and path those it crosses, from that one back.
		exit string
		path []int
	}{
		{"no route", nil, "example.com:443", "gate.hop:1 > example.com:443", "http://gate.hop:1", []int{0}},
		{"reject", nil, "x.ads.example:443", "", "", nil},
		{"out after the hops before the fork, before the route it is an exception of", nil, "keep.cn.example:443", "gate.hop:1 > keep.cn.example:443", "http://gate.hop:1", []int{0}},
		{"a domain of a list", nil, "www.cn.example:443", "www.cn.example:443", "", []int{}},
		{"an address of a list", nil, "203.0.113.9:443", "203.0.113.9:443", "", []int{}},
		{"a private address", nil, "10.1.2.3:80", "10.1.2.3:80", "", []int{}},
		{"on through the way of a route", nil, "www.jp.example:443", "gate.hop:1 > jp.hop:2 > www.jp.example:443", "http://jp.hop:2", []int{1, 0}},
		{"refused by a route after that way", nil, "www.jp.example:22", "", "", nil},
		{"on through the way of a route after that way", nil, "a.osaka.jp.example:443", "gate.hop:1 > jp.hop:2 > osaka.hop:3 > osaka-exit.hop:4 > a.osaka.jp.example:443", "http://osaka-exit.hop:4", []int{2, 3, 1, 0}},
		{"no_proxy before the routes", nil, "nas.lan:22", "nas.lan:22", "", []int{0}},
		// A proxy listener sniffs nothing: its connections have no protocol, and an address no domain.
		{"nothing sniffed", nil, "192.0.2.1:80", "gate.hop:1 > 192.0.2.1:80", "http://gate.hop:1", []int{0}},
		{"a domain sniffed", netflow.WithDomain(context.Background(), "ads.example"), "192.0.2.1:80", "", "", nil},
		{"a protocol sniffed", sniffed, "192.0.2.1:80", "gate.hop:1 > jp.hop:2 > 192.0.2.1:80", "http://jp.hop:2", []int{4, 0}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			before := len(recorder.recorded())
			parent := scenario.ctx
			if parent == nil {
				parent = context.Background()
			}
			ctx, cancel := context.WithTimeout(parent, ttWait)
			defer cancel()
			conn, err := dialer.DialContext(ctx, "tcp", scenario.target)
			dials := recorder.recorded()[before:]
			if scenario.want == "" {
				if !errors.Is(err, syscall.ECONNREFUSED) || len(dials) != 0 {
					test.Fatalf("dial = %v after the dials %q, want it refused without any", err, dials)
				}
				return
			}
			if err != nil {
				test.Fatal(err)
			}
			defer conn.Close()
			if !slices.Equal(dials, []string{scenario.want}) {
				test.Fatalf("dials = %q, want %q alone", dials, scenario.want)
			}
			// The statistics tell the same path: the hop the connection leaves from, and those before it.
			connections := e.metrics.Snapshot().Rules[0].Connections
			if len(connections) != 1 {
				test.Fatalf("live connections = %+v, want this one", connections)
			}
			path := make([]int, len(connections[0].Path))
			for i, hop := range connections[0].Path {
				path[i] = hop.Index
			}
			if connections[0].Via != scenario.exit || !slices.Equal(path, scenario.path) {
				test.Fatalf("the connection leaves from %q by the hops %v, want from %q by %v", connections[0].Via, path, scenario.exit, scenario.path)
			}
		})
	}
	// Every hop of the tree is one of the rule, dialed through the one before it on its path, and counted on its own:
	// the two routes through jp.hop have a hop each.
	hops := e.metrics.Snapshot().Rules[0].Forward
	var parents []int
	var dials []int64
	for _, hop := range hops {
		parents = append(parents, hop.ParentIndex)
		dials = append(dials, hop.Stats.Dials)
	}
	if !slices.Equal(parents, []int{-1, 0, 3, 1, 0}) || !slices.Equal(dials, []int64{6, 2, 1, 1, 1}) {
		test.Fatalf("the hops are dialed through %v, %v times, want through [-1 0 3 1 0], [6 2 1 1 1] times", parents, dials)
	}
}

// TestRouteRequests checks what the routes know of a dial, from its address and from what sniffing left in its ctx,
// and of a captured flow before it is sniffed.
func TestRouteRequests(test *testing.T) {
	client := &net.TCPAddr{IP: net.IPv4(192, 168, 1, 7), Port: 50000}
	ctx := netflow.WithClientAddr(context.Background(), client)
	if got := dialRequest(ctx, "tcp", "Example.com:443"); got.Domain != "example.com" || got.Addr.IsValid() || got.Port != 443 ||
		got.Source != netip.MustParseAddrPort("192.168.1.7:50000") || got.Protocol != "" || !got.Sniffed {
		test.Fatalf("request of a dial to a domain = %+v", got)
	}
	sniffed := netflow.WithDomain(ctx, "sni.example")
	if got := dialRequest(sniffed, "tcp4", "192.0.2.1:443"); got.Domain != "sni.example" || got.Addr != netip.MustParseAddr("192.0.2.1") || got.Network != "tcp" {
		test.Fatalf("request of a dial to an address whose domain was sniffed = %+v", got)
	}
	// The domain a client named is the one it is routed by, whatever was sniffed.
	if got := dialRequest(sniffed, "tcp", "named.example:443"); got.Domain != "named.example" {
		test.Fatalf("request of a dial to a domain = %+v, want its own domain", got)
	}

	pool, err := fakeip.New([]netip.Prefix{netip.MustParsePrefix("198.19.0.0/16")}, nil)
	if err != nil {
		test.Fatal(err)
	}
	flow := func(target string) netflow.Flow {
		a, _ := net.Pipe()
		return flowtest.NewFlow("tcp", netip.MustParseAddrPort(target), netip.MustParseAddrPort("192.168.1.7:50000"), a)
	}
	if got := flowRequest(context.Background(), flow("192.0.2.1:443"), pool); got.Addr != netip.MustParseAddr("192.0.2.1") || got.Port != 443 ||
		got.Network != "tcp" || got.Source != netip.MustParseAddrPort("192.168.1.7:50000") || got.Sniffed {
		test.Fatalf("request of a flow = %+v", got)
	}
	// A flow to a fake address is known by its domain, as its dial is.
	fake := netflow.WithDomain(context.Background(), "fake.example")
	if got := flowRequest(fake, flow("198.19.0.9:443"), pool); got.Addr.IsValid() || got.Domain != "fake.example" {
		test.Fatalf("request of a flow to a fake address = %+v, want its domain alone", got)
	}
}

// TestSniffsFlow checks that the capture of a rule sniffs exactly the flows its routes need to know more of.
func TestSniffsFlow(test *testing.T) {
	rules := routeRules()
	e := routeEngine(test, rules)
	flow := func(network, target string) netflow.Flow {
		a, _ := net.Pipe()
		return flowtest.NewFlow(network, netip.MustParseAddrPort(target), netip.MustParseAddrPort("192.168.1.7:50000"), a)
	}
	sniffs := e.sniffsFlow(rules[0])
	if sniffs == nil {
		test.Fatal("no flow of a rule whose routes match by domain and protocol is sniffed")
	}
	for _, scenario := range []struct {
		name string
		ctx  context.Context
		flow netflow.Flow
		want bool
	}{
		{"an address may have a domain of a route", context.Background(), flow("tcp", "192.0.2.1:443"), true},
		{"so may one of udp", context.Background(), flow("udp", "192.0.2.1:443"), true},
		{"a domain known has no protocol yet", netflow.WithDomain(context.Background(), "example.com"), flow("tcp", "192.0.2.1:443"), true},
		{"a domain known decides", netflow.WithDomain(context.Background(), "x.ads.example"), flow("tcp", "192.0.2.1:443"), false},
	} {
		if got := sniffs(scenario.ctx, scenario.flow); got != scenario.want {
			test.Errorf("%s: sniffed = %v, want %v", scenario.name, got, scenario.want)
		}
	}
	// A flow the capture rules sniffed already is not read again.
	if sniffs(sniffedContext(test, "example.com"), flow("tcp", "192.0.2.1:443")) {
		test.Error("a flow that was sniffed is sniffed again")
	}
	// Routes by addresses and ports alone need none, and neither does a rule without routes.
	match := func(kind string, values ...string) config.Match {
		return config.Match{Kinds: map[string]config.Values{kind: values}}
	}
	plain := config.Rule{Name: "plain", Forward: config.Forward{Routes: []config.Route{
		{Match: match("ip", "10.0.0.0/8"), Routes: []config.Route{{Match: match("port", "22"), Action: config.RouteReject}}},
	}}}
	if e.sniffsFlow(plain) != nil || e.sniffsFlow(config.Rule{Name: "none"}) != nil {
		test.Fatal("the flows of a rule whose routes tell nothing by sniffing are sniffed")
	}
	// A route after the way of another is asked only of the flows that come that far.
	plain.Forward.Routes[0].Routes[0].Match = match("protocol", "tls")
	plain.Forward.Routes = append(plain.Forward.Routes, config.Route{Match: match("port", "53"), Action: config.RouteDirect})
	sniffs = e.sniffsFlow(plain)
	if sniffs == nil {
		test.Fatal("no flow of a rule is sniffed for a route after the way of another to match it by protocol")
	}
	for target, want := range map[string]bool{"10.1.1.1:443": true, "192.0.2.1:53": false, "192.0.2.1:443": false} {
		if got := sniffs(context.Background(), flow("tcp", target)); got != want {
			test.Errorf("a flow to %s: sniffed = %v, want %v", target, got, want)
		}
	}
}

// sniffedContext is the ctx a sniff.Handler serves a flow with, an HTTP request to host that it read; the flow is
// served until the test ends.
func sniffedContext(test *testing.T, host string) context.Context {
	test.Helper()
	client, server := net.Pipe()
	done := make(chan struct{})
	test.Cleanup(func() {
		close(done)
		client.Close()
	})
	go client.Write([]byte("GET / HTTP/1.1\r\nHost: " + host + "\r\n\r\n"))
	got := make(chan context.Context, 1)
	handler := &sniff.Handler{Handler: netflow.HandlerFunc(func(ctx context.Context, f netflow.Flow) {
		got <- ctx
		<-done
	})}
	go handler.ServeFlow(context.Background(), flowtest.NewFlow("tcp", netip.MustParseAddrPort("192.0.2.1:80"), netip.MustParseAddrPort("192.168.1.7:50000"), server))
	select {
	case ctx := <-got:
		if sniff.ProtocolOf(ctx) != sniff.HTTP || netflow.Domain(ctx) != host {
			test.Fatalf("the flow was sniffed as %q to %q, want http to %q", sniff.ProtocolOf(ctx), netflow.Domain(ctx), host)
		}
		return ctx
	case <-time.After(ttWait):
		test.Fatal("the flow was not sniffed")
		return nil
	}
}

// TestLocateAndResolve checks what the engine answers the routes: an address that is not public is private whatever
// IP location is, and a domain has no address while IP location resolves none.
func TestLocateAndResolve(test *testing.T) {
	e := routeEngine(test, nil)
	env := e.routeEnv()
	if location, err := env.Locate(context.Background(), netip.MustParseAddr("192.168.1.1")); err != nil || location != (route.Location{Private: true}) {
		test.Fatalf("Locate of a private address = %+v, %v", location, err)
	}
	if location, err := env.Locate(context.Background(), netip.MustParseAddr("8.8.8.8")); !errors.Is(err, geoip.ErrDisabled) || location != (route.Location{}) {
		test.Fatalf("Locate without IP location = %+v, %v, want ErrDisabled", location, err)
	}
	if addrs, err := env.Resolve(context.Background(), "example.com"); !errors.Is(err, geoip.ErrNamesDisabled) || len(addrs) != 0 {
		test.Fatalf("Resolve without IP location = %v, %v, want ErrNamesDisabled", addrs, err)
	}
	request := route.NewRequest("tcp", "www.cn.example:443")
	if list := env.List("cn"); list == nil || list.Match(context.Background(), env, &request) != route.Yes || env.List("other") != nil {
		test.Fatal("List does not return the lists of the engine")
	}
}

// A rule restarts with the routes of its forward way and with their ways, alone.
func TestEnabledRulesRestartARuleWithItsRoutes(test *testing.T) {
	rules := append(routeRules(), config.Rule{Name: "other"})
	_, before := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "", "", "")
	rules[0].Forward.Routes[4].Routes[1].Way[0].LB = []string{"http://kyoto.hop:5"}
	_, way := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "", "", "")
	if before["auto"] == way["auto"] || before["other"] != way["other"] {
		test.Fatal("a change of the way of a route after the way of another did not restart the rule alone")
	}
	rules[0].Forward.Routes[0].Action = config.RouteDirect
	_, routes := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "", "", "")
	if way["auto"] == routes["auto"] || way["other"] != routes["other"] {
		test.Fatal("a change of the routes of a rule did not restart it alone")
	}
}

// TestRoutesThroughARunningEngine checks the routes of a rule from its listener to the targets: a request is refused,
// sent from this machine or sent on through the way of a route, whose hop is a rule of the same engine.
func TestRoutesThroughARunningEngine(test *testing.T) {
	envShuntSetenv(test, "", "")
	target := ttHTTPTarget(test)
	targetURL, err := url.Parse(target.URL)
	if err != nil {
		test.Fatal(err)
	}
	exit := occupyPort(test)
	exitPort := exit.Addr().(*net.TCPAddr).Port
	if err := exit.Close(); err != nil {
		test.Fatal(err)
	}
	hop := []bridgeconfig.Node{{LB: []string{"http://127.0.0.1:" + strconv.Itoa(exitPort)}}}
	conf := &config.Config{
		Lists: []config.List{{Name: "blocked", Entries: []string{"blocked.example"}}},
		Rules: []config.Rule{
			{
				Name:   "auto",
				Listen: config.Listen{Host: "127.0.0.1"},
				Forward: config.Forward{Routes: []config.Route{
					{Match: config.Match{Kinds: map[string]config.Values{"list": {"blocked"}}}, Action: config.RouteReject},
					{Match: config.Match{Kinds: map[string]config.Values{"domain": {"via.example"}}}, Way: hop},
					{Match: config.Match{Kinds: map[string]config.Values{"ip": {"127.0.0.1"}, "port": {targetURL.Port()}}}, Way: hop},
				}},
			},
			{Name: "exit", Listen: config.Listen{Host: "127.0.0.1", Port: uint32(exitPort)}},
		},
	}
	app := newTestApp(test, conf)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	proxyURL := &url.URL{Scheme: "http", Host: app.ruleAddress("auto")}
	exitDials := func() int64 {
		for _, rule := range app.metrics.Snapshot().Rules {
			if rule.Name == "exit" {
				return rule.Stats.Dials
			}
		}
		test.Fatal("no statistics of the rule exit")
		return 0
	}

	// On through the way of the route, whose hop is the rule exit.
	if status, err := requestThrough(test, proxyURL, target.URL); err != nil || status != 200 {
		test.Fatalf("request by the route through a way of its own = %d, %v, want 200", status, err)
	}
	if dials := exitDials(); dials != 1 {
		test.Fatalf("the rule exit dialled %d times, want once, for the request routed through it", dials)
	}
	// Refused by the route of the list.
	if status, err := requestThrough(test, proxyURL, "http://www.blocked.example/"); err == nil && status == 200 {
		test.Fatalf("request to a domain of the rejected list = %d, want it refused", status)
	}
	if dials := exitDials(); dials != 1 {
		test.Fatalf("the rule exit dialled %d times, want the rejected request to dial nothing", dials)
	}

	// A reload with the route gone sends the same request from this machine.
	conf.Rules[0].Forward.Routes = conf.Rules[0].Forward.Routes[:2]
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	proxyURL.Host = app.ruleAddress("auto")
	if status, err := requestThrough(test, proxyURL, target.URL); err != nil || status != 200 {
		test.Fatalf("request without the route = %d, %v, want 200", status, err)
	}
	if dials := exitDials(); dials != 1 {
		test.Fatalf("the rule exit dialled %d times, want the request no route matches to leave from this machine", dials)
	}
}

// TestRoutesDecideEachDestinationOfAUDPSession checks that the routes of a rule decide each destination of one UDP
// session, whatever udp.nat: a full-cone socket, opened before any destination is known, could not follow them.
func TestRoutesDecideEachDestinationOfAUDPSession(test *testing.T) {
	envShuntSetenv(test, "", "")
	allowed, refused := ttUDPEcho(test), ttUDPEcho(test)
	rule := config.Rule{Name: "auto", Forward: config.Forward{Routes: []config.Route{
		{Match: config.Match{Kinds: map[string]config.Values{"network": {"udp"}, "port": {strconv.Itoa(refused.Port)}}}, Action: config.RouteReject},
	}}}
	e := routeEngine(test, []config.Rule{rule})
	base := &ttControlDialer{}
	policy := rulePolicy{base: base, udp: config.UDP{NAT: config.NATFullCone}}
	dialer, err := e.buildDialer(context.Background(), rule, e.metrics.Rule(rule.Name), policy, nil)
	if err != nil {
		test.Fatal(err)
	}
	client := &net.UDPAddr{IP: net.IPv4(198, 18, 0, 1), Port: 50000}
	conn := ttSession(test, newUDPListenConfig(rule, policy, dialer, nil, true), client)
	// The datagram to the rejected destination is lost, as one a firewall drops: only the other has an echo.
	conn.WriteTo([]byte("refused"), refused)
	if _, err := conn.WriteTo([]byte("allowed"), allowed); err != nil {
		test.Fatal(err)
	}
	type echo struct {
		source  net.Addr
		payload string
		err     error
	}
	echoes := make(chan echo, 1)
	go func() {
		buf := make([]byte, 64)
		n, source, err := conn.ReadFrom(buf)
		echoes <- echo{source: source, payload: string(buf[:n]), err: err}
	}()
	select {
	case got := <-echoes:
		if got.err != nil || got.payload != "allowed" || got.source.String() != allowed.String() {
			test.Fatalf("echo = %q from %v, %v, want that of %s", got.payload, got.source, got.err, allowed)
		}
	case <-time.After(ttWait):
		conn.Close()
		test.Fatal("no echo from the destination no route rejects")
	}
	want := []ttDial{{network: "udp", address: allowed.String(), client: client.String()}}
	if got := base.recorded(); !slices.Equal(got, want) || len(base.listened()) != 0 {
		test.Fatalf("base dials %+v and packet listens %+v, want the dial %+v alone", got, base.listened(), want)
	}
}

// TestRoutesByAListOfRules checks that a list read in a format of rules routes by its rules, its exceptions included:
// what holds it is no set of domains, and the routes match it all the same.
func TestRoutesByAListOfRules(test *testing.T) {
	envShuntSetenv(test, "", "")
	rule := config.Rule{Name: "auto", Forward: config.Forward{Routes: []config.Route{
		{Match: config.Match{Kinds: map[string]config.Values{"list": {"gfw"}}}, Action: config.RouteReject},
	}}}
	e := routeEngine(test, []config.Rule{rule})
	dir := test.TempDir()
	file := filepath.Join(dir, "gfwlist.txt")
	// As gfwlist is published: the rules of AutoProxy, in base64.
	content := "[AutoProxy 0.2.9]\n||blocked.example\n|https://www.pathed.example/some/page\n@@||open.blocked.example\n"
	if err := os.WriteFile(file, []byte(base64.StdEncoding.EncodeToString([]byte(content))), 0o600); err != nil {
		test.Fatal(err)
	}
	e.lists.Configure(dir, map[string]lists.List{"gfw": {Sources: []lists.Source{{File: file, Format: lists.FormatAutoProxy}}}})
	recorder := &envShuntBase{}
	policy := rulePolicy{base: localBase{Network: localNetwork, dialer: recorder, packet: localNetwork}}
	dialer, err := e.buildDialer(context.Background(), rule, e.metrics.Rule(rule.Name), policy, nil)
	if err != nil {
		test.Fatal(err)
	}
	for target, listed := range map[string]bool{
		"blocked.example:443": true, "a.blocked.example:443": true, "www.pathed.example:443": true,
		"open.blocked.example:443": false, "pathed.example:443": false, "other.example:443": false,
	} {
		before := len(recorder.recorded())
		ctx, cancel := context.WithTimeout(context.Background(), ttWait)
		conn, err := dialer.DialContext(ctx, "tcp", target)
		cancel()
		if conn != nil {
			conn.Close()
		}
		dials := recorder.recorded()[before:]
		if listed && (!errors.Is(err, syscall.ECONNREFUSED) || len(dials) != 0) {
			test.Errorf("dial of %s = %v after the dials %q, want it refused as the list has it", target, err, dials)
		}
		if !listed && (err != nil || !slices.Equal(dials, []string{"tcp " + target})) {
			test.Errorf("dial of %s = %v after the dials %q, want it dialled as the list has it not", target, err, dials)
		}
	}
}

// TestTraceRoute checks that a connection is traced along routes that are not those of a rule, by the lists and the
// locations of the engine: the route it matches at each fork, to where none does, with what was asked of it.
func TestTraceRoute(test *testing.T) {
	e := routeEngine(test, nil)
	kinds := func(kind string, values ...string) config.Match {
		return config.Match{Kinds: map[string]config.Values{kind: values}}
	}
	routes := []config.Route{
		{Match: kinds("domain", "ads.example"), Action: config.RouteReject},
		{Match: kinds("geoip", "private"), Action: config.RouteDirect},
		{Match: config.Match{Not: config.Matches{kinds("list", "cn")}}, Routes: []config.Route{
			{Match: kinds("port", "22"), Action: config.RouteReject},
			{Match: kinds("network", "udp")},
			{Match: kinds("protocol", "http")},
		}},
	}
	for _, tt := range []struct {
		network, address, protocol string
		want                       api.RouteTrace
	}{
		{"", "ads.example", "", api.RouteTrace{Path: []int{0}, Network: "tcp", Domain: "ads.example", Port: 443}},
		{"tcp", " 192.168.1.9:8080 ", "", api.RouteTrace{Path: []int{1}, Network: "tcp", Address: "192.168.1.9", Port: 8080, Locations: []api.RouteLocation{{Private: true}}}},
		{"tcp", "Example.org:22", "", api.RouteTrace{Path: []int{2, 0}, Network: "tcp", Domain: "example.org", Port: 22}},
		{"udp", "example.org", "", api.RouteTrace{Path: []int{2, 1}, Network: "udp", Domain: "example.org", Port: 443}},
		{"tcp", "example.org", "", api.RouteTrace{Path: []int{2}, Network: "tcp", Domain: "example.org", Port: 443}},
		{"tcp", "www.cn.example", "", api.RouteTrace{Path: []int{}, Network: "tcp", Domain: "www.cn.example", Port: 443}},
		{"tcp", "2001:db8::1", "", api.RouteTrace{Path: []int{2}, Network: "tcp", Address: "2001:db8::1", Port: 443}},
		// As though sniffing told the protocol, whose port it takes without one.
		{"", "example.org", "http", api.RouteTrace{Path: []int{2, 2}, Network: "tcp", Protocol: "http", Domain: "example.org", Port: 80}},
		{"", "example.org:8080", "http", api.RouteTrace{Path: []int{2, 2}, Network: "tcp", Protocol: "http", Domain: "example.org", Port: 8080}},
		{"", "example.org", "ssh", api.RouteTrace{Path: []int{2, 0}, Network: "tcp", Protocol: "ssh", Domain: "example.org", Port: 22}},
		{"", "example.org", "quic", api.RouteTrace{Path: []int{2, 1}, Network: "udp", Protocol: "quic", Domain: "example.org", Port: 443}},
	} {
		got, err := e.TraceRoute(context.Background(), routes, tt.network, tt.address, tt.protocol)
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			test.Errorf("TraceRoute(%q, %q, %q) = %+v, %v, want %+v", tt.network, tt.address, tt.protocol, got, err, tt.want)
		}
	}
	if got, err := e.TraceRoute(context.Background(), nil, "tcp", "example.org", ""); err != nil || len(got.Path) != 0 {
		test.Errorf("TraceRoute without routes = %+v, %v, want no path", got, err)
	}
	for _, tt := range []struct {
		routes           []config.Route
		network, address string
		want             string
	}{
		{routes, "tcp", " ", "address is empty"},
		{routes, "icmp", "example.org", `network "icmp" is neither tcp nor udp`},
		{[]config.Route{{Match: kinds("geoip", "china")}}, "tcp", "example.org", `routes[0].match.geoip: "china" is no country code`},
		{routes, "tcp", "example.org#gopher", `protocol "gopher" is none of`},
		{routes, "tcp", "example.org#quic", "protocol quic is not carried over tcp"},
		{routes, "udp", "example.org#tls", "protocol tls is not carried over udp"},
	} {
		address, protocol, _ := strings.Cut(tt.address, "#")
		if _, err := e.TraceRoute(context.Background(), tt.routes, tt.network, address, protocol); err == nil || !strings.HasPrefix(err.Error(), tt.want) {
			test.Errorf("TraceRoute(%q, %q) = %v, want an error starting with %q", tt.network, tt.address, err, tt.want)
		}
	}
}

// handoffRules are a rule whose routes hand connections to the rule office, at its fork and after the way of a route,
// and office, whose own routes send HTTP from this machine.
func handoffRules() []config.Rule {
	match := func(kind string, values ...string) config.Match {
		return config.Match{Kinds: map[string]config.Values{kind: values}}
	}
	hop := func(url string) []bridgeconfig.Node { return []bridgeconfig.Node{{LB: []string{url}}} }
	return []config.Rule{
		{Name: "auto", Forward: config.Forward{Way: hop("http://gate.hop:1"), Routes: []config.Route{
			{Match: match("domain", "*.office.example"), Rule: "office"},
			{Match: match("domain", "*.deep.example"), Way: hop("http://jp.hop:2"), Routes: []config.Route{{Rule: "office"}}},
		}}},
		{Name: "office", Forward: config.Forward{Way: hop("http://office.hop:5"), Routes: []config.Route{
			{Match: match("protocol", "http"), Action: config.RouteDirect},
		}}},
	}
}

// handoffEngine is a routeEngine that knows rules, which the routes hand connections to.
func handoffEngine(test *testing.T, rules []config.Rule) *Engine {
	e := routeEngine(test, rules)
	byName := make(map[string]config.Rule, len(rules))
	for _, rule := range rules {
		byName[rule.Name] = rule
	}
	e.routedRules.Store(&byName)
	return e
}

// TestRoutesHandConnectionsToARule checks that a route that names a rule sends its connections on as that rule
// forwards its own: through its way and its routes, from this machine whatever hops come before the fork.
func TestRoutesHandConnectionsToARule(test *testing.T) {
	envShuntSetenv(test, "", "")
	rules := handoffRules()
	e := handoffEngine(test, rules)
	recorder := &routeBase{}
	policy := rulePolicy{base: localBase{Network: localNetwork, dialer: recorder, packet: localNetwork}}
	dialer, err := e.buildDialer(context.Background(), rules[0], e.metrics.Rule("auto"), policy, nil)
	if err != nil {
		test.Fatal(err)
	}
	for _, scenario := range []struct {
		name   string
		ctx    context.Context
		target string
		want   string
	}{
		{"no route", context.Background(), "example.com:443", "gate.hop:1 > example.com:443"},
		{"handed to the rule at the fork", context.Background(), "a.office.example:443", "office.hop:5 > a.office.example:443"},
		{"handed to the rule after the way of a route", context.Background(), "x.deep.example:443", "office.hop:5 > x.deep.example:443"},
		{"on along the routes of that rule", sniffedContext(test, "b.office.example"), "192.0.2.1:80", "192.0.2.1:80"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			before := len(recorder.recorded())
			ctx, cancel := context.WithTimeout(scenario.ctx, ttWait)
			defer cancel()
			conn, err := dialer.DialContext(ctx, "tcp", scenario.target)
			if err != nil {
				test.Fatal(err)
			}
			defer conn.Close()
			if dials := recorder.recorded()[before:]; !slices.Equal(dials, []string{scenario.want}) {
				test.Fatalf("dials = %q, want %q alone", dials, scenario.want)
			}
		})
	}
	// The hops of the rule handed to are counted as its own: the rule that hands them over has gate.hop and jp.hop.
	for _, rule := range e.metrics.Snapshot().Rules {
		var urls []string
		for _, hop := range rule.Forward {
			for _, url := range hop.URLs {
				urls = append(urls, url.URL)
			}
		}
		want := map[string][]string{"auto": {"http://gate.hop:1", "http://jp.hop:2"}, "office": {"http://office.hop:5"}}[rule.Name]
		if !slices.Equal(urls, want) {
			test.Errorf("hops of rule %s = %q, want %q", rule.Name, urls, want)
		}
		// Each connection counts in every route it took, and where it matched none of a fork, in none of it; one
		// handed over in the routes of both rules.
		routes := map[string]int64{}
		for _, route := range rule.Routes {
			routes[route.Path] = route.Stats.Total
		}
		wantRoutes := map[string]map[string]int64{"auto": {"*": 1, "0": 2, "1": 1, "1.0": 1}, "office": {"*": 2, "0": 1}}[rule.Name]
		if !maps.Equal(routes, wantRoutes) {
			test.Errorf("routes of rule %s = %v, want %v", rule.Name, routes, wantRoutes)
		}
	}
}

// TestRuleHandoffsCountInTheRuleThatHands checks that a connection handed to a rule the statistics do not count, a
// disabled one, counts in the routes of the rule that hands it over by those it took there, whatever the routes of the
// other rule make of it.
func TestRuleHandoffsCountInTheRuleThatHands(test *testing.T) {
	envShuntSetenv(test, "", "")
	rules := handoffRules()
	rules[1].Disabled = true
	e := handoffEngine(test, rules)
	policy := rulePolicy{base: localBase{Network: localNetwork, dialer: &routeBase{}, packet: localNetwork}}
	dialer, err := e.buildDialer(context.Background(), rules[0], e.metrics.Rule("auto"), policy, nil)
	if err != nil {
		test.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), ttWait)
	defer cancel()
	conn, err := dialer.DialContext(ctx, "tcp", "x.deep.example:443")
	if err != nil {
		test.Fatal(err)
	}
	defer conn.Close()
	snapshot := e.metrics.Snapshot()
	if len(snapshot.Rules) != 1 {
		test.Fatalf("rules counted = %d, want auto alone", len(snapshot.Rules))
	}
	routes := map[string]int64{}
	for _, route := range snapshot.Rules[0].Routes {
		routes[route.Path] = route.Stats.Total
	}
	if want := map[string]int64{"1": 1, "1.0": 1}; !maps.Equal(routes, want) {
		test.Errorf("routes of auto = %v, want %v", routes, want)
	}
}

// TestRuleHandoffsSniffTraceAndRestart checks that what the routes of a rule handed connections to match by is
// sniffed for, traced and restarts the rule that hands them over.
func TestRuleHandoffsSniffTraceAndRestart(test *testing.T) {
	rules := handoffRules()
	e := handoffEngine(test, rules)
	match := func(kind string, values ...string) config.Match {
		return config.Match{Kinds: map[string]config.Values{kind: values}}
	}
	// By the port alone, the routes ask sniffing nothing but those of office.
	byPort := config.Rule{Name: "port", Forward: config.Forward{Routes: []config.Route{{Match: match("port", "80"), Rule: "office"}}}}
	sniffs := e.sniffsFlow(byPort)
	if sniffs == nil {
		test.Fatal("no flow handed to a rule whose routes match by protocol is sniffed")
	}
	flow := func(target string) netflow.Flow {
		a, _ := net.Pipe()
		return flowtest.NewFlow("tcp", netip.MustParseAddrPort(target), netip.MustParseAddrPort("192.168.1.7:50000"), a)
	}
	for target, want := range map[string]bool{"192.0.2.1:80": true, "192.0.2.1:443": false} {
		if got := sniffs(context.Background(), flow(target)); got != want {
			test.Errorf("a flow to %s: sniffed = %v, want %v", target, got, want)
		}
	}
	if needs := e.sniffsDial(byPort.Forward.Routes); needs == nil || !needs(context.Background(), "tcp", "192.0.2.1:80") || needs(context.Background(), "tcp", "192.0.2.1:443") {
		test.Error("the dials of a proxy listener handed to a rule whose routes match by protocol are not sniffed alone")
	}
	for _, tt := range []struct {
		address, protocol string
		want              []api.RouteHandoff
	}{
		{"www.office.example", "http", []api.RouteHandoff{{Rule: "office", Path: []int{0}}}},
		{"www.office.example", "", []api.RouteHandoff{{Rule: "office", Path: []int{}}}},
		{"www.deep.example", "http", []api.RouteHandoff{{Rule: "office", Path: []int{0}}}},
		{"example.com", "http", nil},
	} {
		got, err := e.TraceRoute(context.Background(), rules[0].Forward.Routes, "", tt.address, tt.protocol)
		if err != nil || !reflect.DeepEqual(got.Rules, tt.want) {
			test.Errorf("TraceRoute(%q, %q).Rules = %+v, %v, want %+v", tt.address, tt.protocol, got.Rules, err, tt.want)
		}
	}
	_, before := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "", "", "")
	rules[1].Forward.Way[0].LB = []string{"http://office.hop:6"}
	_, after := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "", "", "")
	if before["auto"] == after["auto"] || before["office"] == after["office"] {
		test.Fatal("a change of the way of a rule did not restart the rule that hands it connections")
	}
}

// TestListFormatDetectedIsSaved checks that the format auto-detection tells of a source of a list that names none is
// written into the config, as though chosen, keeping its comments.
func TestListFormatDetectedIsSaved(test *testing.T) {
	dir := test.TempDir()
	store := config.NewStore(dir)
	if err := os.WriteFile(filepath.Join(dir, "ads.txt"), []byte("[Adblock Plus 2.0]\n||ads.example^\n"), 0o600); err != nil {
		test.Fatal(err)
	}
	if err := store.SaveRaw([]byte("lists:\n  - name: ads\n    sources:\n      - file: ./ads.txt # by hand\n")); err != nil {
		test.Fatal(err)
	}
	e := New(store, Options{})
	test.Cleanup(e.lists.Close)
	test.Cleanup(e.hostsFiles.Close)
	conf, err := store.Load()
	if err != nil {
		test.Fatal(err)
	}
	e.lists.Configure(config.ListCacheDir(dir), conf.ListSources(dir))
	deadline := time.Now().Add(ttWait)
	for {
		conf, err := store.Load()
		if err != nil {
			test.Fatal(err)
		}
		if format := conf.Lists[0].Sources[0].Format; format == lists.FormatABP {
			break
		} else if time.Now().After(deadline) {
			test.Fatalf("the format of the source = %q, want the one told, %q", format, lists.FormatABP)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if raw, _ := store.LoadRaw(); !strings.Contains(string(raw), "# by hand") {
		test.Errorf("the config lost its comment: %q", raw)
	}
}
