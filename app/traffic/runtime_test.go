package traffic

import (
	"bufio"
	"bytes"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/bridge/chain"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"gopkg.in/yaml.v3"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/boredapi"
	"github.com/wzshiming/jumpway/app/translate"
	"github.com/wzshiming/jumpway/settings/config"
)

// ownNames are the names of a configuration written for the runtime itself.
type ownNames struct{}

func (ownNames) Rules() []string { return []string{"exit", "main"} }

func (ownNames) Entry(name string) (translate.Entry, bool) { return translate.Entry{Rule: name}, true }

func (ownNames) Hop(entry, way string, index int) (translate.Owner, bool) {
	return translate.Owner{Rule: entry, Way: way, Index: index}, true
}

func (ownNames) Route(entry, path string) (string, string, []api.RouteHandoff) {
	return entry, path, nil
}

func (ownNames) URL(redacted string) string { return redacted }

// given are the addresses freeAddress returned: the system may give a port that was closed again to the next who asks.
var given sync.Map

// freeAddress is a loopback address nothing listens at, another one each time.
func freeAddress(t *testing.T) string {
	t.Helper()
	for {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		address := listener.Addr().String()
		_ = listener.Close()
		if _, taken := given.LoadOrStore(address, true); !taken {
			return address
		}
	}
}

// startRuntime runs conf in a real runtime and is its client.
func startRuntime(t *testing.T, conf *boredconfig.Config, api, metrics string) *boredapi.Client {
	t.Helper()
	// The hops of a runtime follow the NO_PROXY of its environment, which may name loopback.
	noProxy, onlyProxy := chain.NoProxy, chain.OnlyProxy
	chain.NoProxy, chain.OnlyProxy = nil, nil
	t.Cleanup(func() { chain.NoProxy, chain.OnlyProxy = noProxy, onlyProxy })
	conf.Admin.API = boredconfig.API{Endpoint: boredconfig.Endpoint{Listen: boredconfig.Address(api)}, Endpoints: boredconfig.AllEndpoints}
	conf.Admin.Metrics = boredconfig.Endpoint{Listen: boredconfig.Address(metrics)}
	text, err := yaml.Marshal(conf)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), text, 0o600); err != nil {
		t.Fatal(err)
	}
	runtime, err := bored.Start(bored.Options{Dir: dir, Log: slog.NewTextHandler(io.Discard, nil)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runtime.Stop)
	c, err := boredapi.New(api, metrics)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

// openThrough opens a connection through the HTTP proxy at proxy to a server that echoes, sends and receives ping, and is
// the address of that server.
func openThrough(t *testing.T, proxy string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = io.Copy(conn, conn)
	}()
	target := listener.Addr().String()
	conn, err := net.Dial("tcp", proxy)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(conn, "CONNECT "+target+" HTTP/1.1\r\nHost: "+target+"\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, nil)
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("connect through the runtime: %v, %v", response, err)
	}
	if _, err := io.WriteString(conn, "ping"); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(reader, make([]byte, 4)); err != nil {
		t.Fatal(err)
	}
	return target
}

// TestFamilies has a real runtime tell every metric the statistics are made of, by the labels they are told apart by.
func TestFamilies(t *testing.T) {
	proxy, exit := freeAddress(t), freeAddress(t)
	conf := boredconfig.Default()
	conf.Proxies = []boredconfig.Proxy{
		{Name: "main", Listen: boredconfig.Address(proxy), ForwardWay: "main"},
		{Name: "exit", Listen: boredconfig.Address(exit)},
	}
	conf.Ways = []boredconfig.Way{{Name: "main", Routes: []boredconfig.Route{{Hops: []boredconfig.Hop{{"http://" + exit}}}}}}
	client := startRuntime(t, conf, freeAddress(t), freeAddress(t))
	target := openThrough(t, proxy)

	text, err := client.Metrics(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	parser := expfmt.NewTextParser(model.UTF8Validation)
	families, err := parser.TextToMetricFamilies(bytes.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	has := func(name string, labels ...string) {
		t.Helper()
		if len(families[name].GetMetric()) == 0 {
			t.Errorf("the runtime has no %s", name)
			return
		}
		told := map[string]bool{}
		for _, pair := range families[name].GetMetric()[0].GetLabel() {
			told[pair.GetName()] = true
		}
		for _, label := range labels {
			if !told[label] {
				t.Errorf("%s has no label %s", name, label)
			}
		}
	}
	for level, labels := range levels {
		for name := range counted {
			has(level+name, labels...)
		}
		has(level+"bytes_total", "direction")
	}
	has(metricSince)
	has(metricInfo, "rule", "tun")
	has(metricHop, "rule", "way", "hop", "url", "parent")
	has(metricEvicted, "rule")

	s := NewSource()
	s.use(client, ownNames{})
	snapshot := s.Snapshot()
	if len(snapshot.Rules) != 2 || snapshot.Rules[1].Name != "main" {
		t.Fatalf("Snapshot() = %+v", snapshot)
	}
	main := snapshot.Rules[1]
	// A rule counts what its clients send and receive, the handshake too.
	if stats := main.Stats; stats.Up <= 4 || stats.Down <= 4 || stats.Active != 1 || stats.Total != 1 || stats.Dials != 1 || stats.DialFailures != 0 ||
		stats.LatencyMs <= 0 || stats.LatencyMs != stats.AvgLatencyMs || stats.LastUp == "" || stats.LastDown == "" || stats.LastActive == "" {
		t.Errorf("stats %+v", stats)
	}
	if len(main.Forward) != 1 || main.Forward[0].URLs[0].URL != "http://"+exit || main.Forward[0].Stats.Dials != 1 ||
		len(main.Targets) != 1 || main.Targets[0].Stats.Up != 4 || main.Targets[0].Address != target || len(main.Routes) != 1 || main.Routes[0].Path != "0" || len(main.Connections) != 1 {
		t.Errorf("rule %+v", main)
	}
	if since := s.Since(); time.Since(since) > time.Minute || time.Since(since) < 0 {
		t.Errorf("Since() = %s", since)
	}
	if clients := s.LiveClients(); len(clients) != 2 || clients[0].Network != "tcp" {
		t.Errorf("LiveClients() = %+v", clients)
	}
	since := s.Since()
	s.Reset()
	if after := s.Snapshot(); after.Rules[1].Stats.Up != 0 || !s.Since().After(since) {
		t.Errorf("after a reset, since %s, %+v", s.Since(), after.Rules[1].Stats)
	}
	if err := s.Disconnect(main.Connections[0].ID); err != nil {
		t.Errorf("Disconnect() = %v", err)
	}
	if err := s.Disconnect(1 << 40); err == nil {
		t.Error("Disconnect() closed a connection there is none of")
	}
	// The TUN addresses are those of an interface, which only the system knows.
	if loopback := addressesOf(loopbackName(t)); len(loopback) == 0 || addressesOf("no such device") != nil {
		t.Errorf("the addresses of the loopback device are %v", loopback)
	}
}

func loopbackName(t *testing.T) string {
	t.Helper()
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range interfaces {
		if i.Flags&net.FlagLoopback != 0 {
			return i.Name
		}
	}
	t.Skip("no loopback device")
	return ""
}

// TestSettings has a real runtime run settings, one of whose rules has a name of the captures and hands off to the other.
func TestSettings(t *testing.T) {
	listen := func(address string) config.Listen {
		_, port, _ := net.SplitHostPort(address)
		number, _ := strconv.ParseUint(port, 10, 32)
		return config.Listen{Host: "127.0.0.1", Port: uint32(number)}
	}
	hop := func(url string) []bridgeconfig.Node { return []bridgeconfig.Node{{LB: []string{url}}} }
	proxy, exit := freeAddress(t), freeAddress(t)
	conf := &config.Config{Rules: []config.Rule{
		{Name: "tun", Listen: listen(proxy), Forward: config.Forward{Routes: []config.Route{
			{Match: config.Match{Kinds: map[string]config.Values{"domain": {"a.example"}}}, Way: hop("socks5://192.0.2.1:1")},
			{Rule: "home"},
		}}},
		{Name: "home", Listen: listen(freeAddress(t)), Forward: config.Forward{Way: hop("http://" + exit)}},
		{Name: "exit", Listen: listen(exit)},
	}}
	api, metrics := freeAddress(t), freeAddress(t)
	translated, n, err := translate.Config(conf, translate.Options{
		ConfigDir: t.TempDir(), Home: t.TempDir(), Getenv: func(string) string { return "" }, API: api, Metrics: metrics,
		Probes: &translate.Probes{Username: "u", Password: "p"},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := NewSource()
	s.Use(startRuntime(t, translated, api, metrics), n)
	target := openThrough(t, proxy)

	snapshot := s.Snapshot()
	if len(snapshot.Rules) != 3 || snapshot.Rules[0].Name != "tun" || snapshot.Rules[1].Name != "home" {
		t.Fatalf("Snapshot() = %+v", snapshot)
	}
	tun, home := snapshot.Rules[0], snapshot.Rules[1]
	if tun.Stats.Up <= 4 || len(tun.Forward) != 1 || tun.Forward[0].Stats.Dials != 0 || len(tun.Targets) != 1 || tun.Targets[0].Address != target ||
		len(tun.Routes) != 1 || tun.Routes[0].Path != "1" {
		t.Errorf("the rule %+v", tun)
	}
	if home.Stats.Up != 0 || len(home.Forward) != 1 || home.Forward[0].Stats.Dials != 1 || home.Forward[0].URLs[0].URL != "http://"+exit {
		t.Errorf("the rule it hands off to %+v", home)
	}
	if len(tun.Connections) != 1 || len(tun.Connections[0].Path) != 1 || tun.Connections[0].Path[0].Index != 2 || *tun.Connections[0].Route != "1" {
		t.Errorf("its connections %+v", tun.Connections)
	}
	if clients := s.LiveClients(); len(clients) != 2 || clients[1].Rule != "tun" || clients[1].Network != "tcp" {
		t.Errorf("LiveClients() = %+v", clients)
	}
}
