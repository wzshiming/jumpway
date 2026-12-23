package control

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/app/lists"
	"github.com/wzshiming/jumpway/app/traffic"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
	_ "github.com/wzshiming/permuteproxy/protocols/all"
)

// uncapturedRuntime is a runtime that captures nothing: it tells that the TUN runs from the rule the configuration
// selects, and records the captures it was to run.
type uncapturedRuntime struct {
	Runtime
	mu       sync.Mutex
	captures []config.Capture
}

func (r *uncapturedRuntime) Apply(conf *config.Config) error {
	r.mu.Lock()
	r.captures = append(r.captures, conf.Capture)
	r.mu.Unlock()
	conf.Capture = config.Capture{}
	return r.Runtime.Apply(conf)
}

func (r *uncapturedRuntime) Snapshot() api.Snapshot {
	snapshot := r.Runtime.Snapshot()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.captures) != 0 {
		snapshot.TUNRule = r.captures[len(r.captures)-1].Rule
	}
	return snapshot
}

func TestSelectMode(test *testing.T) {
	recorded := ttRecordSystemProxy(test)
	if !api.TUNSupported && !api.TPROXYSupported {
		test.Skip("the transparent proxy is not offered on this system")
	}
	app := newTestApp(test, &settings.Settings{
		Rules: []config.Rule{
			{Name: "alpha", Listen: config.Listen{Host: "127.0.0.1"}},
			{Name: "socks", Listen: config.Listen{Host: "127.0.0.1", Protocols: []config.Protocol{{Type: config.ProtocolSOCKS5}}}},
			{Name: "database", Listen: config.Listen{Host: "127.0.0.1"}, Forward: config.Forward{Host: "127.0.0.1", Port: 9}},
		},
	})
	runtime := &uncapturedRuntime{Runtime: app.runtime}
	app.use(runtime)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}

	for _, refused := range []struct{ mode, name, want string }{
		{"proxy", "alpha", `mode "proxy" is unknown`},
		{appapi.ModeSystemProxy, "socks", `mode "system-proxy" cannot run from rule "socks"`},
		{appapi.ModeTUN, "missing", `mode "tun" cannot run from rule "missing"`},
		// A port forward is no proxy, and carries no capture.
		{appapi.ModeTUN, "database", `mode "tun" cannot run from rule "database"`},
	} {
		if err := app.SelectMode(refused.mode, refused.name); err == nil || err.Error() != refused.want {
			test.Fatalf("SelectMode(%q, %q) = %v, want %q", refused.mode, refused.name, err, refused.want)
		}
	}
	if calls := recorded(); len(calls) != 0 {
		test.Fatalf("refused selections set the system proxy: %q", calls)
	}

	if err := app.SelectMode(appapi.ModeSystemProxy, "alpha"); err != nil {
		test.Fatal(err)
	}
	if rule := app.Status().Modes.SystemProxy.Rule; rule != "alpha" {
		test.Fatalf("system proxy rule = %q, want alpha", rule)
	}
	if calls := recorded(); len(calls) != 1 || calls[0] != app.Snapshot().LocalProxyAddress("alpha") {
		test.Fatalf("system proxy calls = %q, want the address of alpha", calls)
	}

	// The TUN entry is saved in the config, as the tray saves it, and the runtime has it.
	if err := app.SelectMode(appapi.ModeTUN, "alpha"); err != nil {
		test.Fatal(err)
	}
	if rule := app.Status().Modes.TransparentProxy.Rule; rule != "alpha" {
		test.Fatalf("TUN rule = %q, want alpha", rule)
	}
	conf, err := app.store.Load()
	if err != nil {
		test.Fatal(err)
	}
	if want := (config.Capture{Mode: config.CaptureTUN, Rule: "alpha"}); conf.Capture != want {
		test.Fatalf("saved capture = %+v, want %+v", conf.Capture, want)
	}
	if applied := runtime.captures[len(runtime.captures)-1]; applied != conf.Capture {
		test.Fatalf("applied capture = %+v, want the saved one", applied)
	}

	if err := app.SelectMode(appapi.ModeTUN, ""); err != nil {
		test.Fatal(err)
	}
	if conf, err = app.store.Load(); err != nil || conf.Capture != (config.Capture{}) || app.Status().Modes.TransparentProxy.Rule != "" {
		test.Fatalf("capture after turning the TUN off = %+v, %v", conf.Capture, err)
	}

	// A controller that leaves the system proxy alone refuses to set it.
	app.noSystemProxy = true
	if err := app.SelectMode(appapi.ModeSystemProxy, ""); err == nil || !strings.Contains(err.Error(), "not offered") {
		test.Fatalf("SelectMode of the system proxy of a headless controller = %v, want it refused", err)
	}
}

// TestReloadKeepsTheAppOnAnInvalidConfig checks that settings that do not load or validate leave the web UI and the
// rules as they are, and that their error shows until settings that do are applied.
func TestReloadKeepsTheAppOnAnInvalidConfig(test *testing.T) {
	conf := &settings.Settings{Rules: []config.Rule{{Name: "direct"}}}
	app := newTestApp(test, conf)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	before := app.Status()
	for _, contents := range []string{"web_ui: [", "rules:\n  - name: ''\n", "language: xx\n"} {
		if err := app.store.SaveRaw([]byte(contents)); err != nil {
			test.Fatal(err)
		}
		err := app.Reload()
		if err == nil {
			test.Fatal("invalid hand-edited config accepted")
		}
		after := app.Status()
		if !after.Running || after.Address != before.Address || after.Error != err.Error() || len(after.Rules) != 1 || after.Rules[0] != before.Rules[0] {
			test.Fatalf("invalid config replaced what runs: %+v", after)
		}
		if err := app.Snapshot().WebErr; err != nil {
			test.Fatalf("load/validation error polluted that of the web UI: %v", err)
		}
	}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil || app.Status().Error != "" {
		test.Fatalf("valid reload did not clear load error: %v, %+v", err, app.Status())
	}
}

// TestListFormatDetectedIsSaved checks that the format auto-detection tells of a source of a list that names none is
// written into the config, as though chosen, keeping its comments.
func TestListFormatDetectedIsSaved(test *testing.T) {
	app := newTestApp(test, &settings.Settings{})
	dir := app.store.Dir()
	if err := os.WriteFile(filepath.Join(dir, "ads.txt"), []byte("[Adblock Plus 2.0]\n||ads.example^\n"), 0o600); err != nil {
		test.Fatal(err)
	}
	if err := app.store.SaveRaw([]byte("lists:\n  - name: ads\n    sources:\n      - file: ./ads.txt # by hand\n")); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	ttWaitUntil(test, "the format to be saved", func() bool {
		conf, err := app.store.Load()
		if err != nil {
			test.Fatal(err)
		}
		return conf.Lists[0].Sources[0].Format == lists.FormatABP
	})
	if raw, _ := app.store.LoadRaw(); !strings.Contains(string(raw), "# by hand") {
		test.Errorf("the config lost its comment: %q", raw)
	}
}

func TestReloadKeepsTheWebUIListener(test *testing.T) {
	app := newTestApp(test, &settings.Settings{Rules: []config.Rule{{Name: "direct"}}})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	status, listener := app.Status(), app.webListener
	if status.Rules[0].Address == status.Address || app.WebURL() != "http://"+status.Address {
		test.Fatalf("the web UI is at %s, status %+v", app.WebURL(), status)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if app.webListener != listener || app.Status().Address != status.Address {
		test.Fatal("same configured Web UI address replaced the listener")
	}
}

func TestReloadReportsWebAndRuleErrors(test *testing.T) {
	webPort, rulePort := occupyPort(test), occupyPort(test)
	conf := &settings.Settings{
		WebUI: config.Address{Port: uint32(webPort.Addr().(*net.TCPAddr).Port)},
		Rules: []config.Rule{{Name: "occupied", Listen: config.Listen{Port: uint32(rulePort.Addr().(*net.TCPAddr).Port)}}, {Name: "direct"}},
	}
	app := newTestApp(test, conf)
	err := app.Reload()
	if err == nil || !strings.Contains(err.Error(), "web_ui: ") || !strings.Contains(err.Error(), `rule "occupied": `) {
		test.Fatalf("joined reload error = %v", err)
	}
	status := app.Status()
	if status.Running || status.Error == "" || !status.Rules[1].Running {
		test.Fatalf("web bind failure prevented rules: %+v", status)
	}
	if err := app.store.SaveRaw([]byte("rules: [")); err != nil {
		test.Fatal(err)
	}
	loadErr := app.Reload()
	// The retry of the web listener may run on the worker meanwhile, so webErr is read under the lock.
	app.mu.Lock()
	webErr := app.webErr
	app.mu.Unlock()
	if loadErr == nil || app.Status().Error != loadErr.Error() || webErr == nil {
		test.Fatal("load error did not take precedence over retained web listener error")
	}
	webPort.Close()
	rulePort.Close()
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil || !app.Status().Running || app.Status().Error != "" {
		test.Fatalf("web listener did not recover: %v, %+v", err, app.Status())
	}
}

func TestMetricsEndpoint(test *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	address := listener.Addr().(*net.TCPAddr)
	listener.Close()
	app := newTestApp(test, &settings.Settings{Metrics: config.Address{Port: uint32(address.Port)}, Rules: []config.Rule{{Name: "direct"}}})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	transport := &http.Transport{DisableKeepAlives: true}
	test.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: time.Second}
	response, err := client.Get("http://" + address.String() + "/metrics")
	if err != nil {
		test.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		test.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), `jumpway_rule_connections_total{rule="direct"}`) ||
		!strings.Contains(string(body), "go_goroutines") {
		test.Fatalf("metrics response = %s, %s", response.Status, body)
	}
	response, err = client.Get("http://" + app.Status().Address + "/apis/stats")
	if err != nil {
		test.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		test.Fatalf("statistics response = %s", response.Status)
	}
	var snapshot traffic.Snapshot
	if err := json.NewDecoder(response.Body).Decode(&snapshot); err != nil {
		test.Fatal(err)
	}
	if len(snapshot.Rules) != 1 || snapshot.Rules[0].Name != "direct" {
		test.Fatalf("unexpected HTTP statistics: %+v", snapshot)
	}
}

// TestDisconnectThroughTheWebUI checks that the web UI closes a live connection the runtime counts.
func TestDisconnectThroughTheWebUI(test *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) { io.WriteString(writer, "target") }))
	test.Cleanup(target.Close)
	app := newTestApp(test, &settings.Settings{Rules: []config.Rule{{
		Name:    "forward",
		Listen:  config.Listen{Host: "127.0.0.1"},
		Forward: config.Forward{Host: "127.0.0.1", Port: uint32(target.Listener.Addr().(*net.TCPAddr).Port)},
	}}})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	connection, err := net.DialTimeout("tcp", app.Status().Rules[0].Address, time.Second)
	if err != nil {
		test.Fatal(err)
	}
	defer connection.Close()
	var live uint64
	ttWaitUntil(test, "the connection to be counted", func() bool {
		snapshot := app.Runtime().Traffic().Snapshot()
		if len(snapshot.Rules) != 1 || len(snapshot.Rules[0].Connections) != 1 {
			return false
		}
		live = snapshot.Rules[0].Connections[0].ID
		return true
	})
	request, err := http.NewRequest(http.MethodDelete, app.WebURL()+"/apis/stats/connections/"+strconv.FormatUint(live, 10), nil)
	if err != nil {
		test.Fatal(err)
	}
	response, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: time.Second}).Do(request)
	if err != nil {
		test.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		test.Fatalf("DELETE response = %s", response.Status)
	}
	if err := connection.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		test.Fatal(err)
	}
	if size, err := connection.Read(make([]byte, 1)); size != 0 || err == nil {
		test.Fatalf("Read after the disconnect = (%d, %v), want EOF or error", size, err)
	} else if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
		test.Fatalf("the disconnect did not close the client: %v", err)
	}
}

// TestBrokenSettingsLeaveTheRulesTakenUpShown has the settings break while the app is not running: the next run shows the
// rules that ran on, and the system proxy stays at the one it points at.
func TestBrokenSettingsLeaveTheRulesTakenUpShown(test *testing.T) {
	recorded := ttRecordSystemProxy(test)
	var last systemProxyWant
	record := setSystemProxy
	setSystemProxy = func(want systemProxyWant) { last = want; record(want) }
	conf := &settings.Settings{SystemProxy: settings.SystemProxy{Protocols: []string{"socks"}, Bypass: true, PAC: "http://{address}/proxy.pac", Exclusive: true}}
	conf.Rules = []config.Rule{{Name: "alpha", Listen: config.Listen{Host: "127.0.0.1"}}}
	conf.NoProxy.List = []string{"corp.example"}
	first := newTestApp(test, conf)
	if err := first.Reload(); err != nil {
		test.Fatal(err)
	}
	if err := first.SelectMode(appapi.ModeSystemProxy, "alpha"); err != nil {
		test.Fatal(err)
	}
	address := first.Snapshot().LocalProxyAddress("alpha")
	first.Leave()
	first.Wait()
	set := last
	if err := first.store.SaveRaw([]byte("rules: [")); err != nil {
		test.Fatal(err)
	}

	second := New(first.store, Options{})
	second.SetObserver(&ttUpdates{})
	second.SetWebHandler(http.NotFoundHandler())
	if err := second.Init(); err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() {
		second.Stop()
		second.Wait()
	})
	second.Start()
	// It comes after Start on the worker.
	if err := second.Reload(); err == nil {
		test.Fatal("the broken settings are applied")
	}
	status := second.Status()
	if len(status.Rules) != 1 || !status.Rules[0].Running || status.Rules[0].Address != address {
		test.Errorf("the rules are %+v, want alpha at %s", status.Rules, address)
	}
	if status.Modes.SystemProxy.Rule != "alpha" {
		test.Errorf("the system proxy is of %q, want alpha", status.Modes.SystemProxy.Rule)
	}
	if calls := recorded(); len(calls) == 0 || calls[len(calls)-1] != address {
		test.Errorf("the system proxy was set to %q, want it left at %s", calls, address)
	}
	if !set.SOCKS || !set.equal(last) {
		test.Errorf("the system proxy is %+v, want it left as %+v", last, set)
	}
}
