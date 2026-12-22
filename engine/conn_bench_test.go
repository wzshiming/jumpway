package engine

import (
	"bytes"
	"context"
	"io"
	"net"
	"path/filepath"
	"strconv"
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
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/metrics"
	"github.com/wzshiming/socks5"
)

// newBenchApp is newTestApp for a benchmark: the engine of conf, stopped when the benchmark ends, which logs to a file
// of its own rather than to stderr.
func newBenchApp(tb testing.TB, conf *config.Config) *Engine {
	tb.Helper()
	if err := log.Redirect(filepath.Join(tb.TempDir(), "bench.log")); err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { log.Close() })
	store := config.NewStore(tb.TempDir())
	if err := store.Save(conf); err != nil {
		tb.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	app := &Engine{store: store, actions: make(chan func()), metrics: metrics.NewRegistry(), geo: geoip.NewResolver(), geoDownload: newDownloadTransport(), lists: lists.New(nil, nil), metricsCancel: cancel}
	app.lists.Via(app.listTransport)
	go app.metrics.Run(ctx)
	app.web = web.NewHandler(configs.NewConfigsService(store, app), stats.NewStatsService(app.metrics), processes.NewProcessesService(app.metrics), geo.NewGeoService(app.geo), authorization.NewPrivilegedService(store, authorization.System), diagnostics.NewDiagnosticsService(app), metrics.NewHandler(app.metrics))
	// The worker ends with the benchmark, app.actions staying open, as newTestApp tells why.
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
	tb.Cleanup(func() {
		app.stop()
		app.wg.Wait()
		close(done)
	})
	return app
}

// benchRequest is what the client of a benchmark sends first, which sniffing tells as HTTP; a request for
// benchDownload has the sink send until the connection ends.
const (
	benchRequest  = "GET / HTTP/1.1\r\nHost: sink.example\r\n\r\n"
	benchDownload = "GET /download HTTP/1.1\r\nHost: sink.example\r\n\r\n"
)

// benchSink is a TCP server on the loopback that answers the request of each connection with one byte, and then
// counts what the connection sends, or sends without end to a request of benchDownload. It closes its connections
// with a reset, so that the many connections of a benchmark leave no ports waiting behind them.
type benchSink struct {
	listener net.Listener
	// received counts the bytes received after the requests.
	received atomic.Int64

	wg    sync.WaitGroup
	mu    sync.Mutex
	conns map[net.Conn]struct{}
}

// newBenchSink serves a benchSink until the benchmark ends, and waits then for its goroutines to return.
func newBenchSink(tb testing.TB) *benchSink {
	tb.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		tb.Fatal(err)
	}
	s := &benchSink{listener: listener, conns: map[net.Conn]struct{}{}}
	tb.Cleanup(func() {
		listener.Close()
		s.mu.Lock()
		for conn := range s.conns {
			conn.Close()
		}
		s.mu.Unlock()
		s.wg.Wait()
	})
	s.wg.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.conns[conn] = struct{}{}
			s.mu.Unlock()
			s.wg.Go(func() { s.serve(conn) })
		}
	})
	return s
}

// serve answers conn, see benchSink.
func (s *benchSink) serve(conn net.Conn) {
	defer func() {
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
		conn.(*net.TCPConn).SetLinger(0)
		conn.Close()
	}()
	request := make([]byte, len(benchDownload))
	n, err := io.ReadAtLeast(conn, request, len(benchRequest))
	if err != nil {
		return
	}
	download := n >= len(benchRequest) && bytes.HasPrefix(request[:n], []byte(benchDownload[:len("GET /d")]))
	if download {
		if _, err := io.ReadFull(conn, request[n:]); err != nil {
			return
		}
	}
	if _, err := conn.Write([]byte{'x'}); err != nil {
		return
	}
	if download {
		chunk := make([]byte, 32<<10)
		for {
			if _, err := conn.Write(chunk); err != nil {
				return
			}
		}
	}
	buf := make([]byte, 32<<10)
	for {
		n, err := conn.Read(buf)
		s.received.Add(int64(n))
		if err != nil {
			return
		}
	}
}

// benchRoutes are the routes of the rules of the benchmarks by name: none, routes that read the port of a dial alone,
// routes that read its domain and its port, and routes on the protocol. The sink is dialled by its address, so that
// the routes on the domain, as those on the protocol, have its connections sniffed before they are dialled, for the
// domain the request may tell. Those to the sink leave from this machine by the last route.
func benchRoutes(sinkPort int) map[string][]config.Route {
	match := func(kind string, values ...string) config.Match {
		return config.Match{Kinds: map[string]config.Values{kind: values}}
	}
	port := strconv.Itoa(sinkPort)
	return map[string][]config.Route{
		"none": nil,
		"port": {
			{Match: match("port", "22", "25"), Action: config.RouteReject},
			{Match: match("port", "6000-6999", "8000-8999"), Action: config.RouteReject},
			{Match: match("port", port), Action: config.RouteDirect},
		},
		"domain_port": {
			{Match: match("domain", "*.blocked.example", "ads.example"), Action: config.RouteReject},
			{Match: match("port", "22", "25"), Action: config.RouteReject},
			{Match: match("domain", "*.other.example"), Action: config.RouteReject},
			{Match: match("port", port), Action: config.RouteDirect},
		},
		"protocol": {
			{Match: match("protocol", "tls", "quic"), Action: config.RouteReject},
			{Match: match("protocol", "ssh"), Action: config.RouteReject},
			{Match: match("protocol", "http"), Action: config.RouteDirect},
		},
	}
}

// benchProxy runs a SOCKS5 rule of routes and returns the client that dials through its listener. The client resets
// its connections as they close, as the sink does.
func benchProxy(b *testing.B, routes []config.Route) *socks5.Dialer {
	b.Helper()
	app := newBenchApp(b, &config.Config{Rules: []config.Rule{{
		Name:    "bench",
		Listen:  config.Listen{Host: "127.0.0.1", Protocols: []config.Protocol{{Type: config.ProtocolSOCKS5}}},
		Forward: config.Forward{Routes: routes},
	}}})
	if err := app.Reload(); err != nil {
		b.Fatal(err)
	}
	status := app.Status()
	if len(status.Rules) != 1 || !status.Rules[0].Running {
		b.Fatalf("rule not running: %+v", status)
	}
	client, err := socks5.NewDialer("socks5://" + status.Rules[0].Address)
	if err != nil {
		b.Fatal(err)
	}
	client.ProxyDial = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
		if err == nil {
			conn.(*net.TCPConn).SetLinger(0)
		}
		return conn, err
	}
	return client
}

// benchDial dials the sink through client and sends request, within a few seconds.
func benchDial(b *testing.B, client *socks5.Dialer, sink *benchSink, request string) net.Conn {
	conn, err := client.DialContext(context.Background(), "tcp", sink.listener.Addr().String())
	if err != nil {
		b.Fatal(err)
	}
	if _, err := io.WriteString(conn, request); err != nil {
		conn.Close()
		b.Fatal(err)
	}
	return conn
}

// benchFirstByte reads the byte the sink answers a request with.
func benchFirstByte(b *testing.B, conn net.Conn) {
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var reply [1]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil || reply[0] != 'x' {
		conn.Close()
		b.Fatalf("first byte = %q, %v", reply[0], err)
	}
	conn.SetReadDeadline(time.Time{})
}

// BenchmarkConnFirstByte is what a connection costs through a running engine: the SOCKS5 handshake with the
// listener of a rule, the routing of the dial, the dial of the sink and the first byte back, by the routes of
// benchRoutes, those on the protocol waiting for the request to be sniffed.
func BenchmarkConnFirstByte(b *testing.B) {
	sink := newBenchSink(b)
	routes := benchRoutes(sink.listener.Addr().(*net.TCPAddr).Port)
	for _, name := range []string{"none", "port", "domain_port", "protocol"} {
		b.Run(name, func(b *testing.B) {
			client := benchProxy(b, routes[name])
			b.ReportAllocs()
			for b.Loop() {
				conn := benchDial(b, client, sink, benchRequest)
				benchFirstByte(b, conn)
				conn.Close()
			}
		})
	}
}

// BenchmarkConnThroughput is how fast one long connection through a running engine carries 32 KiB writes, from the
// client to the sink and back, without routes and with routes on the protocol, which sniff its first bytes.
func BenchmarkConnThroughput(b *testing.B) {
	sink := newBenchSink(b)
	routes := benchRoutes(sink.listener.Addr().(*net.TCPAddr).Port)
	chunk := make([]byte, 32<<10)
	for _, name := range []string{"none", "protocol"} {
		b.Run("upload/"+name, func(b *testing.B) {
			client := benchProxy(b, routes[name])
			conn := benchDial(b, client, sink, benchRequest)
			defer conn.Close()
			benchFirstByte(b, conn)
			start := sink.received.Load()
			b.SetBytes(int64(len(chunk)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := conn.Write(chunk); err != nil {
					b.Fatal(err)
				}
			}
			// What was written counts once the sink received it all.
			want := start + int64(b.N)*int64(len(chunk))
			for deadline := time.Now().Add(5 * time.Second); sink.received.Load() < want; time.Sleep(time.Millisecond) {
				if time.Now().After(deadline) {
					b.Fatalf("the sink received %d bytes of %d", sink.received.Load()-start, want-start)
				}
			}
		})
		b.Run("download/"+name, func(b *testing.B) {
			client := benchProxy(b, routes[name])
			conn := benchDial(b, client, sink, benchDownload)
			defer conn.Close()
			benchFirstByte(b, conn)
			b.SetBytes(int64(len(chunk)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := io.ReadFull(conn, chunk); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
