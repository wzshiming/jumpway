package control

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wzshiming/bored/client"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/app/lists"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
)

// TestDownloadsReachTheRuntime has the lists and the hosts files of a config downloaded, those of the default download
// rule through the forward way of that rule, here the SOCKS5 proxy of another one, and read by the runtime.
func TestDownloadsReachTheRuntime(test *testing.T) {
	// The runtime, which has the environment of this process, goes to loopback by its hops all the same.
	for _, name := range []string{"no_proxy", "NO_PROXY", "only_proxy", "ONLY_PROXY"} {
		test.Setenv(name, "")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name := r.URL.Path[1:]; name == "hosts.example" {
			_, _ = io.WriteString(w, "192.0.2.1 "+name+"\n")
		} else {
			_, _ = io.WriteString(w, name+"\n")
		}
	}))
	defer server.Close()
	target := server.Listener.Addr().String()

	exit := config.Rule{Name: "exit", Listen: config.Listen{Host: "127.0.0.1"}}
	app := newTestApp(test, &settings.Settings{Config: config.Config{Rules: []config.Rule{exit}}})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	address := ttWaitStatus(test, app, func(status appapi.Status) bool {
		return len(status.Rules) == 1 && status.Rules[0].Running
	}).Rules[0].Address
	conf := &settings.Settings{Config: config.Config{
		// The download rule need not run: only its forward way is used.
		Rules: []config.Rule{exit, {
			Name: "via", Disabled: true,
			Forward: config.Forward{Way: []bridgeconfig.Node{{LB: []string{"socks5://" + address}}}},
		}},
		Defaults: config.Defaults{DownloadRule: "via"},
		Lists: []config.List{
			{Name: "proxied", Sources: []config.ListSource{{URL: server.URL + "/proxied.example", Format: lists.FormatText}}},
			{Name: "direct", Sources: []config.ListSource{{URL: server.URL + "/direct.example", Format: lists.FormatText, DownloadDirect: true}}},
		},
		DNS: config.DNS{Groups: []config.DNSGroup{{Name: "g", Servers: []string{"1.1.1.1"}, HostsFiles: []config.HostsFile{{URL: server.URL + "/hosts.example", DownloadDirect: true}}}}},
	}}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	read := func(statuses []client.List, count int) bool {
		for _, status := range statuses {
			source := status.Sources[0]
			if source.Error != "" {
				test.Fatalf("%s: %s", status.Name, source.Error)
			}
			if source.Loading || source.Entries == 0 || source.Updated.IsZero() {
				return false
			}
		}
		return len(statuses) == count
	}
	ttWaitUntil(test, "the downloads", func() bool { return read(app.Lists(), 2) && read(app.HostsFiles(), 1) })
	dials := func() int64 {
		for _, rule := range app.runtime.Traffic().Snapshot().Rules {
			for _, entry := range rule.Targets {
				if rule.Name == "exit" && entry.Address == target {
					return entry.Stats.Dials
				}
			}
		}
		return 0
	}
	ttWaitUntil(test, "the download through the rule", func() bool { return dials() == 1 })

	before := app.Lists()
	if err := app.RefreshList("proxied"); err != nil {
		test.Fatal(err)
	}
	if err := app.RefreshHostsFiles("g"); err != nil {
		test.Fatal(err)
	}
	if err := app.RefreshList("none"); err == nil {
		test.Fatal("a list that is not was refreshed")
	}
	ttWaitUntil(test, "the refresh", func() bool {
		return dials() == 2 && read(app.Lists(), 2) && app.Lists()[1].Sources[0].Updated.After(before[1].Sources[0].Updated)
	})
}
