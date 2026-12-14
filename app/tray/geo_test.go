package tray

import (
	"io"

	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wzshiming/bridge/chain"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/hostmatcher"
	"github.com/wzshiming/jumpway/app/web/services/configs"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/metrics"
)

// The databases download through ip_location.download_rule: here a rule whose forward way is
// another running rule's SOCKS5 proxy, which then sees the download as its own traffic.
func TestGeoDownloadThroughRule(test *testing.T) {
	previousNoProxy := chain.NoProxy
	chain.NoProxy = hostmatcher.NewMatcher(nil)
	test.Cleanup(func() { chain.NoProxy = previousNoProxy })

	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(rw, "database")
	}))
	defer server.Close()
	target := server.Listener.Addr().String()

	exit := config.Rule{Name: "exit", Listen: config.Listen{Host: "127.0.0.1"}}
	app := newTestApp(test, &config.Config{Rules: []config.Rule{exit}})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	exitAddress := waitForStatus(test, app, func(status configs.Status) bool {
		return len(status.Rules) == 1 && status.Rules[0].Running
	}).Rules[0].Address

	// The download rule need not run: only its forward way is used.
	via := config.Rule{
		Name:     "via",
		Disabled: true,
		Forward:  config.Forward{Way: []bridgeconfig.Node{{LB: []string{"socks5://" + exitAddress}}}},
	}
	conf := &config.Config{Rules: []config.Rule{exit, via}, IPLocation: config.IPLocation{DownloadRule: "via"}}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if got := app.geo.Settings().Transport; got != app.geoDownload {
		test.Fatalf("geo transport = %v, want the app's download transport", got)
	}
	app.geoDownload.mu.Lock()
	viaTransport := app.geoDownload.current
	app.geoDownload.mu.Unlock()

	client := &http.Client{Transport: app.geoDownload, Timeout: 5 * time.Second}
	response, err := client.Get(server.URL + "/country.csv")
	if err != nil {
		test.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if string(body) != "database" {
		test.Fatalf("body = %q", body)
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

	// An unrelated change keeps the chain; a change to the download rule's way rebuilds it.
	conf.Rules = append(conf.Rules, config.Rule{Name: "other", Disabled: true})
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	app.geoDownload.mu.Lock()
	kept := app.geoDownload.current == viaTransport
	app.geoDownload.mu.Unlock()
	if !kept {
		test.Fatal("an unrelated change rebuilt the download chain")
	}
	conf.IPLocation.DownloadRule = ""
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	app.geoDownload.mu.Lock()
	direct := app.geoDownload.key == "" && app.geoDownload.current != viaTransport && app.geoDownload.current.Proxy != nil
	app.geoDownload.mu.Unlock()
	if !direct {
		test.Fatal("clearing download_rule did not switch to a direct connection")
	}
}

func TestValidateDownloadRule(test *testing.T) {
	rules := []config.Rule{
		{Name: "proxy"},
		{Name: "fixed", Forward: config.Forward{Host: "127.0.0.1", Port: 22}},
	}
	for name, want := range map[string]bool{"": true, "proxy": true, "fixed": false, "missing": false} {
		err := config.Validate(&config.Config{Rules: rules, IPLocation: config.IPLocation{DownloadRule: name}})
		if (err == nil) != want {
			test.Errorf("download_rule %q: err = %v", name, err)
		}
	}
}
