package engine

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/bridge/chain"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/hostmatcher"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/lists"
	"github.com/wzshiming/jumpway/metrics"
)

// waitForList waits for the status of the list name to satisfy ready.
func waitForList(test *testing.T, app *Engine, name string, ready func(lists.Status) bool) lists.Status {
	test.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		for _, status := range app.Lists() {
			if status.Name == name && ready(status) {
				return status
			}
		}
		if time.Now().After(deadline) {
			test.Fatalf("list %s did not converge: %+v", name, app.Lists())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A list downloads its URL through lists.<name>.download_rule: here a rule whose forward way is another running
// rule's SOCKS5 proxy, which then sees the download as its own traffic. A rule whose way cannot be reached fails the
// download, which never goes direct instead, and a list that names no rule any more drops the rule's transport.
func TestListDownloadThroughRule(test *testing.T) {
	previousNoProxy := chain.NoProxy
	chain.NoProxy = hostmatcher.NewMatcher(nil)
	test.Cleanup(func() { chain.NoProxy = previousNoProxy })

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = io.WriteString(rw, "listed.example\n10.9.0.0/16\n")
	}))
	defer server.Close()
	target := server.Listener.Addr().String()

	exit := config.Rule{Name: "exit", Listen: config.Listen{Host: "127.0.0.1"}}
	app := newTestApp(test, &config.Config{Rules: []config.Rule{exit}})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	exitAddress := ttWaitStatus(test, app, func(status api.Status) bool {
		return len(status.Rules) == 1 && status.Rules[0].Running
	}).Rules[0].Address

	// A rule whose way nothing listens on: the download fails, and does not reach the server directly.
	dead := config.Rule{
		Name:     "dead",
		Disabled: true,
		Forward:  config.Forward{Way: []bridgeconfig.Node{{LB: []string{"socks5://127.0.0.1:1"}}}},
	}
	// The download rule need not run: only its forward way is used.
	via := config.Rule{
		Name:     "via",
		Disabled: true,
		Forward:  config.Forward{Way: []bridgeconfig.Node{{LB: []string{"socks5://" + exitAddress}}}},
	}
	conf := &config.Config{
		Rules: []config.Rule{exit, dead, via},
		Lists: map[string]config.List{"remote": {URL: server.URL + "/list.txt", DownloadRule: "dead"}},
	}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	waitForList(test, app, "remote", func(status lists.Status) bool { return status.Error != "" })
	if got := requests.Load(); got != 0 {
		test.Fatalf("requests = %d, want none: the download must not go direct", got)
	}

	conf.Lists["remote"] = config.List{URL: server.URL + "/list.txt", DownloadRule: "via"}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	status := waitForList(test, app, "remote", func(status lists.Status) bool { return status.Entries == 2 })
	if status.Error != "" {
		test.Fatalf("status = %+v, want no error", status)
	}
	waitForSnapshot(test, app, func(snapshot metrics.Snapshot) bool {
		for _, rule := range snapshot.Rules {
			if rule.Name != "exit" {
				continue
			}
			for _, entry := range rule.Targets {
				if entry.Address == target {
					return true
				}
			}
		}
		return false
	})
	app.listDownloads.mu.Lock()
	rules := len(app.listDownloads.byRule)
	viaTransport := app.listDownloads.byRule["via"]
	app.listDownloads.mu.Unlock()
	if rules != 1 || viaTransport == nil {
		test.Fatalf("list transports = %d, want the one of via alone", rules)
	}

	// Direct again, the list keeps what it holds, and the transport of via is dropped and refuses.
	conf.Lists["remote"] = config.List{URL: server.URL + "/list.txt"}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	app.listDownloads.mu.Lock()
	rules = len(app.listDownloads.byRule)
	app.listDownloads.mu.Unlock()
	if rules != 0 {
		test.Fatalf("list transports = %d, want none", rules)
	}
	request := httptest.NewRequest(http.MethodGet, server.URL+"/list.txt", nil)
	if _, err := viaTransport.RoundTrip(request); err == nil || !strings.Contains(err.Error(), "no list downloads") {
		test.Fatalf("dropped transport RoundTrip = %v, want it refused", err)
	}
	waitForList(test, app, "remote", func(status lists.Status) bool { return status.Entries == 2 })
}
