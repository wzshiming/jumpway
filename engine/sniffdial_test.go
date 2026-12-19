package engine

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/netflow"
	"github.com/wzshiming/netflow/sniff"
)

// sniffSeen is a dial the dialer behind a sniffDialer was asked for, with what sniffing told of it.
type sniffSeen struct {
	network, address, protocol, domain string
}

// sniffTarget is a dialer that records its dials and answers each with one end of a pipe, whose other end it hands to
// serve.
type sniffTarget struct {
	refuse error
	serve  func(net.Conn)

	mu    sync.Mutex
	dials []sniffSeen
	dialt chan struct{}
}

func newSniffTarget(serve func(net.Conn)) *sniffTarget {
	return &sniffTarget{serve: serve, dialt: make(chan struct{}, 8)}
}

func (t *sniffTarget) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	t.mu.Lock()
	t.dials = append(t.dials, sniffSeen{network, address, string(sniff.ProtocolOf(ctx)), netflow.Domain(ctx)})
	t.mu.Unlock()
	t.dialt <- struct{}{}
	if t.refuse != nil {
		return nil, t.refuse
	}
	ours, theirs := net.Pipe()
	go t.serve(theirs)
	return ours, nil
}

func (t *sniffTarget) seen(test *testing.T) sniffSeen {
	test.Helper()
	select {
	case <-t.dialt:
	case <-time.After(5 * time.Second):
		test.Fatal("the dialer behind was never asked")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.dials[len(t.dials)-1]
}

func sniffRoutes(kinds map[string]config.Values) []config.Route {
	return []config.Route{{Match: config.Match{Kinds: kinds}, Action: config.RouteReject}}
}

// TestSniffDialerTellsTheProtocolAndDomainOfAListenedConnection checks that a dial of a proxy listener whose routes
// match by protocol returns at once, and is dialled once what the client writes tells its protocol and the domain it
// asks for, with all it wrote passed on.
func TestSniffDialerTellsTheProtocolAndDomainOfAListenedConnection(test *testing.T) {
	e := routeEngine(test, nil)
	got := make(chan []byte, 1)
	target := newSniffTarget(func(conn net.Conn) {
		defer conn.Close()
		line, _ := bufio.NewReader(conn).ReadString('\n')
		got <- []byte(line)
		io.WriteString(conn, "HTTP/1.1 204 No Content\r\n\r\n")
	})
	dialer := e.sniffingDialer(target, sniffRoutes(map[string]config.Values{"protocol": {"tls"}}))
	if _, ok := dialer.(sniffDialer); !ok {
		test.Fatalf("routes that match by protocol gave %T, want the dialer to sniff", dialer)
	}

	conn, err := dialer.DialContext(context.Background(), "tcp", "192.0.2.1:80")
	if err != nil {
		test.Fatal(err)
	}
	defer conn.Close()
	select {
	case <-target.dialt:
		test.Fatal("dialled before the client wrote anything")
	default:
	}
	request := "GET / HTTP/1.1\r\nHost: www.example.com\r\n\r\n"
	if _, err := io.WriteString(conn, request); err != nil {
		test.Fatal(err)
	}
	seen := target.seen(test)
	if seen != (sniffSeen{"tcp", "192.0.2.1:80", "http", "www.example.com"}) {
		test.Fatalf("dialled %+v, want the address with protocol http and the Host", seen)
	}
	if line := string(<-got); line != "GET / HTTP/1.1\r\n" {
		test.Fatalf("the target read %q, want what the client wrote first", line)
	}
	reply, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil || reply != "HTTP/1.1 204 No Content\r\n" {
		test.Fatalf("read %q, %v, want the reply of the target", reply, err)
	}
}

// TestSniffDialerTellsTLS checks the server name of a TLS ClientHello sent through a sniffed dial.
func TestSniffDialerTellsTLS(test *testing.T) {
	e := routeEngine(test, nil)
	target := newSniffTarget(func(conn net.Conn) { io.Copy(io.Discard, conn) })
	dialer := e.sniffingDialer(target, sniffRoutes(map[string]config.Values{"domain": {"blocked.example"}}))
	conn, err := dialer.DialContext(context.Background(), "tcp", "192.0.2.1:443")
	if err != nil {
		test.Fatal(err)
	}
	defer conn.Close()
	go tls.Client(conn, &tls.Config{ServerName: "www.example.org"}).Handshake()
	if seen := target.seen(test); seen.protocol != "tls" || seen.domain != "www.example.org" {
		test.Fatalf("dialled %+v, want protocol tls and the server name", seen)
	}
}

// TestSniffDialerWaitsNoLongerThanTheClient checks that a client that waits for its server to speak first is dialled
// after the sniffer gives up, as of no protocol it tells, and reads what the server sends.
func TestSniffDialerWaitsNoLongerThanTheClient(test *testing.T) {
	e := routeEngine(test, nil)
	target := newSniffTarget(func(conn net.Conn) {
		defer conn.Close()
		io.WriteString(conn, "SSH-2.0-server\r\n")
		io.Copy(io.Discard, conn)
	})
	dialer := e.sniffingDialer(target, sniffRoutes(map[string]config.Values{"protocol": {"http"}}))
	conn, err := dialer.DialContext(context.Background(), "tcp", "192.0.2.1:22")
	if err != nil {
		test.Fatal(err)
	}
	defer conn.Close()
	banner, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil || banner != "SSH-2.0-server\r\n" {
		test.Fatalf("read %q, %v, want the banner of the server", banner, err)
	}
	if seen := target.seen(test); seen.protocol != "unknown" {
		test.Fatalf("dialled %+v, want protocol unknown", seen)
	}
}

// TestSniffDialerEndsAConnectionItCannotDial checks that a sniffed connection whose dial fails, as one the routes
// reject does, reads the error.
func TestSniffDialerEndsAConnectionItCannotDial(test *testing.T) {
	e := routeEngine(test, nil)
	target := newSniffTarget(nil)
	target.refuse = errors.New("rejected by route")
	dialer := e.sniffingDialer(target, sniffRoutes(map[string]config.Values{"protocol": {"http"}}))
	conn, err := dialer.DialContext(context.Background(), "tcp", "192.0.2.1:80")
	if err != nil {
		test.Fatal(err)
	}
	defer conn.Close()
	io.WriteString(conn, "GET / HTTP/1.1\r\nHost: a.example\r\n\r\n")
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Read(make([]byte, 1)); err == nil || err.Error() != "rejected by route" {
		test.Fatalf("read %v, want the error of the dial", err)
	}
}

// TestSniffDialerDialsAtOnceWhatTheRoutesTellWithoutSniffing checks that only the dials the first route that may
// match needs sniffing for wait for it: routes that tell by the port, or that match no protocol, dial at once.
func TestSniffDialerDialsAtOnceWhatTheRoutesTellWithoutSniffing(test *testing.T) {
	e := routeEngine(test, nil)
	target := newSniffTarget(func(conn net.Conn) { conn.Close() })
	if dialer := e.sniffingDialer(target, sniffRoutes(map[string]config.Values{"port": {"22"}})); dialer != bridgeDialer(target) {
		test.Fatalf("routes that never sniff gave %T, want the dialer itself", dialer)
	}
	routes := []config.Route{
		{Match: config.Match{Kinds: map[string]config.Values{"port": {"22"}}}, Action: config.RouteDirect},
		{Match: config.Match{Kinds: map[string]config.Values{"protocol": {"tls"}}}, Action: config.RouteReject},
	}
	dialer := e.sniffingDialer(target, routes)
	conn, err := dialer.DialContext(context.Background(), "tcp", "192.0.2.1:22")
	if err != nil {
		test.Fatal(err)
	}
	conn.Close()
	if seen := target.seen(test); seen.protocol != "" {
		test.Fatalf("dialled %+v, want it dialled as it was, the first route telling it by its port", seen)
	}
	// A dial that is sniffed already passes as it is.
	ctx := netflow.WithDomain(context.Background(), "x.example")
	if conn, err := dialer.DialContext(tlsSniffedContext(test, ctx), "tcp", "192.0.2.1:443"); err != nil {
		test.Fatal(err)
	} else {
		conn.Close()
	}
	if seen := target.seen(test); seen.protocol != "tls" {
		test.Fatalf("dialled %+v, want the dial of a sniffed flow passed on at once", seen)
	}
}

// bridgeDialer compares a dialer as the interface sniffingDialer returns.
func bridgeDialer(d *sniffTarget) any { return d }

// tlsSniffedContext is ctx as a sniff.Handler hands on a TLS flow.
func tlsSniffedContext(test *testing.T, ctx context.Context) context.Context {
	test.Helper()
	client, server := net.Pipe()
	defer client.Close()
	go tls.Client(client, &tls.Config{ServerName: "x.example"}).Handshake()
	found := make(chan context.Context, 1)
	flow := streamFlow{&sniffFlow{network: "tcp", conn: pipeConn{server}}}
	(&sniff.Handler{Handler: netflow.HandlerFunc(func(ctx context.Context, f netflow.Flow) { found <- ctx })}).ServeFlow(ctx, flow)
	return <-found
}

// TestSniffDialerSniffsTheDatagramsOfADestination checks a UDP destination of a SOCKS5 association: its datagrams
// are held until they tell their protocol, none for these, then go to the conn dialled, and its replies come back.
func TestSniffDialerSniffsTheDatagramsOfADestination(test *testing.T) {
	e := routeEngine(test, nil)
	target := newSniffTarget(func(conn net.Conn) {
		defer conn.Close()
		buf := make([]byte, 64)
		for {
			n, err := conn.Read(buf)
			if err != nil {
				return
			}
			conn.Write(append([]byte("echo "), buf[:n]...))
		}
	})
	dialer := e.sniffingDialer(target, sniffRoutes(map[string]config.Values{"protocol": {"quic"}}))
	conn, err := dialer.DialContext(context.Background(), "udp", "192.0.2.1:443")
	if err != nil {
		test.Fatal(err)
	}
	defer conn.Close()
	if _, ok := conn.(net.PacketConn); ok {
		test.Fatal("the conn of a destination is a PacketConn, which a UDP relay would take for a full cone")
	}
	conn.Write([]byte("one"))
	if seen := target.seen(test); seen.protocol != "unknown" || seen.network != "udp" {
		test.Fatalf("dialled %+v, want udp of protocol unknown", seen)
	}
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 64)
	n, err := conn.Read(buf)
	if err != nil || string(buf[:n]) != "echo one" {
		test.Fatalf("read %q, %v, want the reply to the datagram held", buf[:n], err)
	}
	conn.Write([]byte("two"))
	n, err = conn.Read(buf)
	if err != nil || string(buf[:n]) != "echo two" {
		test.Fatalf("read %q, %v, want the reply to the next datagram", buf[:n], err)
	}
}

// TestListenerConnectionsAreRoutedByWhatTheySend checks a running engine: a request through its proxy listener, as
// SOCKS5 and as an HTTP proxy, to an address goes on through the way of the route that matches its protocol and
// Host.
func TestListenerConnectionsAreRoutedByWhatTheySend(test *testing.T) {
	for _, scheme := range []string{"socks5", "http"} {
		test.Run(scheme, func(test *testing.T) { testListenerRoutedByWhatItSends(test, scheme) })
	}
}

func testListenerRoutedByWhatItSends(test *testing.T, scheme string) {
	envShuntSetenv(test, "", "")
	target := ttHTTPTarget(test)
	exit := occupyPort(test)
	exitPort := exit.Addr().(*net.TCPAddr).Port
	if err := exit.Close(); err != nil {
		test.Fatal(err)
	}
	hop := []bridgeconfig.Node{{LB: []string{"http://127.0.0.1:" + strconv.Itoa(exitPort)}}}
	conf := &config.Config{Rules: []config.Rule{
		{
			Name:   "auto",
			Listen: config.Listen{Host: "127.0.0.1"},
			Forward: config.Forward{Routes: []config.Route{
				{Match: config.Match{Kinds: map[string]config.Values{"protocol": {"http"}, "domain": {"via.example"}}}, Way: hop},
				{Match: config.Match{Kinds: map[string]config.Values{"protocol": {"http"}}}, Action: config.RouteReject},
			}},
		},
		{Name: "exit", Listen: config.Listen{Host: "127.0.0.1", Port: uint32(exitPort)}},
	}}
	app := newTestApp(test, conf)
	if err := app.Reload(); err != nil {
		test.Fatal(err)
	}
	proxyURL := &url.URL{Scheme: scheme, Host: app.ruleAddress("auto")}
	targetURL, err := url.Parse(target.URL)
	if err != nil {
		test.Fatal(err)
	}
	// A plain request to an HTTP proxy names its target by its Host: the tunnel of CONNECT names the address alone,
	// as one for HTTPS does.
	get := func(host string) (int, error) {
		if scheme == "http" {
			return getThroughConnect(proxyURL.Host, targetURL.Host, host)
		}
		client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}
		defer client.CloseIdleConnections()
		request, err := http.NewRequest("GET", target.URL, nil)
		if err != nil {
			return 0, err
		}
		request.Host = host
		response, err := client.Do(request)
		if err != nil {
			return 0, err
		}
		response.Body.Close()
		return response.StatusCode, nil
	}
	exitDials := func() int64 {
		for _, rule := range app.metrics.Snapshot().Rules {
			if rule.Name == "exit" {
				return rule.Stats.Dials
			}
		}
		return 0
	}
	// The client names the address alone: the Host it sends tells the route.
	if status, err := get("via.example:" + targetURL.Port()); err != nil || status != 200 {
		test.Fatalf("request with the Host of the route = %d, %v, want 200", status, err)
	}
	if dials := exitDials(); dials != 1 {
		test.Fatalf("the rule exit dialled %d times, want once, for the request its Host routed through it", dials)
	}
	if status, err := get("other.example"); err == nil {
		test.Fatalf("request of another Host = %d, want it refused by the route of its protocol", status)
	}
	if dials := exitDials(); dials != 1 {
		test.Fatalf("the rule exit dialled %d times, want the refused request to dial nothing", dials)
	}
}

// getThroughConnect requests / of host from address through the tunnel the HTTP proxy at proxy opens with CONNECT.
func getThroughConnect(proxy, address, host string) (int, error) {
	conn, err := net.DialTimeout("tcp", proxy, 5*time.Second)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	reader := bufio.NewReader(conn)
	if _, err := io.WriteString(conn, "CONNECT "+address+" HTTP/1.1\r\nHost: "+address+"\r\n\r\n"); err != nil {
		return 0, err
	}
	response, err := http.ReadResponse(reader, nil)
	if err != nil {
		return 0, err
	}
	response.Body.Close()
	if response.StatusCode != 200 {
		return response.StatusCode, errors.New("CONNECT " + response.Status)
	}
	if _, err := io.WriteString(conn, "GET / HTTP/1.1\r\nHost: "+host+"\r\nConnection: close\r\n\r\n"); err != nil {
		return 0, err
	}
	response, err = http.ReadResponse(reader, nil)
	if err != nil {
		return 0, err
	}
	response.Body.Close()
	return response.StatusCode, nil
}

// pipeConn is the end of a pipe a sniffer reads, a TCP conn that cannot half-close and resets by closing.
type pipeConn struct{ net.Conn }

func (pipeConn) CloseWrite() error { return errors.ErrUnsupported }
func (c pipeConn) Reset() error    { return c.Close() }

// gatedTarget is a dialer that dials a TCP listener on the loopback once its gate opens, and hands the conns the
// listener accepts to accepted.
type gatedTarget struct {
	gate     chan struct{}
	accepted chan net.Conn
	address  string
}

func newGatedTarget(test *testing.T) *gatedTarget {
	test.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { l.Close() })
	t := &gatedTarget{gate: make(chan struct{}), accepted: make(chan net.Conn, 4), address: l.Addr().String()}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			test.Cleanup(func() { conn.Close() })
			t.accepted <- conn
		}
	}()
	return t
}

func (t *gatedTarget) DialContext(ctx context.Context, network, _ string) (net.Conn, error) {
	<-t.gate
	return net.Dial(network, t.address)
}

// accept returns the conn the listener accepted for the dial.
func (t *gatedTarget) accept(test *testing.T) net.Conn {
	test.Helper()
	select {
	case conn := <-t.accepted:
		return conn
	case <-time.After(5 * time.Second):
		test.Fatal("never dialled")
		return nil
	}
}

// dial dials through a sniffDialer of t that sniffs every dial, and writes the HTTP request that tells the protocol.
func (t *gatedTarget) dial(test *testing.T) net.Conn {
	test.Helper()
	d := sniffDialer{Dialer: t, needs: func(context.Context, string, string) bool { return true }}
	conn, err := d.DialContext(context.Background(), "tcp", "192.0.2.1:80")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { conn.Close() })
	if _, err := io.WriteString(conn, sniffRequest); err != nil {
		test.Fatal(err)
	}
	return conn
}

// sniffRequest is what the clients of the tests of a sniffed stream write first.
const sniffRequest = "GET / HTTP/1.1\r\nHost: a.example\r\n\r\n"

// readAll reads conn to its end, failing the test past a while.
func readAll(test *testing.T, conn net.Conn) []byte {
	test.Helper()
	conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	b, err := io.ReadAll(conn)
	if err != nil {
		test.Fatalf("read %d bytes then %v", len(b), err)
	}
	return b
}

// TestSniffedStreamKeepsTheOrderAcrossTheSwitch checks that what a client writes while it is held, more than the
// buffer takes, and on while the relay empties it and the stream switches to the conn dialled, reaches the target as
// it was written.
func TestSniffedStreamKeepsTheOrderAcrossTheSwitch(test *testing.T) {
	target := newGatedTarget(test)
	conn := target.dial(test)
	payload := make([]byte, 4<<20)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	written := make(chan error, 1)
	go func() {
		rest := payload
		for size := 1; len(rest) > 0; size = size*7%9001 + 1 {
			size := min(size, len(rest))
			if _, err := conn.Write(rest[:size]); err != nil {
				written <- err
				return
			}
			rest = rest[size:]
		}
		written <- conn.(interface{ CloseWrite() error }).CloseWrite()
	}()
	time.Sleep(20 * time.Millisecond)
	close(target.gate)
	got := readAll(test, target.accept(test))
	if err := <-written; err != nil {
		test.Fatal(err)
	}
	if want := append([]byte(sniffRequest), payload...); !bytes.Equal(got, want) {
		test.Fatalf("the target read %d bytes, want the %d written in their order", len(got), len(want))
	}
}

// TestSniffedStreamKeepsTheWritesOfConcurrentWritersWhole checks writers that write at once across the switch: each
// write reaches the target whole, and those of a writer in their order.
func TestSniffedStreamKeepsTheWritesOfConcurrentWritersWhole(test *testing.T) {
	const writers, records, size = 4, 2000, 64
	target := newGatedTarget(test)
	conn := target.dial(test)
	var wg sync.WaitGroup
	for w := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			record := make([]byte, size)
			for i := range records {
				copy(record, fmt.Sprintf("%d %08d", w, i))
				record[size-1] = '\n'
				if _, err := conn.Write(record); err != nil {
					test.Error(err)
					return
				}
			}
		}()
	}
	time.Sleep(10 * time.Millisecond)
	close(target.gate)
	remote := target.accept(test)
	// Read while they write: what they write is more than the buffers of a socket of some systems hold, as Windows'.
	read := make(chan []byte, 1)
	go func() {
		remote.SetReadDeadline(time.Now().Add(10 * time.Second))
		b, _ := io.ReadAll(remote)
		read <- b
	}()
	wg.Wait()
	conn.(interface{ CloseWrite() error }).CloseWrite()
	got := <-read
	if !bytes.HasPrefix(got, []byte(sniffRequest)) {
		test.Fatalf("the target read %q first, want the request", got[:min(len(got), len(sniffRequest))])
	}
	got = got[len(sniffRequest):]
	if len(got) != writers*records*size {
		test.Fatalf("the target read %d bytes of records, want %d", len(got), writers*records*size)
	}
	next := make([]int, writers)
	for len(got) > 0 {
		var w, i int
		if _, err := fmt.Sscanf(string(got[:size]), "%d %d", &w, &i); err != nil || got[size-1] != '\n' || w >= writers {
			test.Fatalf("the target read a torn record %q", got[:size])
		}
		if i != next[w] {
			test.Fatalf("writer %d wrote record %d after %d", w, i, next[w]-1)
		}
		next[w]++
		got = got[size:]
	}
}

// TestSniffedStreamPassesTheEndOfWhatTheClientWrites checks the half-close of a client, before the dial and after the
// stream switched: the target reads all the client wrote, then its end, and its answer still reaches the client.
func TestSniffedStreamPassesTheEndOfWhatTheClientWrites(test *testing.T) {
	for _, before := range []bool{true, false} {
		test.Run(map[bool]string{true: "before the dial", false: "after the switch"}[before], func(test *testing.T) {
			target := newGatedTarget(test)
			conn := target.dial(test)
			if !before {
				close(target.gate)
				waitSwitched(test, conn)
			}
			io.WriteString(conn, "more")
			if err := conn.(interface{ CloseWrite() error }).CloseWrite(); err != nil {
				test.Fatal(err)
			}
			if before {
				close(target.gate)
			}
			remote := target.accept(test)
			if got := string(readAll(test, remote)); got != sniffRequest+"more" {
				test.Fatalf("the target read %q, want all the client wrote", got)
			}
			io.WriteString(remote, "answer")
			remote.Close()
			if got := string(readAll(test, conn)); got != "answer" {
				test.Fatalf("the client read %q, want the answer of the target", got)
			}
		})
	}
}

// waitSwitched waits for the stream of the sniffed conn to switch to the conn dialled.
func waitSwitched(test *testing.T, conn net.Conn) {
	test.Helper()
	s := conn.(*sniffedConn).stream
	for range 500 {
		s.mu.Lock()
		switched := s.switched
		s.mu.Unlock()
		if switched {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	test.Fatal("the stream never switched")
}

// TestSniffedStreamClosedWhileSniffed checks a conn closed while its writes are held: a write waiting for room
// fails, and the conn dialled after is closed.
func TestSniffedStreamClosedWhileSniffed(test *testing.T) {
	target := newGatedTarget(test)
	conn := target.dial(test)
	written := make(chan error, 1)
	go func() {
		_, err := conn.Write(make([]byte, 4*relayBufferSize))
		written <- err
	}()
	time.Sleep(20 * time.Millisecond)
	conn.Close()
	select {
	case err := <-written:
		if err == nil {
			test.Fatal("a write held when the conn closed succeeded")
		}
	case <-time.After(5 * time.Second):
		test.Fatal("a write held when the conn closed never returned")
	}
	if _, err := conn.Write([]byte("x")); err == nil {
		test.Fatal("a write after the conn closed succeeded")
	}
	close(target.gate)
	remote := target.accept(test)
	remote.SetReadDeadline(time.Now().Add(5 * time.Second))
	if n, err := remote.Read(make([]byte, 1)); err != io.EOF {
		test.Fatalf("the conn dialled read %d, %v, want it closed", n, err)
	}
}

// TestSniffedStreamWriteDeadline checks that a write that waits for room while the dial is held fails once its
// deadline passes, and that what it wrote before still reaches the target.
func TestSniffedStreamWriteDeadline(test *testing.T) {
	target := newGatedTarget(test)
	conn := target.dial(test)
	payload := make([]byte, 4*relayBufferSize)
	for i := range payload {
		payload[i] = byte(i % 253)
	}
	conn.SetWriteDeadline(time.Now().Add(50 * time.Millisecond))
	n, err := conn.Write(payload)
	if !errors.Is(err, os.ErrDeadlineExceeded) || n >= len(payload) {
		test.Fatalf("write = %d, %v, want part of it and the deadline exceeded", n, err)
	}
	if _, err := conn.Write([]byte("x")); !errors.Is(err, os.ErrDeadlineExceeded) {
		test.Fatalf("write past the deadline = %v, want it exceeded", err)
	}
	conn.SetWriteDeadline(time.Time{})
	close(target.gate)
	remote := target.accept(test)
	conn.(interface{ CloseWrite() error }).CloseWrite()
	if got := readAll(test, remote); !bytes.Equal(got, append([]byte(sniffRequest), payload[:n]...)) {
		test.Fatalf("the target read %d bytes, want the request and the %d bytes written", len(got), n)
	}
}

// TestStreamBufferRelaysThroughReads checks the relay of a stream through a conn that reads it, as one without
// WriteTo does: what was held reaches the conn dialled, the stream switches, and what the client writes then goes
// straight to it.
func TestStreamBufferRelaysThroughReads(test *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	defer l.Close()
	remote, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		test.Fatal(err)
	}
	defer remote.Close()
	target, err := l.Accept()
	if err != nil {
		test.Fatal(err)
	}
	defer target.Close()
	s := newStreamBuffer(&net.TCPAddr{}, nil, newDeadline())
	if _, err := s.push([]byte("held ")); err != nil {
		test.Fatal(err)
	}
	relayed := make(chan struct{})
	go func() {
		defer close(relayed)
		s.relay(struct{ net.Conn }{s}, remote)
	}()
	<-relayed
	if !s.switched {
		test.Fatal("the relay ended without switching the stream")
	}
	if _, err := s.push([]byte("straight")); err != nil {
		test.Fatal(err)
	}
	if err := s.end(); err != nil {
		test.Fatal(err)
	}
	if got := string(readAll(test, target)); got != "held straight" {
		test.Fatalf("the target read %q, want what was held, then what was written after the switch", got)
	}
}

// orderConn records what is written to it, in the order the writes end; a write of the rest of a write the switch of
// a streamBuffer found partly held takes a while, so that a write that overtook it would end first.
type orderConn struct {
	net.Conn
	mu      sync.Mutex
	written []byte
}

func (c *orderConn) Write(b []byte) (int, error) {
	if len(b) == 10 && b[0] == 'A' {
		time.Sleep(50 * time.Millisecond)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.written = append(c.written, b...)
	return len(b), nil
}

func (c *orderConn) Close() error { return nil }

// TestStreamBufferKeepsAWriteWholeAcrossTheSwitch checks that a write that comes once the stream switched waits for the
// rest of a write the switch found partly held, rather than reaching the conn dialled between its two parts.
func TestStreamBufferKeepsAWriteWholeAcrossTheSwitch(test *testing.T) {
	s := newStreamBuffer(&net.TCPAddr{}, nil, newDeadline())
	if _, err := s.push(bytes.Repeat([]byte{'x'}, relayBufferSize-10)); err != nil {
		test.Fatal(err)
	}
	first := make(chan error, 1)
	go func() {
		// 10 bytes are held, and the write waits for room for the other 10.
		_, err := s.push(bytes.Repeat([]byte{'A'}, 20))
		first <- err
	}()
	switched := func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.switched
	}
	second := make(chan error, 1)
	go func() {
		for !switched() {
			time.Sleep(time.Millisecond)
		}
		_, err := s.push([]byte("B"))
		second <- err
	}()
	time.Sleep(20 * time.Millisecond)
	remote := &orderConn{}
	s.relay(struct{ net.Conn }{s}, remote)
	if err := <-first; err != nil {
		test.Fatal(err)
	}
	if err := <-second; err != nil {
		test.Fatal(err)
	}
	remote.mu.Lock()
	defer remote.mu.Unlock()
	want := string(bytes.Repeat([]byte{'x'}, relayBufferSize-10)) + strings.Repeat("A", 20) + "B"
	if got := string(remote.written); got != want {
		test.Fatalf("the conn dialled got %q... ending %q, want every A before the B", got[:16], got[max(0, len(got)-24):])
	}
}
