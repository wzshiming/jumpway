package engine

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/wzshiming/bridge"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/tunproxy"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/permuteproxy"
	"github.com/wzshiming/tun"
	wgtun "golang.zx2c4.com/wireguard/tun"
)

// ttTUNAddresses and ttTUNMTU are what every TUN entry is opened with.
var ttTUNAddresses = []netip.Prefix{netip.MustParsePrefix("198.18.0.1/30"), netip.MustParsePrefix("fd00:6a77:7761::1/64")}

const ttTUNMTU = 9000

// ttTUNName is the interface name every TUN entry is opened with.
func ttTUNName() string {
	if runtime.GOOS == "windows" {
		return "JumpWay"
	}
	return "jumpway"
}

// ttCountDirectUDP counts the sockets newDirectUDP's listen configs open for the rest of test.
func ttCountDirectUDP(test *testing.T) func() int {
	var count atomic.Int32
	previous := newDirectUDP
	test.Cleanup(func() { newDirectUDP = previous })
	newDirectUDP = func(routes func() netset.Prefixes) netflow.PacketListener {
		inner := previous(routes)
		return ttListenPacket(func(ctx context.Context, network, address string) (net.PacketConn, error) {
			count.Add(1)
			return inner.ListenPacket(ctx, network, address)
		})
	}
	return func() int { return int(count.Load()) }
}

// ttSelectTUNOptions starts an app of conf, selects alpha's TUN and returns the options serveTUN served it with.
func ttSelectTUNOptions(test *testing.T, conf *config.Config) (*Engine, tunproxy.Options) {
	test.Helper()
	served := make(chan tunproxy.Options, 1)
	app, _ := ttNewTUNApp(test, conf, &ttTUNOpener{})
	// Records the stack conf asks for, before ttNewTUNApp serves the fake device with gVisor.
	previous := serveTUNDevice
	test.Cleanup(func() { serveTUNDevice = previous })
	serveTUNDevice = func(ctx context.Context, opts tunproxy.Options) error {
		select {
		case served <- opts:
		default:
		}
		return previous(ctx, opts)
	}
	ttStart(test, app)
	app.selectTUN("alpha")
	var opts tunproxy.Options
	select {
	case opts = <-served:
	case <-time.After(ttWait):
		test.Fatal("no TUN served")
	}
	return app, opts
}

// ttLocalRecorder records the network of each listen and dial before passing it to Network.
type ttLocalRecorder struct {
	permuteproxy.Network
	calls []string
}

func (recorder *ttLocalRecorder) Listen(ctx context.Context, network, address string) (net.Listener, error) {
	recorder.calls = append(recorder.calls, "listen "+network)
	return recorder.Network.Listen(ctx, network, address)
}

func (recorder *ttLocalRecorder) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	recorder.calls = append(recorder.calls, "dial "+network)
	return recorder.Network.DialContext(ctx, network, address)
}

// ttTUNDevice is a TUN without traffic: Read blocks until Close, Write drops every packet.
type ttTUNDevice struct {
	name   string
	events chan wgtun.Event
	done   chan struct{}
	once   sync.Once
}

func (device *ttTUNDevice) File() *os.File                               { return nil }
func (device *ttTUNDevice) Write(bufs [][]byte, offset int) (int, error) { return len(bufs), nil }
func (device *ttTUNDevice) MTU() (int, error)                            { return 1500, nil }
func (device *ttTUNDevice) Name() (string, error)                        { return device.name, nil }
func (device *ttTUNDevice) Events() <-chan wgtun.Event                   { return device.events }
func (device *ttTUNDevice) BatchSize() int                               { return 1 }

func (device *ttTUNDevice) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	<-device.done
	return 0, os.ErrClosed
}

func (device *ttTUNDevice) Close() error {
	device.once.Do(func() {
		close(device.done)
		close(device.events)
	})
	return nil
}

func (device *ttTUNDevice) isClosed() bool {
	select {
	case <-device.done:
		return true
	default:
		return false
	}
}

// ttTUNOpener is a fake App.openTUN recording its calls: it fails with err, or opens a ttTUNDevice named utun9.
type ttTUNOpener struct {
	err error
	// failures, unless 0, is how many opens fail with err before they succeed.
	failures int32
	calls    atomic.Int32
	mu       sync.Mutex
	requests []tun.Config
	devices  []*ttTUNDevice
}

func (opener *ttTUNOpener) open(ctx context.Context, cfg tun.Config) (*tun.Device, error) {
	opener.mu.Lock()
	opener.requests = append(opener.requests, cfg)
	opener.mu.Unlock()
	calls := opener.calls.Add(1)
	if opener.err != nil && (opener.failures == 0 || calls <= opener.failures) {
		return nil, opener.err
	}
	device := &ttTUNDevice{name: "utun9", events: make(chan wgtun.Event), done: make(chan struct{})}
	opener.mu.Lock()
	opener.devices = append(opener.devices, device)
	opener.mu.Unlock()
	return &tun.Device{Device: device, Interface: "utun9"}, nil
}

func (opener *ttTUNOpener) device(index int) *ttTUNDevice {
	opener.mu.Lock()
	defer opener.mu.Unlock()
	return opener.devices[index]
}

// request is the Config of the open call at index.
func (opener *ttTUNOpener) request(index int) tun.Config {
	opener.mu.Lock()
	defer opener.mu.Unlock()
	return opener.requests[index]
}

// ttBypassRecorder stands in for bypass.NewDialer, recording each capture set and every address its dialers connect to.
type ttBypassRecorder struct {
	mu       sync.Mutex
	captures [][]netip.Prefix
	dialed   []string
}

// newDialer records the routes as they are when the dialer is made.
func (recorder *ttBypassRecorder) newDialer(routes func() netset.Prefixes) bridge.Dialer {
	recorder.mu.Lock()
	recorder.captures = append(recorder.captures, routes().Prefixes())
	recorder.mu.Unlock()
	return &net.Dialer{Control: func(network, address string, _ syscall.RawConn) error {
		recorder.mu.Lock()
		recorder.dialed = append(recorder.dialed, address)
		recorder.mu.Unlock()
		return nil
	}}
}

func (recorder *ttBypassRecorder) recorded() ([][]netip.Prefix, []string) {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	return slices.Clone(recorder.captures), slices.Clone(recorder.dialed)
}

// ttNewTUNApp is newTestApp with opener as its TUN and a ttBypassRecorder as newBypassDialer,
// so no test opens a real TUN or binds to an interface. Its devices are served with the gVisor stack whatever the
// config's: the mixed stack hands TCP to the system's stack through the device's address, which a fake device has none
// of. The e2e tests serve a real TUN with each stack.
func ttNewTUNApp(test *testing.T, conf *config.Config, opener *ttTUNOpener) (*Engine, *ttBypassRecorder) {
	test.Helper()
	ttForceTUNSupported(test)
	previousServe := serveTUNDevice
	test.Cleanup(func() { serveTUNDevice = previousServe })
	serveTUNDevice = func(ctx context.Context, opts tunproxy.Options) error {
		opts.Stack = tun.StackGVisor
		return previousServe(ctx, opts)
	}
	recorder := &ttBypassRecorder{}
	previousDialer := newBypassDialer
	newBypassDialer = recorder.newDialer
	// Registered before newTestApp's cleanup, so it runs once the app has stopped.
	test.Cleanup(func() { newBypassDialer = previousDialer })
	app := newTestApp(test, conf)
	app.openTUN = opener.open
	return app, recorder
}

// ttRoutes returns the fixed routes prefixes, as the routes of a TUN.
func ttRoutes(prefixes []netip.Prefix) func() netset.Prefixes {
	routes := netset.PrefixesOf(prefixes...)
	return func() netset.Prefixes { return routes }
}

// ttForceTUNSupported makes the TUN entry supported for the rest of test, even where this platform cannot open a TUN.
func ttForceTUNSupported(test *testing.T) {
	previous := tunSupported
	tunSupported = true
	test.Cleanup(func() { tunSupported = previous })
}

// ttTUNRule is the http proxy rule name on 127.0.0.1:port.
func ttTUNRule(name string, port uint32) config.Rule {
	return config.Rule{Name: name, Listen: config.Listen{Host: "127.0.0.1", Port: port, Protocols: []config.Protocol{{Type: config.ProtocolHTTP}}}}
}

// ttStart reloads app and waits for every rule to run.
func ttStart(test *testing.T, app *Engine) api.Status {
	test.Helper()
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	status := ttWaitStatus(test, app, func(status api.Status) bool {
		for _, rule := range status.Rules {
			if !rule.Running {
				return false
			}
		}
		return len(status.Rules) != 0
	})
	return status
}

func ttSelectedTUN(app *Engine) string {
	app.mu.Lock()
	defer app.mu.Unlock()
	return app.tunRule
}

// ttAssertTUNChoices fails unless exactly the named rules can carry the TUN entry, as a tray offers them, with only selected
// selected, or none when selected is empty.
func ttAssertTUNChoices(test *testing.T, app *Engine, selected string, names ...string) {
	test.Helper()
	snapshot := app.Snapshot()
	ttAssertCaptureChoices(test, "TUN", snapshot, snapshot.TUNRule, selected, names)
}

// ttAssertCaptureChoices fails unless the rules of snapshot that can carry a capture entry are names, and the entry's
// rule among them, current, is selected.
func ttAssertCaptureChoices(test *testing.T, label string, snapshot Snapshot, current, selected string, names []string) {
	test.Helper()
	var capable []string
	for _, rule := range snapshot.Rules {
		if rule.TUNCapable() {
			capable = append(capable, rule.Name)
		}
	}
	if got := slices.Sorted(slices.Values(capable)); !slices.Equal(got, slices.Sorted(slices.Values(names))) {
		test.Fatalf("%s rules = %v, want %v", label, got, names)
	}
	if !slices.Contains(capable, current) {
		current = ""
	}
	if current != selected {
		test.Fatalf("%s selection = %q, want %q", label, current, selected)
	}
}

// ttRefused reports whether nothing accepts TCP connections at address.
func ttRefused(address string) bool {
	connection, err := net.DialTimeout("tcp", address, 100*time.Millisecond)
	if err == nil {
		connection.Close()
	}
	return err != nil
}

// ttFreePort returns a loopback port nothing listens on, and its address.
func ttFreePort(test *testing.T) (uint32, string) {
	test.Helper()
	listener := occupyPort(test)
	if err := listener.Close(); err != nil {
		test.Fatal(err)
	}
	return uint32(listener.Addr().(*net.TCPAddr).Port), listener.Addr().String()
}

// ttAssertRefused fails when something accepts TCP connections at address.
func ttAssertRefused(test *testing.T, address string) {
	test.Helper()
	connection, err := net.DialTimeout("tcp", address, ttWait)
	if err == nil {
		connection.Close()
		test.Fatalf("%s accepted a connection, want it refused", address)
	}
}

func ttWaitStatus(test *testing.T, app *Engine, ready func(api.Status) bool) api.Status {
	test.Helper()
	deadline := time.Now().Add(ttWait)
	for {
		status := app.Status()
		if ready(status) {
			return status
		}
		if time.Now().After(deadline) {
			test.Fatalf("status did not converge: %+v", status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func ttWaitUntil(test *testing.T, what string, ready func() bool) {
	test.Helper()
	deadline := time.Now().Add(ttWait)
	for !ready() {
		if time.Now().After(deadline) {
			test.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// ttTUNRoutes is what JumpWay routes by default for addresses, tun's default routes less the wide reserved blocks and the wide networks of bypass, see ttWide.
func ttTUNRoutes(addresses []netip.Prefix, bypass ...string) []netip.Prefix {
	prefixes := rule.ReservedPrefixes()
	for _, network := range bypass {
		prefixes = append(prefixes, netip.MustParsePrefix(network))
	}
	return tun.DefaultRoutes(addresses).Difference(ttWide(prefixes...)).Prefixes()
}

// ttWide are the prefixes a rule that lets all their traffic through keeps from the routes of the TUN, those of at most
// 16 bits of IPv4 and 48 of IPv6: a narrower one stays routed, and the rules let its flows through off the TUN.
func ttWide(prefixes ...netip.Prefix) netset.Prefixes {
	return netset.PrefixesOf(slices.DeleteFunc(slices.Clone(prefixes), func(prefix netip.Prefix) bool {
		return prefix.Addr().Is4() && prefix.Bits() > 16 || prefix.Addr().Is6() && prefix.Bits() > 48
	})...)
}

// ttConnectRecorder is a loopback HTTP proxy that records the target of each CONNECT and answers it with an empty tunnel.
type ttConnectProxy struct {
	addr string
	mu   sync.Mutex
	seen []string
}

func ttConnectRecorder(test *testing.T) *ttConnectProxy {
	test.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { listener.Close() })
	proxy := &ttConnectProxy{addr: listener.Addr().String()}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				request, err := http.ReadRequest(bufio.NewReader(conn))
				if err != nil {
					return
				}
				proxy.mu.Lock()
				proxy.seen = append(proxy.seen, request.Host)
				proxy.mu.Unlock()
				io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
			}()
		}
	}()
	return proxy
}

func (proxy *ttConnectProxy) targets() []string {
	proxy.mu.Lock()
	defer proxy.mu.Unlock()
	return slices.Clone(proxy.seen)
}
