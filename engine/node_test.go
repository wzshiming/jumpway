package engine

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"testing"

	"github.com/wzshiming/bridge/chain"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/metrics"
)

// A hop that names a node goes through its URL, and the hop is counted by it.
func TestReloadDialsThroughNamedNode(test *testing.T) {
	// NO_PROXY of the environment would send the loopback target round the hop.
	previousNoProxy, previousOnlyProxy := chain.NoProxy, chain.OnlyProxy
	chain.NoProxy, chain.OnlyProxy = nil, nil
	test.Cleanup(func() { chain.NoProxy, chain.OnlyProxy = previousNoProxy, previousOnlyProxy })
	gate := occupyPort(test)
	gatePort := gate.Addr().(*net.TCPAddr).Port
	if err := gate.Close(); err != nil {
		test.Fatal(err)
	}
	gateURL := fmt.Sprintf("http://127.0.0.1:%d", gatePort)
	app := newTestApp(test, &config.Config{
		Nodes: []config.Node{{Name: "gate", Entries: []string{gateURL}}, {Name: "all", Entries: []string{"gate"}}},
		Rules: []config.Rule{
			{Name: "gate", Listen: config.Listen{Host: "127.0.0.1", Port: uint32(gatePort)}},
			{Name: "office", Forward: config.Forward{Way: []bridgeconfig.Node{{LB: []string{"all"}}}}},
		},
	})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	var office string
	for _, rule := range app.Status().Rules {
		if rule.Name == "office" {
			office = rule.Address
		}
	}
	target := ttHTTPTarget(test)
	if code, err := requestThrough(test, &url.URL{Scheme: "http", Host: office}, target.URL); err != nil || code != http.StatusOK {
		test.Fatalf("proxy response = %d, %v; want 200", code, err)
	}
	waitForSnapshot(test, app, func(snapshot metrics.Snapshot) bool {
		counted := map[string]bool{}
		for _, rule := range snapshot.Rules {
			counted[rule.Name] = rule.Stats.Total >= 1
			if rule.Name == "office" && (len(rule.Forward) != 1 || len(rule.Forward[0].URLs) != 1 || rule.Forward[0].URLs[0].URL != gateURL) {
				return false
			}
		}
		return counted["gate"] && counted["office"]
	})
}
