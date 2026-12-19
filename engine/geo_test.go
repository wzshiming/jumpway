package engine

import (
	"context"
	"io"

	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wzshiming/bridge/chain"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/hostmatcher"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/jumpway/route"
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
	exitAddress := ttWaitStatus(test, app, func(status api.Status) bool {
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

// TestListDownloadThroughRule checks that a list that names a download_rule is downloaded through the forward way of
// that rule, here another running rule's SOCKS5 proxy, which sees the download as its own traffic, and that a list
// without one does not go through it.
func TestListDownloadThroughRule(test *testing.T) {
	previousNoProxy := chain.NoProxy
	chain.NoProxy = hostmatcher.NewMatcher(nil)
	test.Cleanup(func() { chain.NoProxy = previousNoProxy })

	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(rw, r.URL.Path[1:]+"\n")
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
	via := config.Rule{
		Name:     "via",
		Disabled: true,
		Forward:  config.Forward{Way: []bridgeconfig.Node{{LB: []string{"socks5://" + exitAddress}}}},
	}
	conf := &config.Config{
		Rules: []config.Rule{exit, via},
		Lists: []config.List{
			{Name: "proxied", Sources: []config.ListSource{{URL: server.URL + "/proxied.example", DownloadRule: "via"}}},
		},
	}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	exitTargets := func() int64 {
		for _, rule := range app.metrics.Snapshot().Rules {
			if rule.Name == "exit" {
				for _, entry := range rule.Targets {
					if entry.Address == target {
						return entry.Stats.Dials
					}
				}
			}
		}
		return 0
	}
	waitForSnapshot(test, app, func(metrics.Snapshot) bool {
		return exitTargets() == 1 && listHas(app.lists.Get("proxied"), "proxied.example")
	})

	// A list without a download rule downloads directly; one dropped takes its rule's chain with it.
	conf.Lists = []config.List{{Name: "direct", Sources: []config.ListSource{{URL: server.URL + "/direct.example"}}}}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	waitForSnapshot(test, app, func(metrics.Snapshot) bool { return listHas(app.lists.Get("direct"), "direct.example") })
	if app.listTransport("via") != nil {
		test.Fatal("the chain of a rule no list downloads through is kept")
	}
	if count := exitTargets(); count != 1 {
		test.Fatalf("the rule exit carried %d downloads of the server, want the list without a download rule not through it", count)
	}
}

// listHas reports whether list holds the domain, as the routes ask it of a connection to it.
func listHas(list route.Condition, domain string) bool {
	if list == nil {
		return false
	}
	r := route.NewRequest("tcp", domain+":443")
	r.Sniffed = true
	return list.Match(context.Background(), nil, &r) == route.Yes
}

// TestDownloadsThroughTheDefaultRule checks that the IP location databases, the lists and the hosts files of the DNS
// that choose no download_rule of their own download through the default one, here a rule whose forward way is another
// running rule's SOCKS5 proxy, which sees the downloads as its own traffic, that one that is download_direct does not,
// and that changing the default alone switches them to a direct connection at the next reload.
func TestDownloadsThroughTheDefaultRule(test *testing.T) {
	previousNoProxy := chain.NoProxy
	chain.NoProxy = hostmatcher.NewMatcher(nil)
	test.Cleanup(func() { chain.NoProxy = previousNoProxy })

	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(rw, r.URL.Path[1:]+"\n")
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
	via := config.Rule{
		Name:     "via",
		Disabled: true,
		Forward:  config.Forward{Way: []bridgeconfig.Node{{LB: []string{"socks5://" + exitAddress}}}},
	}
	conf := &config.Config{
		Rules:    []config.Rule{exit, via},
		Defaults: config.Defaults{DownloadRule: "via"},
		Lists: []config.List{
			{Name: "defaulted", Sources: []config.ListSource{{URL: server.URL + "/defaulted.example"}}},
			{Name: "direct", Sources: []config.ListSource{{URL: server.URL + "/direct.example", DownloadDirect: true}}},
		},
	}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	exitTargets := func() int64 {
		for _, rule := range app.metrics.Snapshot().Rules {
			if rule.Name == "exit" {
				for _, entry := range rule.Targets {
					if entry.Address == target {
						return entry.Stats.Dials
					}
				}
			}
		}
		return 0
	}
	waitForSnapshot(test, app, func(metrics.Snapshot) bool {
		return exitTargets() == 1 && listHas(app.lists.Get("defaulted"), "defaulted.example") && listHas(app.lists.Get("direct"), "direct.example")
	})

	// The databases download through the default rule too.
	client := &http.Client{Transport: app.geoDownload, Timeout: 5 * time.Second}
	response, err := client.Get(server.URL + "/country.csv")
	if err != nil {
		test.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	response.Body.Close()
	waitForSnapshot(test, app, func(metrics.Snapshot) bool { return exitTargets() == 2 })
	app.geoDownload.mu.Lock()
	viaTransport := app.geoDownload.current
	app.geoDownload.mu.Unlock()

	// Only the default changes: the databases and the list download directly, and the chain of the rule is dropped.
	conf.Defaults.DownloadRule = ""
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	app.geoDownload.mu.Lock()
	direct := app.geoDownload.key == "" && app.geoDownload.current != viaTransport
	app.geoDownload.mu.Unlock()
	if !direct {
		test.Fatal("clearing the default download_rule did not switch the databases to a direct connection")
	}
	if app.listTransport("via") != nil {
		test.Fatal("the chain of a rule no list downloads through any more is kept")
	}
	updated := func() time.Time {
		for _, status := range app.lists.Status() {
			if status.Name == "defaulted" && len(status.Sources) == 1 && !status.Sources[0].Loading {
				return status.Sources[0].Updated
			}
		}
		return time.Time{}
	}
	before := updated()
	if err := app.lists.Refresh("defaulted"); err != nil {
		test.Fatal(err)
	}
	ttWaitUntil(test, "the list downloaded again", func() bool { return updated().After(before) })
	if count := exitTargets(); count != 2 {
		test.Fatalf("the rule exit carried %d downloads of the server, want the list downloaded again directly", count)
	}

	// The hosts files of the DNS follow the default as the lists do.
	conf.Defaults.DownloadRule = "via"
	conf.Lists = nil
	conf.DNS = config.DNS{Groups: []config.DNSGroup{{Name: "g", Servers: []string{"1.1.1.1"}, HostsFiles: []config.HostsFile{{URL: server.URL + "/hosts"}}}}}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if app.listTransport("via") == nil {
		test.Fatal("a hosts file without a download_rule does not download through the default one")
	}
	conf.DNS.Groups[0].HostsFiles[0].DownloadDirect = true
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if app.listTransport("via") != nil {
		test.Fatal("a hosts file that is download_direct downloads through the default download_rule")
	}
}

// TestDownloadsThroughARuleEscapeTheTUN checks that while a TUN runs, a list and the IP location databases that
// download through a rule dial its first hop over the base that escapes the TUN, as the rules do, rather than into the
// TUN; and that the TUN starting or stopping alone rebuilds the chains of the downloads at the reload it takes.
func TestDownloadsThroughARuleEscapeTheTUN(test *testing.T) {
	previousNoProxy := chain.NoProxy
	chain.NoProxy = hostmatcher.NewMatcher(nil)
	test.Cleanup(func() { chain.NoProxy = previousNoProxy })

	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(rw, r.URL.Path[1:]+"\n")
	}))
	defer server.Close()

	alpha := ttTUNRule("alpha", 0)
	// On a port of its own, which it keeps when the TUN starting restarts it.
	exitPort, exitAddress := ttFreePort(test)
	exit := config.Rule{Name: "exit", Listen: config.Listen{Host: "127.0.0.1", Port: exitPort}}
	app, recorder := ttNewTUNApp(test, &config.Config{Rules: []config.Rule{alpha, exit}}, &ttTUNOpener{})
	ttStart(test, app)
	conf := &config.Config{
		Rules: []config.Rule{alpha, exit, {
			Name:     "via",
			Disabled: true,
			Forward:  config.Forward{Way: []bridgeconfig.Node{{LB: []string{"socks5://" + exitAddress}}}},
		}},
		Defaults: config.Defaults{DownloadRule: "via"},
		Lists:    []config.List{{Name: "l", Sources: []config.ListSource{{URL: server.URL + "/l.example"}}}},
	}
	ttSaveAndReload(test, app, conf)
	// The first hop of the downloads, dialed over the base that escapes the TUN.
	escaped := func() int {
		_, dialed := recorder.recorded()
		count := 0
		for _, address := range dialed {
			if address == exitAddress {
				count++
			}
		}
		return count
	}
	updated := func() time.Time {
		for _, status := range app.lists.Status() {
			if status.Name == "l" && len(status.Sources) == 1 && !status.Sources[0].Loading {
				return status.Sources[0].Updated
			}
		}
		return time.Time{}
	}
	download := func(what string) {
		test.Helper()
		before := updated()
		if err := app.lists.Refresh("l"); err != nil {
			test.Fatal(err)
		}
		ttWaitUntil(test, what, func() bool { return updated().After(before) })
		client := &http.Client{Transport: app.geoDownload, Timeout: 5 * time.Second}
		response, err := client.Get(server.URL + "/country.csv")
		if err != nil {
			test.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		response.Body.Close()
	}
	ttWaitUntil(test, "the list downloaded", func() bool { return !updated().IsZero() })
	download("the list downloaded again without a TUN")
	if count := escaped(); count != 0 {
		test.Fatalf("without a TUN the downloads dialed the first hop over the escape of the TUN %d times, want none", count)
	}

	// The TUN starts, and nothing else changes: the chains of the downloads are built again over its escape, through
	// which their first hop is dialed anew.
	if err := app.selectTUN("alpha"); err != nil {
		test.Fatal(err)
	}
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Running && status.Rules[0].Tun == "utun9" })
	download("the list downloaded again while the TUN runs")
	if count := escaped(); count < 2 {
		test.Fatalf("while the TUN runs the list and the databases dialed the first hop of their rule over its escape %d times, want both did", count)
	}

	// The TUN stops: the downloads dial from this machine as they are again.
	if err := app.selectTUN(""); err != nil {
		test.Fatal(err)
	}
	count := escaped()
	download("the list downloaded again once the TUN stopped")
	if after := escaped(); after != count {
		test.Fatalf("once the TUN stopped the downloads still dialed over its escape %d times, want none", after-count)
	}
}
