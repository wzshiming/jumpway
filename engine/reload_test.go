package engine

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/geoip"
	"github.com/wzshiming/jumpway/metrics"
)

func TestReloadWebUIWithoutRules(test *testing.T) {
	app := newTestApp(test, &config.Config{})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	status := app.Status()
	if !status.Running || status.Address == "" || status.Error != "" || status.Rules == nil || len(status.Rules) != 0 {
		test.Fatalf("unexpected status: %+v", status)
	}
	transport := &http.Transport{}
	test.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: time.Second}
	response, err := client.Get("http://" + status.Address + "/apis/configs/status")
	if err != nil {
		test.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		test.Fatalf("status response: %s", response.Status)
	}
	var reported api.Status
	if err := json.NewDecoder(response.Body).Decode(&reported); err != nil {
		test.Fatal(err)
	}
	if reported.Address != status.Address || !reported.Running || reported.Rules == nil || len(reported.Rules) != 0 {
		test.Fatalf("unexpected HTTP status: %+v", reported)
	}
}

func TestReloadConfiguresIPLocation(test *testing.T) {
	app := newTestApp(test, &config.Config{IPLocation: config.IPLocation{ASNSource: "iptoasn-ip2asn-asn", UpdateInterval: "6h"}})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	want := geoip.Settings{
		CountrySource:  geoip.DefaultCountrySource,
		ASNSource:      "iptoasn-ip2asn-asn",
		UpdateInterval: 6 * time.Hour,
		CachePath:      filepath.Join(app.store.Dir(), "cache", "iplocation"),
		// Unset means on.
		ResolveNames:      true,
		ResolveProxyHosts: true,
		Transport:         app.geoDownload,
	}
	if got := app.geo.Settings(); got != want {
		test.Fatalf("geo settings = %+v, want %+v", got, want)
	}

	if err := app.store.Save(&config.Config{IPLocation: config.IPLocation{Disabled: true}}); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if _, status := app.geo.Lookup(netip.MustParseAddr("8.8.8.8")); status != geoip.StatusDisabled {
		test.Fatalf("status after disabling = %s", status)
	}
}

func TestReloadKeepsUnchangedRuleConnections(test *testing.T) {
	target := startEchoServer(test)
	conf := &config.Config{Rules: []config.Rule{
		{
			Name:    "a",
			Listen:  config.Listen{Host: "127.0.0.1"},
			Forward: config.Forward{Host: "127.0.0.1", Port: uint32(target.Addr().(*net.TCPAddr).Port)},
		},
		{Name: "b"},
	}}
	app := newTestApp(test, conf)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	before := app.Status()
	connection, err := net.DialTimeout("tcp", before.Rules[0].Address, time.Second)
	if err != nil {
		test.Fatal(err)
	}
	defer connection.Close()
	reader := bufio.NewReader(connection)
	assertTunnelEcho(test, connection, reader, "before reload\n")
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	assertTunnelEcho(test, connection, reader, "after identical reload\n")
	if address := app.Status().Rules[0].Address; address != before.Rules[0].Address {
		test.Fatalf("identical reload changed a's address: got %q, want %q", address, before.Rules[0].Address)
	}
	available := occupyPort(test)
	conf.Rules[1].Listen.Port = uint32(available.Addr().(*net.TCPAddr).Port)
	if err := available.Close(); err != nil {
		test.Fatal(err)
	}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	assertTunnelEcho(test, connection, reader, "after changing b\n")
	after := app.Status()
	if len(after.Rules) != 2 || after.Rules[0].Name != "a" || after.Rules[1].Name != "b" {
		test.Fatalf("rule order after reload: %+v", after.Rules)
	}
	if !after.Rules[0].Running || after.Rules[0].Address != before.Rules[0].Address {
		test.Fatalf("changing b replaced a's listener: before=%+v, after=%+v", before.Rules[0], after.Rules[0])
	}
	assertListenerClosed(test, before.Rules[1].Address)
	if !after.Rules[1].Running || after.Rules[1].Address != available.Addr().String() {
		test.Fatalf("changed rule listener: %+v", after.Rules[1])
	}
	proxy, err := net.DialTimeout("tcp", after.Rules[1].Address, time.Second)
	if err != nil {
		test.Fatal(err)
	}
	defer proxy.Close()
	if snapshot := app.metrics.Snapshot(); len(snapshot.Rules[0].Connections) != 1 {
		test.Fatalf("unchanged rule lost its live connection: %+v", snapshot.Rules[0])
	}
}

func TestReloadRestartsChangedRule(test *testing.T) {
	firstTarget, secondTarget := startEchoServer(test), startEchoServer(test)
	available := occupyPort(test)
	conf := &config.Config{Rules: []config.Rule{{
		Name:    "a",
		Listen:  config.Listen{Host: "127.0.0.1", Port: uint32(available.Addr().(*net.TCPAddr).Port)},
		Forward: config.Forward{Host: "127.0.0.1", Port: uint32(firstTarget.Addr().(*net.TCPAddr).Port)},
	}}}
	if err := available.Close(); err != nil {
		test.Fatal(err)
	}
	app := newTestApp(test, conf)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	connection, err := net.DialTimeout("tcp", app.Status().Rules[0].Address, time.Second)
	if err != nil {
		test.Fatal(err)
	}
	defer connection.Close()
	assertTunnelEcho(test, connection, connection, "first target\n")
	conf.Rules[0].Forward.Port = uint32(secondTarget.Addr().(*net.TCPAddr).Port)
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	assertTunnelClosed(test, connection)
	status := app.Status()
	if status.Rules[0].Target != secondTarget.Addr().String() || status.Rules[0].Address != available.Addr().String() {
		test.Fatalf("changed forward target/listener: %+v", status.Rules[0])
	}
	replacement, err := net.DialTimeout("tcp", status.Rules[0].Address, time.Second)
	if err != nil {
		test.Fatal(err)
	}
	defer replacement.Close()
	assertTunnelEcho(test, replacement, replacement, "second target\n")
}

func TestReloadNoProxyChangeRestartsProxyRulesOnly(test *testing.T) {
	target := startMultiEchoServer(test)
	conf := &config.Config{Rules: []config.Rule{
		{
			Name:    "a",
			Listen:  config.Listen{Host: "127.0.0.1"},
			Forward: config.Forward{Host: "127.0.0.1", Port: uint32(target.Addr().(*net.TCPAddr).Port)},
		},
		{Name: "p"},
	}}
	app := newTestApp(test, conf)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	before := app.Status()
	forward, err := net.DialTimeout("tcp", before.Rules[0].Address, time.Second)
	if err != nil {
		test.Fatal(err)
	}
	defer forward.Close()
	assertTunnelEcho(test, forward, forward, "forward before no_proxy change\n")
	proxy, err := net.DialTimeout("tcp", before.Rules[1].Address, time.Second)
	if err != nil {
		test.Fatal(err)
	}
	defer proxy.Close()
	if err := proxy.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		test.Fatal(err)
	}
	address := target.Addr().String()
	if _, err := io.WriteString(proxy, "CONNECT "+address+" HTTP/1.1\r\nHost: "+address+"\r\n\r\n"); err != nil {
		test.Fatal(err)
	}
	reader := bufio.NewReader(proxy)
	response, err := http.ReadResponse(reader, &http.Request{Method: http.MethodConnect})
	if err != nil {
		test.Fatal(err)
	}
	defer response.Body.Close()
	if response.Proto != "HTTP/1.1" || response.StatusCode != http.StatusOK {
		test.Fatalf("CONNECT response = %s %s, want HTTP/1.1 200", response.Proto, response.Status)
	}
	assertTunnelEcho(test, proxy, reader, "proxy before no_proxy change\n")
	conf.NoProxy.List = []string{"example.invalid"}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	assertTunnelClosed(test, proxy)
	assertTunnelEcho(test, forward, forward, "forward after no_proxy change\n")
	if address := app.Status().Rules[0].Address; address != before.Rules[0].Address {
		test.Fatalf("no_proxy changed forward address: got %q, want %q", address, before.Rules[0].Address)
	}
}

func TestReloadRestartsNotRunningRule(test *testing.T) {
	occupied := occupyPort(test)
	app := newTestApp(test, &config.Config{Rules: []config.Rule{
		{Name: "occupied", Listen: config.Listen{Port: uint32(occupied.Addr().(*net.TCPAddr).Port)}},
		{Name: "direct"},
	}})
	if err := app.Reload(); err == nil || !strings.Contains(err.Error(), `rule "occupied": `) {
		test.Fatalf("initial reload error = %v", err)
	}
	if status := app.Status(); status.Rules[0].Running || !status.Rules[1].Running {
		test.Fatalf("initial bind failure status: %+v", status)
	}
	if err := occupied.Close(); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if status := app.Status(); !status.Rules[0].Running || status.Rules[0].Error != "" {
		test.Fatalf("reload did not restart failed rule: %+v", status)
	}
}

func TestReloadRetainsStatsAcrossReload(test *testing.T) {
	conf := &config.Config{Rules: []config.Rule{{Name: "a"}, {Name: "b"}}}
	app := newTestApp(test, conf)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	target := ttHTTPTarget(test)
	for _, rule := range app.Status().Rules {
		if code, err := requestThrough(test, &url.URL{Scheme: "http", Host: rule.Address}, target.URL); err != nil || code != http.StatusOK {
			test.Fatalf("rule %q response = %d, %v; want 200", rule.Name, code, err)
		}
	}
	before := waitForSnapshot(test, app, func(snapshot metrics.Snapshot) bool {
		if len(snapshot.Rules) != 2 {
			return false
		}
		for _, rule := range snapshot.Rules {
			if rule.Stats.Total != 1 || rule.Stats.Active != 0 || len(rule.Targets) != 1 || rule.Targets[0].Stats.Active != 0 {
				return false
			}
		}
		return true
	})
	conf.Rules[0].Name = "c"
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	for _, name := range []string{"renamed", "unchanged"} {
		test.Run(name, func(test *testing.T) {
			if err := app.Reload(); err != nil {
				test.Fatal(err)
			}
			snapshot := app.metrics.Snapshot()
			if len(snapshot.Rules) != 2 || snapshot.Rules[0].Name != "c" || snapshot.Rules[1].Name != "b" {
				test.Fatalf("unexpected rules after reload: %+v", snapshot.Rules)
			}
			renamed := snapshot.Rules[0]
			if renamed.Stats.Total != 0 || renamed.Stats.Up != 0 || renamed.Stats.Down != 0 || renamed.Stats.Dials != 0 || len(renamed.Targets) != 0 {
				test.Fatalf("renamed rule retained statistics: %+v", renamed)
			}
			retained, previous := snapshot.Rules[1], before.Rules[1]
			if retained.Stats.Total != previous.Stats.Total || retained.Stats.Up != previous.Stats.Up ||
				retained.Stats.Down != previous.Stats.Down || retained.Stats.Dials != previous.Stats.Dials ||
				len(retained.Targets) != 1 || retained.Targets[0].Stats.Total != previous.Targets[0].Stats.Total {
				test.Fatalf("unchanged rule lost statistics: before=%+v, after=%+v", previous, retained)
			}
		})
	}
}

func TestReloadPreservesGenerationOnInvalidConfig(test *testing.T) {
	conf := &config.Config{Rules: []config.Rule{{Name: "direct"}}}
	app := newTestApp(test, conf)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	before := app.Status()
	for _, contents := range []string{"web_ui: [", "rules:\n  - name: ''\n"} {
		if err := app.store.SaveRaw([]byte(contents)); err != nil {
			test.Fatal(err)
		}
		err := app.Reload()
		if err == nil {
			test.Fatal("invalid hand-edited config accepted")
		}
		after := app.Status()
		if !after.Running || after.Address != before.Address || after.Error != err.Error() || len(after.Rules) != 1 || after.Rules[0] != before.Rules[0] {
			test.Fatalf("invalid config replaced live generation: %+v", after)
		}
		if app.webErr != nil {
			test.Fatalf("load/validation error polluted webErr: %v", app.webErr)
		}
	}
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil || app.Status().Error != "" {
		test.Fatalf("valid reload did not clear load error: %v, %+v", err, app.Status())
	}
}

func TestReloadBindFailuresRetryIndependently(test *testing.T) {
	occupied := occupyPort(test)
	port := uint32(occupied.Addr().(*net.TCPAddr).Port)
	app := newTestApp(test, &config.Config{Rules: []config.Rule{
		{Name: "occupied", Listen: config.Listen{Port: port}},
		{Name: "direct"},
	}})
	started := time.Now()
	err := app.Reload()
	if err == nil || !strings.Contains(err.Error(), `rule "occupied": `) {
		test.Fatalf("reload error = %v", err)
	}
	if elapsed := time.Since(started); elapsed >= time.Second {
		test.Fatalf("local failure took %s", elapsed)
	}
	status := app.Status()
	if !status.Running || status.Error != "" || status.Rules[0].Running || status.Rules[0].Attempt < 1 || status.Rules[0].Error == "" || !status.Rules[1].Running {
		test.Fatalf("bind failure status: %+v", status)
	}
	if app.primaryAddress() != status.Rules[1].Address {
		test.Fatal("failed first rule masked a running local rule")
	}
	ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Attempt >= 2 })
	occupied.Close()
	status = ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Running })
	if status.Rules[0].Attempt != 0 || status.Rules[0].Error != "" || app.primaryAddress() != occupied.Addr().String() {
		test.Fatalf("retry did not recover: %+v", status)
	}
}

func TestReloadAlertsOnceOnBindFailure(test *testing.T) {
	if os.Getenv("JUMPWAY_TEST_OCCUPIED_EPISODE") != "" {
		occupied := occupyPort(test)
		app := newTestApp(test, &config.Config{Rules: []config.Rule{
			{Name: "occupied", Listen: config.Listen{Port: uint32(occupied.Addr().(*net.TCPAddr).Port)}},
		}})
		if err := app.Reload(); err == nil {
			test.Fatal("reload bound an occupied port")
		}
		ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Attempt >= 3 })
		occupied.Close()
		ttWaitStatus(test, app, func(status api.Status) bool { return status.Rules[0].Running })
		return
	}
	// The logger writes to the process's stderr, so the episode runs in a child test binary.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+test.Name()+"$", "-test.count=1", "-test.timeout=20s")
	command.WaitDelay = time.Second
	command.Env = append(os.Environ(), "JUMPWAY_TEST_OCCUPIED_EPISODE=1")
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		test.Fatalf("episode child: %v\n%s%s", err, stdout.String(), stderr.String())
	}
	var errorLines, warnLines, infoLines []string
	for _, line := range strings.Split(stderr.String(), "\n") {
		if !strings.Contains(line, " rule=occupied") {
			continue
		}
		switch {
		case strings.Contains(line, " level=ERROR "):
			errorLines = append(errorLines, line)
		case strings.Contains(line, " level=WARN "):
			warnLines = append(warnLines, line)
		case strings.Contains(line, " level=INFO "):
			infoLines = append(infoLines, line)
		}
	}
	if len(errorLines) != 1 || len(warnLines) < 2 || len(infoLines) != 1 {
		test.Fatalf("occupied rule logged %d ERROR, %d WARN and %d INFO lines, want 1 ERROR, >= 2 WARN and 1 INFO:\n%s", len(errorLines), len(warnLines), len(infoLines), stderr.String())
	}
	first := errorLines[0]
	start, end := strings.Index(first, " msg="), strings.Index(first, " err=")
	if start < 0 || end < start || !strings.Contains(first, " attempt=1 ") {
		test.Fatalf("first failure = %q, want msg, err and attempt=1", first)
	}
	msg := first[start:end]
	for _, line := range warnLines {
		if !strings.Contains(line, msg) || !strings.Contains(line, " err=") || !strings.Contains(line, " attempt=") ||
			strings.Contains(line, " attempt=1 ") || !strings.Contains(line, " backoff=") {
			test.Fatalf("retry = %q, want%s with err, attempt >= 2 and backoff", line, msg)
		}
	}
	if strings.Contains(infoLines[0], " attempt=") {
		test.Fatalf("recovery = %q, want a bound address", infoLines[0])
	}
}

func TestReloadReportsWebAndRuleErrors(test *testing.T) {
	webPort, rulePort := occupyPort(test), occupyPort(test)
	conf := &config.Config{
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

func TestReloadSharedDeadlineAndFirstEvent(test *testing.T) {
	bridger := &testListenBridger{listen: func(ctx context.Context, address string) (net.Listener, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	useTestListenBridger(test, "slow", bridger)
	var dropped atomic.Int32
	useTestListenBridger(test, "dropped", &testListenBridger{listen: func(ctx context.Context, address string) (net.Listener, error) {
		if dropped.Add(1) == 1 {
			return &droppedListener{}, nil
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}})
	occupied := occupyPort(test)
	app := newTestApp(test, &config.Config{Rules: []config.Rule{
		{Name: "slow-one", Listen: config.Listen{Way: []bridgeconfig.Node{{LB: []string{"slow://one"}}}}},
		{Name: "slow-two", Listen: config.Listen{Way: []bridgeconfig.Node{{LB: []string{"slow://two"}}}}},
		{Name: "occupied", Listen: config.Listen{Port: uint32(occupied.Addr().(*net.TCPAddr).Port)}},
		{Name: "dropped", Listen: config.Listen{Way: []bridgeconfig.Node{{LB: []string{"dropped://one"}}}}},
		{Name: "direct"},
	}})
	started := time.Now()
	err := app.Reload()
	elapsed := time.Since(started)
	if elapsed < 1900*time.Millisecond || elapsed > 2500*time.Millisecond {
		test.Fatalf("shared deadline took %s", elapsed)
	}
	if err == nil || !strings.HasPrefix(err.Error(), `rule "occupied": `) || strings.Contains(err.Error(), `rule "dropped"`) || strings.Contains(err.Error(), `rule "slow`) {
		test.Fatalf("first-attempt errors = %v", err)
	}
	status := app.Status()
	for _, rule := range status.Rules[:2] {
		if rule.Running || rule.Attempt != 0 || rule.Error != "" || !rule.Remote {
			test.Fatalf("unresolved rule: %+v", rule)
		}
	}
	if status.Rules[3].Running || status.Rules[3].Attempt != 1 || status.Rules[3].Error == "" || status.Rules[3].Address != "0.0.0.0:12345" || !status.Rules[4].Running {
		test.Fatalf("later events not reflected in status: %+v", status)
	}
	if err := app.store.Save(&config.Config{}); err != nil {
		test.Fatal(err)
	}
	started = time.Now()
	if err := app.Reload(); err != nil || time.Since(started) >= time.Second {
		test.Fatalf("canceling pending listens did not finish promptly: %v", err)
	}
}

func TestReloadWebUIMovePreservesResponse(test *testing.T) {
	app := newTestApp(test, &config.Config{Rules: []config.Rule{{Name: "direct"}}})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	oldAddress := app.Status().Address
	available := occupyPort(test)
	newAddress := config.Address{Host: "127.0.0.1", Port: uint32(available.Addr().(*net.TCPAddr).Port)}
	available.Close()
	transport := &http.Transport{DisableKeepAlives: true}
	test.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	body, err := json.Marshal(newAddress)
	if err != nil {
		test.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPut, "http://"+oldAddress+"/apis/configs/web-ui", strings.NewReader(string(body)))
	if err != nil {
		test.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		test.Fatal(err)
	}
	io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || app.Status().Address != newAddress.String() {
		test.Fatalf("move response/status: %s, %+v", response.Status, app.Status())
	}
	assertListenerClosed(test, oldAddress)
	response, err = client.Get(app.webURL() + "/apis/configs/status")
	if err != nil {
		test.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		test.Fatalf("new Web UI listener: %s", response.Status)
	}
}

// putWebUI moves the web UI to port through the web UI at address, returning the answer's status and body.
func putWebUI(test *testing.T, client *http.Client, address string, port int) (int, string) {
	test.Helper()
	request, err := http.NewRequest(http.MethodPut, "http://"+address+"/apis/configs/web-ui", strings.NewReader(fmt.Sprintf(`{"host":"127.0.0.1","port":%d}`, port)))
	if err != nil {
		test.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		test.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(body)
}

// statusAt asks the web UI at address for the status.
func statusAt(test *testing.T, client *http.Client, address string) api.Status {
	test.Helper()
	response, err := client.Get("http://" + address + "/apis/configs/status")
	if err != nil {
		test.Fatal(err)
	}
	defer response.Body.Close()
	var status api.Status
	if err := json.NewDecoder(response.Body).Decode(&status); err != nil {
		test.Fatal(err)
	}
	return status
}

// TestWebUIMovedToABusyPortStaysWhereItWas checks that a web UI moved to a port in use keeps listening where it was
// until it can listen there, so that the user who moved it can read why it did not and move it back, and that once
// it listens there, or is moved back, only one listener is left.
func TestWebUIMovedToABusyPortStaysWhereItWas(test *testing.T) {
	ttFastRetries(test)
	transport := &http.Transport{DisableKeepAlives: true}
	test.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}

	for _, then := range []string{"the port is freed", "it is moved back"} {
		test.Run(then, func(test *testing.T) {
			app := newTestApp(test, &config.Config{Rules: []config.Rule{{Name: "direct"}}})
			if err := app.Reload(); err != nil {
				test.Fatal(err)
			}
			oldAddress := app.Status().Address
			oldPort := app.webPort(test)
			busy := occupyPort(test)
			busyPort := busy.Addr().(*net.TCPAddr).Port
			code, body := putWebUI(test, client, oldAddress, busyPort)
			if code != http.StatusBadRequest || !strings.Contains(body, "saved, but web_ui: ") {
				test.Fatalf("move to a busy port = %d %s, want the failure to listen", code, body)
			}
			status := statusAt(test, client, oldAddress)
			if status.Running || !strings.Contains(status.Error, "listen") || status.Address != busy.Addr().String() {
				test.Fatalf("status at the old address = %+v, want the failure to listen on %s", status, busy.Addr())
			}
			// The tray opens the web UI where it still serves, not the program on the busy port.
			if url := app.WebURL(); url != "http://"+oldAddress {
				test.Fatalf("WebURL = %s, want http://%s", url, oldAddress)
			}

			if then == "the port is freed" {
				busy.Close()
				ttWaitStatus(test, app, func(status api.Status) bool { return status.Running && status.Address == busy.Addr().String() })
				if url := app.WebURL(); url != "http://"+busy.Addr().String() {
					test.Fatalf("WebURL = %s, want the address it moved to", url)
				}
			} else {
				code, body = putWebUI(test, client, oldAddress, oldPort)
				if code != http.StatusOK {
					test.Fatalf("move back = %d %s", code, body)
				}
				if status := statusAt(test, client, oldAddress); !status.Running || status.Address != oldAddress || status.Error != "" {
					test.Fatalf("status after the move back = %+v, want it running at %s", status, oldAddress)
				}
				busy.Close()
				time.Sleep(100 * time.Millisecond)
				oldAddress = busy.Addr().String()
			}
			// The listener the web UI does not use is closed.
			assertListenerClosed(test, oldAddress)
		})
	}
}

func TestStopCancelsMetrics(test *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := &Engine{metrics: metrics.NewRegistry(), metricsCancel: cancel}
	done := make(chan struct{})
	go func() {
		app.metrics.Run(ctx)
		close(done)
	}()
	app.stop()
	select {
	case <-done:
	case <-time.After(time.Second):
		test.Fatal("metrics ticker did not stop")
	}
}

func TestPrimaryAddressFallback(test *testing.T) {
	app := &Engine{rules: []*Rule{
		{Name: "remote", ListenAddress: "0.0.0.0:10000", Address: "0.0.0.0:10000", Remote: true, HTTP: true, Running: true},
		{Name: "forward", ListenAddress: "0.0.0.0:10002", Address: "127.0.0.1:20002", Target: "127.0.0.1:5432", Running: true},
		{Name: "virtual", ListenAddress: "virtual://x", Address: "virtual://x", Virtual: true, HTTP: true, Running: true},
		{Name: "socks", ListenAddress: "0.0.0.0:10003", Address: "127.0.0.1:20003", Running: true},
		{Name: "local", ListenAddress: "0.0.0.0:10001", Address: "127.0.0.1:20001", HTTP: true},
	}}
	if address := app.primaryAddress(); address != "127.0.0.1:10001" {
		test.Fatalf("fallback address = %q", address)
	}
	app.rules[4].Running = true
	if address := app.primaryAddress(); address != "127.0.0.1:20001" {
		test.Fatalf("running proxy address = %q", address)
	}
	app.rules = app.rules[:4]
	if address := app.primaryAddress(); address != "" {
		test.Fatalf("remote, forward or non-HTTP address used as local proxy: %q", address)
	}
	app.rules[1].Running = false
	if address := app.primaryAddress(); address != "" {
		test.Fatalf("remote or forward address used as local fallback: %q", address)
	}
	app.updateStatus()
}

// Changing the udp options restarts the proxy rules, whose SOCKS5 listeners follow them, and leaves the forward rules.
func TestEnabledRulesFoldUDPIntoProxyRules(test *testing.T) {
	rules := []config.Rule{
		{Name: "proxy"},
		{Name: "forward", Forward: config.Forward{Host: "127.0.0.1", Port: 5432}},
	}
	_, before := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "", "", "")
	_, after := enabledRules(rules, nil, config.UDP{Mode: config.UDPModeDirect}, config.DNS{}, config.IP{}, "", "", "")
	if before["proxy"] == after["proxy"] || before["forward"] != after["forward"] {
		test.Fatalf("fingerprints %q then %q, want only the proxy rule's changed", before, after)
	}
}

func TestEnabledRulesRestartTheCaptureWithTheWayOfTheDNSRule(test *testing.T) {
	rules := []config.Rule{{Name: "alpha"}, {Name: "beta"}}
	dns := defaultOf(config.DNSGroup{Rule: "beta"})
	_, before := enabledRules(rules, nil, config.UDP{}, dns, config.IP{}, "alpha", config.CaptureTUN, "")
	rules[1].Forward.Way = []bridgeconfig.Node{{LB: []string{"socks5://192.0.2.1:1080"}}}
	_, after := enabledRules(rules, nil, config.UDP{}, dns, config.IP{}, "alpha", config.CaptureTUN, "")
	if before["alpha"] == after["alpha"] {
		test.Fatal("the rule carrying the TUN kept its fingerprint when the way of dns.rule changed, want it restarted")
	}
	_, other := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "alpha", config.CaptureTUN, "")
	rules[1].Forward.Way = nil
	_, unchanged := enabledRules(rules, nil, config.UDP{}, config.DNS{}, config.IP{}, "alpha", config.CaptureTUN, "")
	if other["alpha"] != unchanged["alpha"] {
		test.Fatal("the rule carrying the TUN changed its fingerprint with the way of a rule DNS does not use")
	}
}
