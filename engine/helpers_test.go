package engine

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/app/web"
	"github.com/wzshiming/jumpway/app/web/services/authorization"
	"github.com/wzshiming/jumpway/app/web/services/configs"
	"github.com/wzshiming/jumpway/app/web/services/diagnostics"
	"github.com/wzshiming/jumpway/app/web/services/geo"
	"github.com/wzshiming/jumpway/app/web/services/processes"
	"github.com/wzshiming/jumpway/app/web/services/stats"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/geoip"
	"github.com/wzshiming/jumpway/lists"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/permuteproxy"
	_ "github.com/wzshiming/permuteproxy/protocols/socks5"
	"github.com/wzshiming/socks4"
	"github.com/wzshiming/socks5"
)

// requestThrough fetches target through proxyURL; a refused proxy yields an error that is never a timeout.
func requestThrough(test *testing.T, proxyURL *url.URL, target string) (int, error) {
	test.Helper()
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		connection, err := (&net.Dialer{}).DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		return connection, connection.SetDeadline(time.Now().Add(2 * time.Second))
	}
	transport := &http.Transport{Proxy: http.ProxyURL(proxyURL), DialContext: dial, DisableKeepAlives: true}
	switch proxyURL.Scheme {
	case "socks5":
		proxy, err := socks5.NewDialer(proxyURL.String())
		if err != nil {
			test.Fatal(err)
		}
		proxy.ProxyDial = dial
		transport.Proxy, transport.DialContext = nil, proxy.DialContext
	case "socks4":
		proxy, err := socks4.NewDialer(proxyURL.String())
		if err != nil {
			test.Fatal(err)
		}
		proxy.ProxyDial = dial
		transport.Proxy, transport.DialContext = nil, proxy.DialContext
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	response, err := client.Get(target)
	if err != nil {
		var networkError net.Error
		if errors.As(err, &networkError) && networkError.Timeout() {
			test.Fatalf("request through %s timed out instead of being refused: %v", proxyURL.Redacted(), err)
		}
		return 0, err
	}
	io.Copy(io.Discard, response.Body)
	response.Body.Close()
	return response.StatusCode, nil
}

func newTestApp(test *testing.T, conf *config.Config) *Engine {
	test.Helper()
	store := config.NewStore(test.TempDir())
	if err := store.Save(conf); err != nil {
		test.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	app := &Engine{store: store, actions: make(chan func()), metrics: metrics.NewRegistry(), geo: geoip.NewResolver(), geoDownload: newDownloadTransport(), lists: lists.New(nil, nil), metricsCancel: cancel}
	app.lists.Via(app.listTransport)
	go app.metrics.Run(ctx)
	app.web = web.NewHandler(configs.NewConfigsService(store, app), stats.NewStatsService(app.metrics), processes.NewProcessesService(app.metrics), geo.NewGeoService(app.geo), authorization.NewPrivilegedService(store, authorization.System), diagnostics.NewDiagnosticsService(app), metrics.NewHandler(app.metrics))
	// The worker ends with the test, but app.actions stays open, as the engine never closes it: a retry whose timer
	// fired just before stop still hands its action over, which then waits for no worker instead of racing a close.
	done := make(chan struct{})
	go func() {
		for {
			select {
			case action := <-app.actions:
				action()
			case <-done:
				return
			}
		}
	}()
	test.Cleanup(func() {
		app.stop()
		app.wg.Wait()
		close(done)
	})
	return app
}

// webPort is the port the web UI is bound to.
func (e *Engine) webPort(test *testing.T) int {
	test.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.webListener == nil {
		test.Fatal("the web UI does not listen")
	}
	return e.webListener.Addr().(*net.TCPAddr).Port
}

func occupyPort(test *testing.T) net.Listener {
	test.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { listener.Close() })
	return listener
}

// ttHTTPTarget serves "target" over HTTP until the test ends.
func ttHTTPTarget(test *testing.T) *httptest.Server {
	target := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		io.WriteString(writer, "target")
	}))
	test.Cleanup(target.Close)
	return target
}

func startEchoServer(test *testing.T) net.Listener {
	test.Helper()
	listener := occupyPort(test)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		defer connection.Close()
		io.Copy(connection, connection)
	}()
	return listener
}

func startMultiEchoServer(test *testing.T) net.Listener {
	test.Helper()
	listener := occupyPort(test)
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer connection.Close()
				io.Copy(connection, connection)
			}()
		}
	}()
	return listener
}

func assertTunnelEcho(test *testing.T, connection net.Conn, reader io.Reader, payload string) {
	test.Helper()
	if err := connection.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		test.Fatal(err)
	}
	if _, err := io.WriteString(connection, payload); err != nil {
		test.Fatalf("write %q: %v", payload, err)
	}
	reply := make([]byte, len(payload))
	if _, err := io.ReadFull(reader, reply); err != nil {
		test.Fatalf("read %q: %v", payload, err)
	}
	if string(reply) != payload {
		test.Fatalf("echo = %q, want %q", reply, payload)
	}
}

func assertTunnelClosed(test *testing.T, connection net.Conn) {
	test.Helper()
	if err := connection.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		test.Fatal(err)
	}
	size, err := connection.Read(make([]byte, 1))
	if size != 0 || err == nil {
		test.Fatalf("Read after reload = (%d, %v), want EOF or reset", size, err)
	}
	var networkError net.Error
	if errors.As(err, &networkError) && networkError.Timeout() {
		test.Fatalf("reload did not close the tunnel: %v", err)
	}
}

func assertListenerClosed(test *testing.T, address string) {
	test.Helper()
	connection, err := net.DialTimeout("tcp", address, 100*time.Millisecond)
	if err == nil {
		connection.Close()
		test.Errorf("stale listener at %s", address)
	}
}

func waitForSnapshot(test *testing.T, app *Engine, ready func(metrics.Snapshot) bool) metrics.Snapshot {
	test.Helper()
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		snapshot := app.metrics.Snapshot()
		if ready(snapshot) {
			return snapshot
		}
		select {
		case <-deadline.C:
			test.Fatalf("statistics did not converge: %+v", snapshot)
		case <-ticker.C:
		}
	}
}

// testListenBridgers serve the hops of the fake schemes slow, dropped and retry, each set by the test using it.
var testListenBridgers sync.Map

func init() {
	for _, scheme := range []string{"slow", "dropped", "retry"} {
		permuteproxy.RegisterNetwork(scheme, permuteproxy.NetworkSpec{
			Plane:       permuteproxy.Stream,
			AddressKind: permuteproxy.AddressHost,
			NewClient: func(previous permuteproxy.Network, _ string) (permuteproxy.Network, error) {
				bridger, ok := testListenBridgers.Load(scheme)
				if !ok {
					return nil, errors.New("no " + scheme + " hop in this test")
				}
				return bridger.(*testListenBridger).client(previous), nil
			},
		})
	}
}

// useTestListenBridger serves the hops of scheme with bridger until the test ends.
func useTestListenBridger(test *testing.T, scheme string, bridger *testListenBridger) {
	testListenBridgers.Store(scheme, bridger)
	test.Cleanup(func() { testListenBridgers.Delete(scheme) })
}

// testListenBridger builds hops that dial through the previous hop and listen with listen.
type testListenBridger struct {
	listen func(context.Context, string) (net.Listener, error)
	builds atomic.Int32
}

func (bridger *testListenBridger) client(previous permuteproxy.Network) permuteproxy.Network {
	bridger.builds.Add(1)
	return permuteproxy.NetworkFuncs{
		DialContextFunc: previous.DialContext,
		ListenFunc: func(ctx context.Context, _, address string) (net.Listener, error) {
			return bridger.listen(ctx, address)
		},
	}
}

type droppedListener struct{}

func (*droppedListener) Accept() (net.Conn, error) {
	return nil, errors.New("listener dropped")
}

func (*droppedListener) Close() error {
	return nil
}

func (*droppedListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4zero, Port: 12345}
}

// primaryAddress is the address of the first running local HTTP proxy rule, or else the dialable listen address of
// the first one.
func (e *Engine) primaryAddress() string {
	var fallback string
	for _, rule := range e.Snapshot().Rules {
		if !rule.LocalProxy() {
			continue
		}
		if rule.Running {
			return rule.Address
		}
		if fallback == "" {
			fallback = formatAddress(rule.ListenAddress)
		}
	}
	return fallback
}

// ruleAddress is the address of the named rule when it is a local HTTP proxy, else empty.
func (e *Engine) ruleAddress(name string) string {
	return e.Snapshot().LocalProxyAddress(name)
}

// enabledRules is ruleInputs.enabled with the inputs as separate arguments.
func enabledRules(rules []config.Rule, noProxy []string, udp config.UDP, dns config.DNS, ip config.IP, captureRule, captureMode, captureSettings string) ([]config.Rule, map[string]string) {
	return ruleInputs{
		rules:           rules,
		noProxy:         noProxy,
		udp:             udp,
		captures:        ttCaptureEntries(&config.Config{Rules: rules, DNS: dns}, captureMode),
		ip:              ip,
		captureRule:     captureRule,
		captureMode:     captureMode,
		captureSettings: captureSettings,
	}.enabled()
}

// ttCaptureEntries are the entries of the transparent proxy of conf that capture with mode, "tun", "tproxy" or
// "tun+tproxy", with the DNS each answers by.
func ttCaptureEntries(conf *config.Config, mode string) []captureEntry {
	var entries []captureEntry
	for _, kind := range []captureKind{tproxyKind, tunKind} {
		if !strings.Contains(mode, kind.mode) {
			continue
		}
		entry := captureEntry{kind: kind, dns: conf.CaptureDNS(kind.mode)}
		if rule, ok := conf.DNSRule(kind.mode); ok {
			entry.dnsRule = &rule
		}
		entries = append(entries, entry)
	}
	return entries
}
