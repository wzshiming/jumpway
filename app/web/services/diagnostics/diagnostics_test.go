package diagnostics

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/wzshiming/jumpway/engine/api"
)

// fakeProber dials every host at server, and records the ways it was asked for.
type fakeProber struct {
	server *httptest.Server
	err    error
	asked  atomic.Int32
}

func (*fakeProber) ProbeVias() api.ProbeVias { return api.ProbeVias{} }

func (p *fakeProber) ProbeTransport(_ context.Context, via api.ProbeVia) (http.RoundTripper, error) {
	p.asked.Add(1)
	if p.err != nil {
		return nil, p.err
	}
	address := p.server.Listener.Addr().String()
	transport := p.server.Client().Transport.(*http.Transport).Clone()
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}
	transport.DisableKeepAlives = true
	return transport, nil
}

func (p *fakeProber) ProbePacket(_ context.Context, via api.ProbeVia) (net.PacketConn, error) {
	p.asked.Add(1)
	if p.err != nil {
		return nil, p.err
	}
	return net.ListenPacket("udp", "127.0.0.1:0")
}

// serve points the services at a TLS server answering by handler, for the duration of the test.
func serve(t *testing.T, handler http.HandlerFunc) *fakeProber {
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	trace, ip, dns := TraceURL, IPURL, DNSURL
	TraceURL, IPURL, DNSURL = "https://trace.example.com/cdn-cgi/trace", "https://ip.example.com/?format=json", "https://%s.example.com/json"
	t.Cleanup(func() { TraceURL, IPURL, DNSURL = trace, ip, dns })
	return &fakeProber{server: server}
}

func TestLatency(t *testing.T) {
	prober := serve(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	s := NewDiagnosticsService(prober)
	latency, err := s.TestLatency(t.Context(), &LatencyRequest{Via: api.ProbeVia{Rule: "office"}, URL: "https://probe.example.com/generate_204"})
	if err != nil {
		t.Fatal(err)
	}
	if latency.Error != "" || latency.Status != http.StatusNoContent || latency.Via.Rule != "office" {
		t.Fatalf("latency = %#v", latency)
	}
	// A loopback connect can measure 0 where the clock is coarse, as on Windows: only the order and a total are sure.
	if !(latency.Connect >= 0 && latency.TLS >= 0 && latency.Total > 0 && latency.Connect <= latency.FirstByte && latency.FirstByte <= latency.Total) {
		t.Fatalf("phases out of order: %#v", latency)
	}
	for _, bad := range []string{"ftp://probe.test", "probe.test", "https://"} {
		if _, err := s.TestLatency(t.Context(), &LatencyRequest{URL: bad}); err == nil {
			t.Errorf("url %q: no error", bad)
		}
	}
	if _, err := s.TestLatency(t.Context(), nil); err == nil {
		t.Error("nil request: no error")
	}
}

func TestLatencyUnreachable(t *testing.T) {
	prober := serve(t, nil)
	prober.err = errors.New("hop down")
	latency, err := NewDiagnosticsService(prober).TestLatency(t.Context(), &LatencyRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if latency.Error != "hop down" || latency.URL != DefaultLatencyURL {
		t.Fatalf("latency = %#v", latency)
	}
}

func TestExitIP(t *testing.T) {
	prober := serve(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "fl=1\nh=www.cloudflare.com\nip=203.0.113.7\nloc=JP\ncolo=NRT\n")
	})
	exit, err := NewDiagnosticsService(prober).TestExitIP(t.Context(), &ViaRequest{Via: api.ProbeVia{Node: "jp"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := (ExitIP{Via: api.ProbeVia{Node: "jp"}, IP: "203.0.113.7", Country: "JP", Colo: "NRT", Source: TraceURL}); *exit != want {
		t.Fatalf("exit = %#v, want %#v", *exit, want)
	}
}

// Once the trace fails, the address comes from IPURL.
func TestExitIPFallback(t *testing.T) {
	prober := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "trace.example.com" {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, `{"ip":"198.51.100.2"}`)
	})
	exit, err := NewDiagnosticsService(prober).TestExitIP(t.Context(), &ViaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if exit.IP != "198.51.100.2" || exit.Source != IPURL || exit.Error != "" {
		t.Fatalf("exit = %#v", exit)
	}
}

func TestDNSLeak(t *testing.T) {
	var round atomic.Int32
	prober := serve(t, func(w http.ResponseWriter, r *http.Request) {
		label, _, _ := strings.Cut(r.Host, ".")
		if len(label) != 32 {
			t.Errorf("host %q has no name of its own", r.Host)
		}
		// Two resolvers, the first one twice.
		ip := "8.8.8.8"
		if round.Add(1) == 2 {
			ip = "1.1.1.1"
		}
		fmt.Fprintf(w, `{"dns":{"geo":"somewhere","ip":%q},"edns":{"geo":"home","ip":"192.0.2.0"}}`, ip)
	})
	leak, err := NewDiagnosticsService(prober).TestDNSLeak(t.Context(), &ViaRequest{Via: api.ProbeVia{Rule: "office"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(leak.Servers) != 2 || leak.ClientSubnet == nil || leak.ClientSubnet.IP != "192.0.2.0" || leak.Error != "" {
		t.Fatalf("leak = %#v", leak)
	}
	if prober.asked.Load() != 1 {
		t.Fatalf("built %d transports, want 1", prober.asked.Load())
	}
}

func TestDNSLeakFailure(t *testing.T) {
	prober := serve(t, func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", http.StatusForbidden) })
	leak, err := NewDiagnosticsService(prober).TestDNSLeak(t.Context(), &ViaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(leak.Servers) != 0 || !strings.HasPrefix(leak.Error, "*.example.com: answered 403") {
		t.Fatalf("leak = %#v", leak)
	}
}

func TestHostOf(t *testing.T) {
	for raw, want := range map[string]string{
		"https://%s.edns.ip-api.com/json": "*.edns.ip-api.com",
		"https://api.ipify.org?format=x":  "api.ipify.org",
	} {
		if got := hostOf(raw); got != want {
			t.Errorf("hostOf(%q) = %q, want %q", raw, got, want)
		}
	}
}
