package probe

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/bridge/chain"
	"gopkg.in/yaml.v3"
)

// serve runs a runtime with a proxy that goes out directly and one that goes by a hop, an upstream of the runtime itself,
// and returns the two with a function that stops it.
func serve(t *testing.T) (direct, hop Proxy, stop func()) {
	t.Helper()
	// NO_PROXY of the environment would take the hop out of the way to this machine.
	noProxy, onlyProxy := chain.NoProxy, chain.OnlyProxy
	chain.NoProxy, chain.OnlyProxy = nil, nil
	t.Cleanup(func() { chain.NoProxy, chain.OnlyProxy = noProxy, onlyProxy })
	upstream, api := freeAddresses(t)
	protocols := []boredconfig.Protocol{{Type: boredconfig.ProtocolHTTP}, {Type: boredconfig.ProtocolSOCKS5}}
	proxy := func(name, listen, way string) boredconfig.Proxy {
		return boredconfig.Proxy{Name: name, Listen: boredconfig.Address(listen), Protocols: protocols, Username: "probe", Password: "secret", ForwardWay: way}
	}
	conf := &boredconfig.Config{
		Proxies: []boredconfig.Proxy{proxy("direct", "127.0.0.1:0", ""), proxy("hop", "127.0.0.1:0", "hop"), proxy("upstream", upstream, "")},
		Ways:    []boredconfig.Way{{Name: "hop", Hops: []boredconfig.Hop{{"socks5://probe:secret@" + upstream}}}},
		UDP:     boredconfig.UDP{Mode: boredconfig.UDPModeProxy},
		Admin:   boredconfig.Admin{API: boredconfig.API{Endpoint: boredconfig.Endpoint{Listen: boredconfig.Address(api)}, Endpoints: []string{boredconfig.EndpointStatus}}},
	}
	text, err := yaml.Marshal(conf)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), text, 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := bored.Start(bored.Options{Dir: dir, Log: slog.DiscardHandler})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Stop)
	response, err := (&http.Client{Transport: &http.Transport{}}).Get("http://" + api + "/apis/status")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var status struct {
		Rules []struct{ Name, Address string }
	}
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	addresses := map[string]string{}
	for _, rule := range status.Rules {
		addresses[rule.Name] = rule.Address
	}
	if addresses["direct"] == "" || addresses["hop"] == "" {
		t.Fatalf("status = %s", body)
	}
	return Proxy{addresses["direct"], "probe", "secret"}, Proxy{addresses["hop"], "probe", "secret"}, r.Stop
}

// freeAddresses are two loopback addresses nothing listens at. Both are taken before either is given up, as the system may
// give a port that was closed again to the next who asks.
func freeAddresses(t *testing.T) (one, other string) {
	t.Helper()
	var addresses [2]string
	for i := range addresses {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		addresses[i] = listener.Addr().String()
	}
	return addresses[0], addresses[1]
}

func TestTransportGoesThroughTheProxy(t *testing.T) {
	// The environment is not of these requests.
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	direct, hop, _ := serve(t)
	answer := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "hello "+r.Host) })
	plain, secure := httptest.NewServer(answer), httptest.NewTLSServer(answer)
	defer plain.Close()
	defer secure.Close()
	refusing, _ := freeAddresses(t)
	for name, proxy := range map[string]Proxy{"direct": direct, "hop": hop} {
		transport := proxy.Transport()
		transport.TLSClientConfig = secure.Client().Transport.(*http.Transport).TLSClientConfig
		client := &http.Client{Transport: transport}
		for _, server := range []*httptest.Server{plain, secure} {
			response, err := client.Get(server.URL)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			body, err := io.ReadAll(response.Body)
			response.Body.Close()
			if want := "hello " + server.Listener.Addr().String(); err != nil || string(body) != want {
				t.Errorf("%s: %s answered %q, %v, want %q", name, server.URL, body, err, want)
			}
		}
		// Why the runtime could not connect is told, not only that it could not.
		if _, err := client.Get("http://" + refusing); err == nil || !strings.Contains(err.Error(), refusing+`" failed`) {
			t.Errorf("%s: a host that refuses = %v, want why", name, err)
		}
	}
	direct.Password = "wrong"
	if _, err := (&http.Client{Transport: direct.Transport()}).Get(plain.URL); err == nil {
		t.Error("the proxy took a wrong password")
	}
}

// What the target sends before it is spoken to may come together with the answer of the proxy.
func TestConnectKeepsWhatFollowsTheAnswer(t *testing.T) {
	proxy := listen(t, func(conn net.Conn) {
		_, _ = conn.Read(make([]byte, 1024))
		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\n\r\nbanner")
	})
	conn, err := proxy.connect(t.Context(), "tcp", "example.com:22")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if got, err := io.ReadAll(conn); err != nil || string(got) != "banner" {
		t.Errorf("read %q, %v", got, err)
	}
}

// listen is a proxy whose connections serve serves.
func listen(t *testing.T, serve func(net.Conn)) Proxy {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				serve(conn)
			}()
		}
	}()
	return Proxy{Address: l.Addr().String()}
}

func TestProxyThatDoesNotAnswerIsLeftWithTheContext(t *testing.T) {
	proxy := listen(t, func(conn net.Conn) { _, _ = io.Copy(io.Discard, conn) })
	for name, dial := range map[string]func(context.Context) error{
		"CONNECT": func(ctx context.Context) error {
			_, err := proxy.connect(ctx, "tcp", "example.com:80")
			return err
		},
		"UDP ASSOCIATE": func(ctx context.Context) error {
			_, err := proxy.ListenPacket(ctx)
			return err
		},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		start := time.Now()
		if err := dial(ctx); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
			t.Errorf("%s ended with %v after %s", name, err, time.Since(start))
		}
		cancel()
	}
}

func TestListenPacketRelaysThroughTheProxy(t *testing.T) {
	direct, hop, stop := serve(t)
	// Each target answers the address it saw the datagram come from, as a STUN server does.
	var targets []net.Addr
	for range 2 {
		target, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer target.Close()
		targets = append(targets, target.LocalAddr())
		go func() {
			b := make([]byte, 1500)
			for {
				n, from, err := target.ReadFrom(b)
				if err != nil {
					return
				}
				_, _ = target.WriteTo(append(b[:n:n], from.String()...), from)
			}
		}()
	}
	for name, proxy := range map[string]Proxy{"direct": direct, "hop": hop} {
		conn, err := proxy.ListenPacket(t.Context())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		defer conn.Close()
		if err := conn.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
			t.Fatal(err)
		}
		var seen []string
		for _, target := range targets {
			if n, err := conn.WriteTo([]byte("ping "), target); err != nil || n != 5 {
				t.Fatalf("%s: WriteTo = %d, %v", name, n, err)
			}
			b := make([]byte, 1500)
			n, from, err := conn.ReadFrom(b)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			mapped, ok := strings.CutPrefix(string(b[:n]), "ping ")
			if !ok || from.String() != target.String() {
				t.Errorf("%s: read %q from %s, want an answer of %s", name, b[:n], from, target)
			}
			seen = append(seen, mapped)
		}
		// One socket for every target, or every NAT would be told symmetric.
		if seen[0] != seen[1] || seen[0] == conn.LocalAddr().String() {
			t.Errorf("%s: the targets saw %v, want one address, of the runtime", name, seen)
		}
	}
	wrong := Proxy{direct.Address, "probe", "wrong"}
	if _, err := wrong.ListenPacket(t.Context()); err == nil {
		t.Error("the proxy took a wrong password")
	}
	if _, err := (Proxy{Address: direct.Address}).ListenPacket(t.Context()); err == nil {
		t.Error("the proxy took no password")
	}
	// The association ends with the runtime, and so does the reading.
	conn, err := direct.ListenPacket(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
		t.Fatal(err)
	}
	stop()
	if _, _, err := conn.ReadFrom(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("reading after the runtime ended = %v, want that the socket is closed", err)
	}
}
