package diagnostics

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/engine/api"
)

func TestExits(t *testing.T) {
	prober := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Host {
		case "global.example.com":
			_, _ = fmt.Fprint(w, "ip=203.0.113.7\nloc=JP\n")
		case "info.example.com":
			_, _ = fmt.Fprint(w, `{"ip":"203.0.113.7","country":"JP","city":"Tokyo","region":"Tokyo","org":"AS2516 KDDI"}`)
		case "home.example.com":
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"addr":"198.51.100.9","country":"中国","province":"上海","city":"上海","isp":"电信"}}`)
		case "eu.example.com":
			_, _ = fmt.Fprint(w, `{"asn":2516,"aso":"KDDI","cc":"JP","city":"Tokyo","ip":"203.0.113.7"}`)
		case "ru.example.com":
			_, _ = fmt.Fprint(w, `"203.0.113.7"`)
		case "jp.example.com":
			_, _ = fmt.Fprint(w, `{"ipAddress":"203.0.113.7","asn":{"AutonomousSystemNumber":2516,"AutonomousSystemOrganization":"KDDI"}}`)
		case "kr.example.com":
			_, _ = fmt.Fprint(w, `{"result":true,"ip":"203.0.113.7","country_code":"JP"}`)
		case "hk.example.com":
			_, _ = fmt.Fprint(w, `{"code":0,"data":{"myip":"203.0.113.7","country":"日本"}}`)
		case "lg.example.com":
			_, _ = fmt.Fprint(w, `<span class="h5" id="userip">203.0.113.7</span>`)
		case "loop.example.com":
			_, _ = fmt.Fprint(w, `"127.0.0.1"`)
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	})
	sources := ExitSources
	t.Cleanup(func() { ExitSources = sources })
	parse := func(name string) func([]byte, *SourceExit) error {
		for _, source := range sources {
			if source.Name == name {
				if source.Region == "" {
					t.Errorf("source %s names no region", name)
				}
				return source.Parse
			}
		}
		t.Fatalf("no source %s", name)
		return nil
	}
	ExitSources = []ExitSource{
		{Name: "cloudflare", Region: "global", URL: "https://global.example.com/cdn-cgi/trace", Parse: parse("cloudflare")},
		{Name: "ipinfo", Region: "north-america", URL: "https://info.example.com/json", Parse: parse("ipinfo")},
		{Name: "bilibili", Region: "east-asia", URL: "https://home.example.com/ip", Parse: parse("bilibili")},
		{Name: "broken", Region: "north-america", URL: "https://broken.example.com/", Parse: parse("ipinfo")},
		{Name: "ident.me", Region: "europe", URL: "https://eu.example.com/json", Parse: parse("ident.me")},
		{Name: "yandex", Region: "europe", URL: "https://ru.example.com/ip", Parse: parse("yandex")},
		{Name: "inet-ip.info", Region: "east-asia", URL: "https://jp.example.com/json", Parse: parse("inet-ip.info")},
		{Name: "ip.pe.kr", Region: "east-asia", URL: "https://kr.example.com/json", Parse: parse("ip.pe.kr")},
		{Name: "zxinc", Region: "east-asia", URL: "https://hk.example.com/api", Parse: parse("zxinc")},
		{Name: "vultr-sgp", Region: "southeast-asia", URL: "https://lg.example.com/", Parse: parse("vultr-sgp")},
		{Name: "loop", Region: "europe", URL: "https://loop.example.com/ip", Parse: parse("yandex")},
	}
	exits, err := NewDiagnosticsService(prober).TestExits(t.Context(), &ExitsRequest{Via: api.ProbeVia{Rule: "office"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []SourceExit{
		0: {Source: "cloudflare", Region: "global", IP: "203.0.113.7", Country: "JP"},
		1: {Source: "ipinfo", Region: "north-america", IP: "203.0.113.7", Country: "JP", Location: "Tokyo", Org: "AS2516 KDDI"},
		2: {Source: "bilibili", Region: "east-asia", IP: "198.51.100.9", Location: "中国 上海", Org: "电信"},
		4: {Source: "ident.me", Region: "europe", IP: "203.0.113.7", Country: "JP", Location: "Tokyo", Org: "AS2516 KDDI"},
		5: {Source: "yandex", Region: "europe", IP: "203.0.113.7"},
		6: {Source: "inet-ip.info", Region: "east-asia", IP: "203.0.113.7", Org: "AS2516 KDDI"},
		7: {Source: "ip.pe.kr", Region: "east-asia", IP: "203.0.113.7", Country: "JP"},
		8: {Source: "zxinc", Region: "east-asia", IP: "203.0.113.7", Location: "日本"},
	}
	for i, w := range want {
		if w.Source != "" && exits.Sources[i] != w {
			t.Errorf("source %d = %#v, want %#v", i, exits.Sources[i], w)
		}
	}
	if broken := exits.Sources[3]; broken.IP != "" || broken.Region != "north-america" || !strings.Contains(broken.Error, "403") {
		t.Errorf("broken = %#v", broken)
	}
	if lg := exits.Sources[9]; lg != (SourceExit{Source: "vultr-sgp", Region: "southeast-asia", IP: "203.0.113.7"}) {
		t.Errorf("looking glass = %#v", lg)
	}
	// An address that is not public tells nothing of the exit.
	if loop := exits.Sources[10]; loop.IP != "" || !strings.Contains(loop.Error, "not public") {
		t.Errorf("loop = %#v", loop)
	}
	// Only the regions asked for.
	some, err := NewDiagnosticsService(prober).TestExits(t.Context(), &ExitsRequest{Regions: []string{"europe"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(some.Sources) != 3 || some.Sources[0].Source != "ident.me" || some.Sources[1].Source != "yandex" {
		t.Errorf("sources of europe = %#v", some.Sources)
	}
	prober.err = errors.New("hop down")
	if exits, _ := NewDiagnosticsService(prober).TestExits(t.Context(), &ExitsRequest{}); exits.Error != "hop down" {
		t.Errorf("exits = %#v", exits)
	}
}

func TestIPv6(t *testing.T) {
	prober := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/none" {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = fmt.Fprint(w, `{"ip":"2001:db8::7"}`)
	})
	previous := IPv6URL
	IPv6URL = "https://v6.example.com/?format=json"
	t.Cleanup(func() { IPv6URL = previous })
	ipv6, err := NewDiagnosticsService(prober).TestIPv6(t.Context(), &ViaRequest{})
	if err != nil || ipv6.IP != "2001:db8::7" || ipv6.Error != "" {
		t.Fatalf("ipv6 = %#v, %v", ipv6, err)
	}
	IPv6URL = "https://v6.example.com/none"
	if ipv6, _ := NewDiagnosticsService(prober).TestIPv6(t.Context(), &ViaRequest{}); ipv6.IP != "" || ipv6.Error == "" {
		t.Fatalf("ipv6 = %#v", ipv6)
	}
}

// stunServer answers binding requests with the address they came from, its port moved by shift.
func stunServer(t *testing.T, shift int) string {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			if n < 20 {
				continue
			}
			addr := from.(*net.UDPAddr)
			reply := make([]byte, 32)
			binary.BigEndian.PutUint16(reply[0:], 0x0101)
			binary.BigEndian.PutUint16(reply[2:], 12)
			copy(reply[4:20], buf[4:20])
			binary.BigEndian.PutUint16(reply[20:], 0x0020)
			binary.BigEndian.PutUint16(reply[22:], 8)
			reply[25] = 0x01
			binary.BigEndian.PutUint16(reply[26:], uint16(addr.Port+shift)^(stunMagic>>16))
			ip := addr.IP.To4()
			for i := range 4 {
				reply[28+i] = ip[i] ^ buf[4+i]
			}
			_, _ = conn.WriteTo(reply, from)
		}
	}()
	return conn.LocalAddr().String()
}

func TestUDP(t *testing.T) {
	prober := serve(t, nil)
	servers := STUNServers
	t.Cleanup(func() { STUNServers = servers })
	for _, tc := range []struct {
		shift int
		nat   string
	}{{0, "cone"}, {1, "symmetric"}} {
		STUNServers = []string{stunServer(t, 0), stunServer(t, tc.shift)}
		test, err := NewDiagnosticsService(prober).TestUDP(t.Context(), &ViaRequest{Via: api.ProbeVia{Node: "hk"}})
		if err != nil {
			t.Fatal(err)
		}
		// A loopback round trip can measure 0 where the clock is coarse, as on Windows: only a
		// negative one is wrong.
		if test.NAT != tc.nat || len(test.Mappings) != 2 || test.Mappings[0].Mapped == "" || !strings.HasPrefix(test.Mappings[0].Mapped, "127.0.0.1:") || test.Mappings[0].RTT < 0 {
			t.Fatalf("shift %d: test = %#v", tc.shift, test)
		}
	}
	// A server that never answers is told so, and leaves the NAT unknown.
	silent, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	STUNServers = []string{stunServer(t, 0), silent.LocalAddr().String()}
	test, _ := NewDiagnosticsService(prober).TestUDP(t.Context(), &ViaRequest{})
	if test.NAT != "" || test.Mappings[1].Error == "" || test.Mappings[0].Mapped == "" {
		t.Fatalf("test = %#v", test)
	}
	prober.err = errors.New("udp blocked")
	if test, _ := NewDiagnosticsService(prober).TestUDP(t.Context(), &ViaRequest{}); test.Error != "udp blocked" {
		t.Fatalf("test = %#v", test)
	}
}

func TestBandwidthSource(t *testing.T) {
	prober := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/100MB.bin" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(make([]byte, 8<<20))
	})
	s := NewDiagnosticsService(prober)
	result, err := s.TestBandwidth(t.Context(), &BandwidthRequest{Direction: "download", Bytes: 2 << 20, URL: "https://speed.example.com/100MB.bin"})
	if err != nil || result.Error != "" || result.Bytes <= 0 || result.Bytes > 2<<20 || result.URL != "https://speed.example.com/100MB.bin" {
		t.Fatalf("result = %#v, %v", result, err)
	}
	if result, _ := s.TestBandwidth(t.Context(), &BandwidthRequest{Direction: "download", URL: "https://speed.example.com/none"}); !strings.Contains(result.Error, "404") {
		t.Fatalf("result = %#v", result)
	}
	for _, bad := range []BandwidthRequest{{Direction: "upload", URL: "https://speed.example.com/"}, {Direction: "download", URL: "ftp://speed.example.com/"}} {
		if _, err := s.TestBandwidth(t.Context(), &bad); err == nil {
			t.Errorf("%#v: no error", bad)
		}
	}
}

// The names of the STUN servers are resolved through the way alone: only the direct way and what goes
// as another process ask this machine's resolver.
func TestResolveThroughWay(t *testing.T) {
	previous := DoHURLs
	t.Cleanup(func() { DoHURLs = previous })
	DoHURLs = []string{"https://down.example.com/?name=%s", "https://up.example.com/?name=%s"}
	answering := true
	prober := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "down.example.com" || !answering {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"Answer":[{"type":5,"data":"alias."},{"type":1,"data":"192.0.2.7"}]}`))
	})
	transport, _ := prober.ProbeTransport(t.Context(), api.ProbeVia{})
	if ip, err := resolveIPv4(t.Context(), transport, api.ProbeVia{Rule: "office"}, "stun.example.com"); err != nil || ip.String() != "192.0.2.7" {
		t.Fatalf("ip = %v, %v", ip, err)
	}
	// localhost resolves on every machine, so an address would tell this machine's resolver was asked.
	answering = false
	if ip, err := resolveIPv4(t.Context(), transport, api.ProbeVia{Rule: "office"}, "localhost"); err == nil {
		t.Fatalf("resolved %v around the way", ip)
	}
	if ip, err := resolveIPv4(t.Context(), transport, api.ProbeVia{}, "localhost"); err != nil || !ip.IsLoopback() {
		t.Fatalf("ip = %v, %v", ip, err)
	}
	// Another process asks this machine's resolver, whatever answers through the way.
	answering = true
	if ip, err := resolveIPv4(t.Context(), transport, api.ProbeVia{Process: true}, "localhost"); err != nil || !ip.IsLoopback() {
		t.Fatalf("ip = %v, %v", ip, err)
	}
}

// A test ends with the request that asked for it.
func TestCanceled(t *testing.T) {
	arrived, left := make(chan struct{}), make(chan struct{})
	prober := serve(t, func(w http.ResponseWriter, r *http.Request) {
		close(arrived)
		<-r.Context().Done()
		close(left)
	})
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		<-arrived
		cancel()
	}()
	latency, err := NewDiagnosticsService(prober).TestLatency(ctx, &LatencyRequest{URL: "https://slow.example.com/"})
	if err != nil || latency.Error == "" {
		t.Fatalf("latency = %#v, %v", latency, err)
	}
	select {
	case <-left:
	case <-time.After(5 * time.Second):
		t.Fatal("the request went on after its caller left")
	}
}
