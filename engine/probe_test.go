package engine

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/wzshiming/bridge/chain"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/metrics"
)

// A probe goes out through the way of a rule, of a node alone or directly, and a port forward proxies nothing.
func TestProbeTransport(test *testing.T) {
	previousNoProxy, previousOnlyProxy := chain.NoProxy, chain.OnlyProxy
	chain.NoProxy, chain.OnlyProxy = nil, nil
	test.Cleanup(func() { chain.NoProxy, chain.OnlyProxy = previousNoProxy, previousOnlyProxy })
	gate := occupyPort(test)
	gatePort := gate.Addr().(*net.TCPAddr).Port
	if err := gate.Close(); err != nil {
		test.Fatal(err)
	}
	web := occupyPort(test)
	app := newTestApp(test, &config.Config{
		WebUI: config.Address{Host: "127.0.0.1", Port: uint32(web.Addr().(*net.TCPAddr).Port)},
		Nodes: []config.Node{{Name: "gate", Entries: []string{fmt.Sprintf("http://127.0.0.1:%d", gatePort)}}, {Name: "all", Entries: []string{"gate"}}},
		Rules: []config.Rule{
			{Name: "gate", Listen: config.Listen{Host: "127.0.0.1", Port: uint32(gatePort)}},
			{Name: "office", Forward: config.Forward{Way: []bridgeconfig.Node{{LB: []string{"all"}}}}},
			{Name: "ssh", Forward: config.Forward{Host: "127.0.0.1", Port: 22}},
		},
	})
	if _, err := app.ProbeTransport(context.Background(), api.ProbeVia{}); err == nil {
		test.Fatal("probe before the first reload: no error")
	}
	// The web UI takes its port once it is free, after the gate took its own.
	web.Close()
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if vias, want := app.ProbeVias(), (api.ProbeVias{Rules: []string{"gate", "office"}, Nodes: []string{"gate", "all"}}); !reflect.DeepEqual(vias, want) {
		test.Fatalf("vias = %#v, want %#v", vias, want)
	}
	target := ttHTTPTarget(test)
	for _, via := range []api.ProbeVia{{}, {Rule: "office"}, {Node: "all"}, {Process: true}} {
		ctx, cancel := context.WithCancel(context.Background())
		transport, err := app.ProbeTransport(ctx, via)
		if err != nil {
			test.Fatalf("%s: %v", via, err)
		}
		response, err := (&http.Client{Transport: transport}).Get(target.URL)
		if err != nil {
			test.Fatalf("%s: %v", via, err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		cancel()
		if string(body) != "target" {
			test.Fatalf("%s: body = %q", via, body)
		}
	}
	// The probes through the node went through the gate, and none was counted for the office.
	waitForSnapshot(test, app, func(snapshot metrics.Snapshot) bool {
		for _, rule := range snapshot.Rules {
			if rule.Name == "gate" {
				return rule.Stats.Total >= 2
			}
		}
		return false
	})
	for _, rule := range app.metrics.Snapshot().Rules {
		if rule.Name == "office" && rule.Stats.Total != 0 {
			test.Fatalf("office counted %d probes", rule.Stats.Total)
		}
	}
	for _, via := range []api.ProbeVia{{Rule: "ssh"}, {Rule: "none"}, {Node: "none"}, {Rule: "office", Node: "all"}, {Rule: "office", Process: true}} {
		if _, err := app.ProbeTransport(context.Background(), via); err == nil {
			test.Errorf("%s: no error", via)
		}
		if conn, err := app.ProbePacket(context.Background(), via); err == nil {
			conn.Close()
			test.Errorf("packet %s: no error", via)
		}
	}
	// A datagram probe directly reaches an echo and reads its answer back.
	echo, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	defer echo.Close()
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := echo.ReadFrom(buf)
			if err != nil {
				return
			}
			_, _ = echo.WriteTo(buf[:n], from)
		}
	}()
	conn, err := app.ProbePacket(context.Background(), api.ProbeVia{})
	if err != nil {
		test.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.WriteTo([]byte("ping"), echo.LocalAddr()); err != nil {
		test.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 16)
	n, _, err := conn.ReadFrom(buf)
	if err != nil || string(buf[:n]) != "ping" {
		test.Fatalf("echo = %q, %v", buf[:n], err)
	}
}

// What goes as another process follows the system proxy JumpWay sets, for the schemes it is set for, and dials plainly
// with none set.
func TestProbeAsAnotherProcess(test *testing.T) {
	const address = "127.0.0.1:1080"
	for _, tc := range []struct {
		name        string
		want        systemProxyWant
		http, https string
	}{
		{"none set", systemProxyWant{}, "", ""},
		{"both", systemProxyWant{Address: address, HTTP: true, HTTPS: true}, "http://" + address, "http://" + address},
		{"HTTPS alone", systemProxyWant{Address: address, HTTPS: true}, "", "http://" + address},
		{"SOCKS for the rest", systemProxyWant{Address: address, HTTP: true, SOCKS: true}, "http://" + address, "socks5h://" + address},
	} {
		app := &Engine{systemProxyApplied: tc.want}
		proxy := app.processProxy()
		for target, want := range map[string]string{"http://example.com/": tc.http, "https://example.com/": tc.https} {
			request, err := http.NewRequest(http.MethodGet, target, nil)
			if err != nil {
				test.Fatal(err)
			}
			got, err := proxy(request)
			if err != nil {
				test.Fatal(err)
			}
			if s := fmt.Sprint(got); (want == "" && got != nil) || (want != "" && s != want) {
				test.Errorf("%s: proxy of %s = %v, want %q", tc.name, target, got, want)
			}
		}
	}
}
