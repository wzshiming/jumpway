package engine

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/metrics"
)

func dialVirtual(test *testing.T, network *virtualNetwork, name string) <-chan error {
	test.Helper()
	result := make(chan error, 1)
	go func() {
		conn, err := network.Dial(context.Background(), name)
		if err == nil {
			_ = conn.Close()
		}
		result <- err
	}()
	return result
}

func waitErr(test *testing.T, result <-chan error, what string) error {
	test.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(2 * time.Second):
		test.Fatalf("%s did not return", what)
		return nil
	}
}

func TestVirtualNetworkRoundTrip(test *testing.T) {
	var network virtualNetwork
	listener, err := network.Listen("x")
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	if addr := listener.Addr(); addr.Network() != "virtual" || addr.String() != "virtual://x" {
		test.Fatalf("listener addr = %s %q", addr.Network(), addr)
	}
	type dialed struct {
		conn net.Conn
		err  error
	}
	dials := make(chan dialed, 1)
	go func() {
		conn, err := network.Dial(context.Background(), "x")
		dials <- dialed{conn, err}
	}()
	server, err := listener.Accept()
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = server.Close() }()
	var client net.Conn
	select {
	case result := <-dials:
		if result.err != nil {
			test.Fatal(result.err)
		}
		client = result.conn
	case <-time.After(2 * time.Second):
		test.Fatal("dial did not return")
	}
	defer func() { _ = client.Close() }()
	for _, conn := range []net.Conn{client, server} {
		if conn.LocalAddr().String() != "virtual://x" || conn.RemoteAddr().String() != "virtual://x" || conn.RemoteAddr().Network() != "virtual" {
			test.Fatalf("conn addrs = %v %v", conn.LocalAddr(), conn.RemoteAddr())
		}
		if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
			test.Fatal(err)
		}
	}
	for _, direction := range []struct {
		from, to net.Conn
		payload  string
	}{{client, server, "ping"}, {server, client, "pong"}} {
		go io.WriteString(direction.from, direction.payload)
		reply := make([]byte, len(direction.payload))
		if _, err := io.ReadFull(direction.to, reply); err != nil {
			test.Fatal(err)
		}
		if string(reply) != direction.payload {
			test.Fatalf("payload = %q, want %q", reply, direction.payload)
		}
	}
	if err := listener.Close(); err != nil {
		test.Fatal(err)
	}
	go io.WriteString(client, "after close")
	reply := make([]byte, len("after close"))
	if _, err := io.ReadFull(server, reply); err != nil {
		test.Fatalf("established pair broken by listener close: %v", err)
	}
}

func TestVirtualNetworkMissingListener(test *testing.T) {
	var network virtualNetwork
	if _, err := network.Dial(context.Background(), "missing"); err == nil || !strings.Contains(err.Error(), "missing") {
		test.Fatalf("Dial(missing) = %v, want an error naming the channel", err)
	}
}

func TestVirtualNetworkDuplicateListener(test *testing.T) {
	var network virtualNetwork
	first, err := network.Listen("x")
	if err != nil {
		test.Fatal(err)
	}
	if _, err := network.Listen("x"); err == nil {
		test.Fatal("second Listen(x) succeeded")
	}
	if err := first.Close(); err != nil {
		test.Fatal(err)
	}
	if err := first.Close(); err != nil {
		test.Fatalf("second Close = %v", err)
	}
	second, err := network.Listen("x")
	if err != nil {
		test.Fatalf("Listen(x) after Close = %v", err)
	}
	defer func() { _ = second.Close() }()
	if err := first.Close(); err != nil {
		test.Fatal(err)
	}
	accepts := make(chan error, 1)
	go func() {
		conn, err := second.Accept()
		if err == nil {
			_ = conn.Close()
		}
		accepts <- err
	}()
	if err := waitErr(test, dialVirtual(test, &network, "x"), "dial"); err != nil {
		test.Fatalf("dial after re-listen = %v", err)
	}
	if err := waitErr(test, accepts, "Accept"); err != nil {
		test.Fatalf("Accept after stale Close = %v", err)
	}
}

func TestVirtualNetworkCloseReleasesPending(test *testing.T) {
	var network virtualNetwork
	listener, err := network.Listen("x")
	if err != nil {
		test.Fatal(err)
	}
	accepts := make(chan error, 1)
	go func() {
		_, err := listener.Accept()
		accepts <- err
	}()
	if err := listener.Close(); err != nil {
		test.Fatal(err)
	}
	if err := waitErr(test, accepts, "Accept"); !errors.Is(err, net.ErrClosed) {
		test.Fatalf("Accept after Close = %v, want net.ErrClosed", err)
	}
	listener, err = network.Listen("x")
	if err != nil {
		test.Fatal(err)
	}
	pending := dialVirtual(test, &network, "x")
	select {
	case err := <-pending:
		test.Fatalf("dial returned %v before Accept", err)
	case <-time.After(50 * time.Millisecond):
	}
	if err := listener.Close(); err != nil {
		test.Fatal(err)
	}
	if err := waitErr(test, pending, "pending dial"); err == nil {
		test.Fatal("pending dial succeeded after the listener closed")
	}
	if _, err := network.Dial(context.Background(), "x"); err == nil {
		test.Fatal("Dial(x) succeeded after Close")
	}
}

func TestVirtualNetworkDialCanceled(test *testing.T) {
	var network virtualNetwork
	listener, err := network.Listen("x")
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		_, err := network.Dial(ctx, "x")
		result <- err
	}()
	cancel()
	if err := waitErr(test, result, "canceled dial"); !errors.Is(err, context.Canceled) {
		test.Fatalf("canceled Dial = %v, want context.Canceled", err)
	}
}

func TestVirtualNetworkIsolation(test *testing.T) {
	var first, second virtualNetwork
	listener, err := first.Listen("x")
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	if _, err := second.Dial(context.Background(), "x"); err == nil {
		test.Fatal("Dial crossed networks")
	}
	other, err := second.Listen("x")
	if err != nil {
		test.Fatalf("same name on another network = %v", err)
	}
	_ = other.Close()
}

func TestVirtualNetworkPreCanceledDial(test *testing.T) {
	var network virtualNetwork
	listener, err := network.Listen("x")
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	handoff := make(chan net.Conn, 1)
	listener.(*virtualListener).conns = handoff
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for attempt := range 64 {
		conn, err := network.Dial(ctx, "x")
		if conn != nil {
			_ = conn.Close()
		}
		select {
		case accepted := <-handoff:
			_ = accepted.Close()
			test.Fatalf("attempt %d: pre-canceled dial delivered a connection", attempt)
		default:
		}
		if !errors.Is(err, context.Canceled) {
			test.Fatalf("attempt %d: Dial = %v, want context.Canceled", attempt, err)
		}
	}
}

func TestReloadVirtualEndpoints(test *testing.T) {
	target := startMultiEchoServer(test)
	conf := &config.Config{Rules: []config.Rule{
		{Name: "entry", Listen: config.Listen{Host: "127.0.0.1"}, Forward: config.Forward{Virtual: "x"}},
		{Name: "exit", Listen: config.Listen{Virtual: "x"}, Forward: config.Forward{Host: "127.0.0.1", Port: uint32(target.Addr().(*net.TCPAddr).Port)}},
	}}
	app := newTestApp(test, conf)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	status := app.Status()
	if len(status.Rules) != 2 || !status.Rules[0].Running || !status.Rules[1].Running || status.Rules[1].Remote {
		test.Fatalf("unexpected status: %+v", status)
	}
	if status.Rules[0].Target != "virtual://x" || status.Rules[1].Address != "virtual://x" || status.Rules[1].Target != target.Addr().String() {
		test.Fatalf("virtual endpoints not displayed: %+v", status.Rules)
	}
	connection, err := net.DialTimeout("tcp", status.Rules[0].Address, time.Second)
	if err != nil {
		test.Fatal(err)
	}
	defer connection.Close()
	reader := bufio.NewReader(connection)
	payload := "through virtual\n"
	assertTunnelEcho(test, connection, reader, payload)
	client := connection.LocalAddr().String()
	snapshot := waitForSnapshot(test, app, func(snapshot metrics.Snapshot) bool {
		if len(snapshot.Rules) != 2 || len(snapshot.Rules[0].Connections) != 1 || len(snapshot.Rules[1].Connections) != 1 {
			return false
		}
		return snapshot.Rules[0].Connections[0].Stats.Down == int64(len(payload)) && snapshot.Rules[1].Connections[0].Stats.Down == int64(len(payload))
	})
	entry, exit := snapshot.Rules[0].Connections[0], snapshot.Rules[1].Connections[0]
	if entry.Client != client || entry.Target != "virtual://x" || exit.Client != "virtual://x" || exit.Target != target.Addr().String() {
		test.Fatalf("entry = %+v, exit = %+v, want client %q and target %q", entry, exit, client, target.Addr().String())
	}
	if len(snapshot.Rules[0].Targets) != 1 || snapshot.Rules[0].Targets[0].Address != "virtual://x" || snapshot.Rules[0].Targets[0].Stats.Total != 1 {
		test.Fatalf("entry targets = %+v", snapshot.Rules[0].Targets)
	}
	conf.Rules[1].Disabled = true
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if status := app.Status(); len(status.Rules) != 1 || status.Rules[0].Name != "entry" || !status.Rules[0].Running {
		test.Fatalf("status after disabling exit: %+v", status)
	}
	if size, err := reader.Read(make([]byte, 1)); size != 0 || err == nil {
		test.Fatalf("Read after disabling exit = (%d, %v), want EOF or error", size, err)
	} else if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
		test.Fatalf("disabling exit did not release the connection: %v", err)
	}
	conf.Rules[1].Disabled = false
	if err := app.store.Save(conf); err != nil {
		test.Fatal(err)
	}
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	if status := app.Status(); len(status.Rules) != 2 || !status.Rules[1].Running || status.Rules[1].Address != "virtual://x" {
		test.Fatalf("status after re-enabling exit: %+v", status)
	}
	again, err := net.DialTimeout("tcp", status.Rules[0].Address, time.Second)
	if err != nil {
		test.Fatal(err)
	}
	defer again.Close()
	assertTunnelEcho(test, again, again, "after re-enable\n")
}

func TestReloadVirtualProxyExit(test *testing.T) {
	target := startMultiEchoServer(test)
	app := newTestApp(test, &config.Config{Rules: []config.Rule{
		{Name: "entry", Listen: config.Listen{Host: "127.0.0.1"}, Forward: config.Forward{Virtual: "x"}},
		{Name: "exit", Listen: config.Listen{Virtual: "x", Username: "alice", Password: "test-secret"}},
	}})
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	status := app.Status()
	if len(status.Rules) != 2 || !status.Rules[1].Running || status.Rules[1].Address != "virtual://x" || status.Rules[1].Target != "" {
		test.Fatalf("unexpected status: %+v", status)
	}
	if address := app.primaryAddress(); address != "" {
		test.Fatalf("virtual proxy listener offered as system proxy: %q", address)
	}
	if address := app.ruleAddress("exit"); address != "" {
		test.Fatalf("virtual proxy listener exported: %q", address)
	}
	if rules := app.Snapshot().Rules; rules[1].LocalProxy() {
		test.Fatalf("virtual proxy listener listed as local proxy: %+v", rules[1])
	}
	app.mu.Lock()
	app.systemProxyRule = "exit"
	app.mu.Unlock()
	if want, _, removed := app.syncSystemProxySelection(); want.Address != "" || removed != "exit" {
		test.Fatalf("virtual proxy listener kept as system proxy: %q, removed %q", want.Address, removed)
	}
	for _, scenario := range []struct {
		name        string
		credentials string
		code        int
	}{
		{name: "auth-required", code: http.StatusProxyAuthRequired},
		{name: "auth-accepted", credentials: "alice:test-secret", code: http.StatusOK},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			connection, err := net.DialTimeout("tcp", status.Rules[0].Address, time.Second)
			if err != nil {
				test.Fatal(err)
			}
			defer connection.Close()
			if err := connection.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
				test.Fatal(err)
			}
			request, err := http.NewRequest(http.MethodConnect, "http://"+target.Addr().String(), nil)
			if err != nil {
				test.Fatal(err)
			}
			if scenario.credentials != "" {
				request.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(scenario.credentials)))
			}
			if err := request.Write(connection); err != nil {
				test.Fatal(err)
			}
			reader := bufio.NewReader(connection)
			response, err := http.ReadResponse(reader, request)
			if err != nil {
				test.Fatal(err)
			}
			if response.StatusCode != scenario.code {
				test.Fatalf("CONNECT response = %s, want %d", response.Status, scenario.code)
			}
			if scenario.code != http.StatusOK {
				return
			}
			payload := "proxied through virtual\n"
			assertTunnelEcho(test, connection, reader, payload)
			snapshot := waitForSnapshot(test, app, func(snapshot metrics.Snapshot) bool {
				return len(snapshot.Rules) == 2 && len(snapshot.Rules[1].Connections) == 1 && snapshot.Rules[1].Connections[0].Stats.Down == int64(len(payload))
			})
			live := snapshot.Rules[1].Connections[0]
			if live.Client != "virtual://x" || live.Target != target.Addr().String() || live.Via != "" {
				test.Fatalf("exit connection = %+v, want client virtual://x and target %q", live, target.Addr().String())
			}
		})
	}
}
