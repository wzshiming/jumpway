//go:build e2e && (darwin || linux || windows)

package engine

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/wzshiming/bridge/chain"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
	"github.com/wzshiming/jumpway/tunproxy"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
	"golang.org/x/net/dns/dnsmessage"
)

// The DNS test targets, on port 53: the rules take their queries apart from the rest of UDP and TCP.
var (
	ttE2EDNSTarget4 = &net.UDPAddr{IP: net.IPv4(1, 1, 1, 1).To4(), Port: 53}
	ttE2EDNSTarget6 = &net.UDPAddr{IP: net.ParseIP("2606:4700:4700::1111"), Port: 53}
)

// ttE2ELeakSends is how many datagrams each UDP probe sends once its flow goes through the rule, and how many queries
// each DNS probe over UDP sends; every one of them must go through it.
const ttE2ELeakSends = 5

// ttE2ELeakProbe is one kind of traffic a client may send: a family, TCP or UDP, a DNS query or not, from a socket of
// the default route or one bound to the address of a physical interface.
type ttE2ELeakProbe struct {
	name    string
	network string // tcp4, tcp6, udp4 or udp6
	dns     bool
	bound   bool
}

var ttE2ELeakProbes = []ttE2ELeakProbe{
	{name: "tcp4", network: "tcp4"},
	{name: "udp4", network: "udp4"},
	{name: "dns udp4", network: "udp4", dns: true},
	{name: "dns tcp4", network: "tcp4", dns: true},
	{name: "tcp4 bound to a physical interface", network: "tcp4", bound: true},
	{name: "udp4 bound to a physical interface", network: "udp4", bound: true},
	{name: "dns udp4 bound to a physical interface", network: "udp4", dns: true, bound: true},
	{name: "dns tcp4 bound to a physical interface", network: "tcp4", dns: true, bound: true},
	{name: "tcp6", network: "tcp6"},
	{name: "udp6", network: "udp6"},
	{name: "dns udp6", network: "udp6", dns: true},
	{name: "dns tcp6", network: "tcp6", dns: true},
	{name: "tcp6 bound to a physical interface", network: "tcp6", bound: true},
	{name: "udp6 bound to a physical interface", network: "udp6", bound: true},
	{name: "dns udp6 bound to a physical interface", network: "udp6", dns: true, bound: true},
	{name: "dns tcp6 bound to a physical interface", network: "tcp6", dns: true, bound: true},
}

// ttE2EVariant sets what the environment picks of conf that the transparent e2e runs again with: the TUN's stack,
// JUMPWAY_E2E_TUN_STACK (gvisor or mixed), and the TPROXY entry's backend, JUMPWAY_E2E_TPROXY_BACKEND (such as nftables
// on Linux); unset keeps the defaults.
func ttE2EVariant(t *testing.T, conf *config.Config) {
	t.Helper()
	if stack := os.Getenv("JUMPWAY_E2E_TUN_STACK"); stack != "" {
		conf.TUN.Stack = stack
	}
	if backend := os.Getenv("JUMPWAY_E2E_TPROXY_BACKEND"); backend != "" {
		conf.TPROXY.Backend = backend
	}
	if conf.TUN.Stack != "" || conf.TPROXY.Backend != "" {
		t.Logf("TUN stack %q, TPROXY backend %q", conf.TUN.Stack, conf.TPROXY.Backend)
	}
}

// TestE2ETransparentNoLeak runs the transparent proxy with each preset and its default rules, and sends every kind of
// traffic a client may: TCP, UDP and DNS over UDP and TCP, of each family, from sockets of the default route and from
// sockets bound to the address of a physical interface, as WebRTC binds one to each. Each must go through the rule:
// every connection a CONNECT of the rule's proxy, every datagram one of its datagrams, and every query answered by
// it, with an address no other server answers. A family the machine has no
// route of before the capture starts, nor an address of a physical interface for the bound probes, has nowhere to
// leak to, and is skipped. So are the bound probes of the preset tun: the TUN alone takes what routing sends it, and
// routing leaves a socket bound to the address of another interface on that interface.
func TestE2ETransparentNoLeak(t *testing.T) {
	ttE2EGate(t)
	if os.Getenv("JUMPWAY_TPROXY_E2E") != "1" {
		t.Skip("changes the host's packet filter rules as well; set JUMPWAY_TPROXY_E2E=1 to run")
	}
	previousProxy := setSystemProxy
	setSystemProxy = func(systemProxyWant) {}
	t.Cleanup(func() { setSystemProxy = previousProxy })
	previousNoProxy, previousOnlyProxy := chain.NoProxy, chain.OnlyProxy
	chain.NoProxy, chain.OnlyProxy = nil, nil
	t.Cleanup(func() { chain.NoProxy, chain.OnlyProxy = previousNoProxy, previousOnlyProxy })

	// Read before any capture adds its routes: what the machine reaches on its own.
	routed := map[string]bool{"4": ttE2EHasRoute("udp4", ttE2EUDPTarget4), "6": ttE2EHasRoute("udp6", ttE2EUDPTarget6)}
	physical := map[string]netip.Addr{"4": ttE2EPhysicalAddr(t, false), "6": ttE2EPhysicalAddr(t, true)}
	t.Logf("routes of the machine: IPv4 %v, IPv6 %v; physical addresses: IPv4 %v, IPv6 %v", routed["4"], routed["6"], physical["4"], physical["6"])

	for _, mode := range config.CapturePresetNames {
		t.Run(mode, func(t *testing.T) {
			forward := ttStartE2EDNSDialer(t)
			proxy := ttStartE2ESOCKS5(t, forward, ttE2EUDPTarget4, ttE2EUDPTarget6)
			proxy.mu.Lock()
			proxy.answer = func(destination string, payload []byte) []byte {
				if _, port, _ := net.SplitHostPort(destination); port == "53" {
					return ttE2EDNSAnswer(payload)
				}
				return nil
			}
			proxy.mu.Unlock()
			conf := &config.Config{
				Rules:   []config.Rule{ttTUNRule("e2e", 0)},
				Capture: config.Capture{Mode: mode},
			}
			conf.Rules[0].Forward.Way = []bridgeconfig.Node{{LB: []string{"socks5://" + proxy.addr}}}
			ttE2EVariant(t, conf)

			// Registered after the proxy, so the app and its captures stop before the proxy closes.
			app := newTestApp(t, conf)
			forward.escape.Store(app)
			opener := &ttE2EOpener{}
			app.openTUN = opener.open
			app.runTPROXY = func(ctx context.Context, args []string, out io.Writer, _ tproxyelevated.RunFunc) error {
				return tproxyelevated.Run(ctx, nil, args, out, tunproxy.RunRelay)
			}
			watchdog := time.AfterFunc(4*time.Minute, func() {
				app.stop()
				opener.closeAll()
			})
			t.Cleanup(func() { watchdog.Stop() })
			ttStart(t, app)
			t.Cleanup(func() {
				if t.Failed() {
					t.Logf("on failure, proxy saw %s", proxy.summary())
					ttE2ELogRoutes(t)
					ttE2ELogPacketFilter(t, "1.1.1.1")
				}
			})

			wantTUN, wantTPROXY := mode != config.CaptureTPROXY, mode != config.CaptureTUN
			app.selectTransparentProxy("e2e")
			status := ttE2EWaitStatus(t, app, opener, "the rule to run with the entries of "+mode, func(rule api.RuleStatus) bool {
				return rule.Running && (rule.Tun != "") == wantTUN && (rule.TProxy != "") == wantTPROXY
			})
			t.Logf("mode %s: TUN %q and TPROXY %q serve rule e2e", mode, status.Tun, status.TProxy)

			for _, probe := range ttE2ELeakProbes {
				t.Run(probe.name, func(t *testing.T) {
					family := probe.network[len(probe.network)-1:]
					if !routed[family] {
						t.Skipf("the machine has no IPv%s route of its own, so nothing of IPv%s can leak", family, family)
					}
					var local netip.Addr
					if probe.bound {
						if mode == config.CaptureTUN {
							t.Skip("the TUN alone takes what routing sends it: a socket bound to the address of another interface leaves through that interface, as the answer to a connection from outside must; the packet filter of tproxy and auto takes it")
						}
						if local = physical[family]; !local.IsValid() {
							t.Skipf("no IPv%s address of a physical interface to bind", family)
						}
					}
					// While the capture still runs: the one of the mode is gone by the time its own cleanup runs.
					t.Cleanup(func() {
						if t.Failed() {
							ttE2ELogPacketFilter(t, ttE2EUDPTarget4.IP.String(), ttE2EUDPTarget6.IP.String())
						}
					})
					ttE2ELeakRun(t, proxy, probe, local)
				})
			}

			app.selectTransparentProxy("")
			ttE2EWaitStatus(t, app, opener, "the rule to run without either capture", func(rule api.RuleStatus) bool {
				return rule.Running && rule.Tun == "" && rule.TProxy == ""
			})
		})
	}
}

// ttE2ELeakRun sends probe from a socket bound to local, or to the default route when it is invalid, and fails unless
// it goes through the rule's proxy.
func ttE2ELeakRun(t *testing.T, proxy *ttE2ESOCKS5, probe ttE2ELeakProbe, local netip.Addr) {
	t.Helper()
	six := strings.HasSuffix(probe.network, "6")
	target := ttE2EUDPTarget4
	switch {
	case probe.dns && six:
		target = ttE2EDNSTarget6
	case probe.dns:
		target = ttE2EDNSTarget4
	case six:
		target = ttE2EUDPTarget6
	}
	switch {
	case probe.dns && strings.HasPrefix(probe.network, "tcp"):
		ttE2ELeakDNSTCP(t, proxy, probe.network, local, target)
	case probe.dns:
		ttE2ELeakDNSUDP(t, proxy, probe.network, local, target)
	case strings.HasPrefix(probe.network, "tcp"):
		ttE2ELeakTCP(t, proxy, probe.network, local, target)
	default:
		ttE2ELeakUDP(t, proxy, probe.network, local, target)
	}
}

// ttE2ELeakTCP connects to target's port 443 and fails unless the rule's proxy got a CONNECT to it.
func ttE2ELeakTCP(t *testing.T, proxy *ttE2ESOCKS5, network string, local netip.Addr, target *net.UDPAddr) {
	t.Helper()
	address := net.JoinHostPort(target.IP.String(), "443")
	before := ttE2EConnects(proxy, address)
	dialer := ttE2ELeakDialer(local)
	deadline := time.Now().Add(15 * time.Second)
	for attempts := 1; ; attempts++ {
		if conn, err := dialer.Dial(network, address); err == nil {
			conn.Close()
		}
		wait := time.Now().Add(3 * time.Second)
		for ttE2EConnects(proxy, address) == before && time.Now().Before(wait) {
			time.Sleep(100 * time.Millisecond)
		}
		if ttE2EConnects(proxy, address) > before {
			t.Logf("%s from %v to %s through the rule after %d attempts", network, dialer.LocalAddr, address, attempts)
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("leak: %s from %v to %s did not go through the rule after %d attempts; proxy saw %s", network, dialer.LocalAddr, address, attempts, proxy.summary())
		}
	}
}

// ttE2ELeakUDP sends to target from one socket until the rule's proxy carries a datagram of it, then sends
// ttE2ELeakSends more and fails unless the proxy carried each and the echo came back to the socket.
func ttE2ELeakUDP(t *testing.T, proxy *ttE2ESOCKS5, network string, local netip.Addr, target *net.UDPAddr) {
	t.Helper()
	conn := ttE2ELeakListen(t, network, local)
	payload := []byte("leak-" + network)
	send := func() {
		if _, err := conn.WriteTo(payload, target); err != nil {
			t.Logf("send to %s: %v", target, err)
		}
	}
	// The first datagrams of a flow may be lost while the capture learns it, as a fresh IPv6 address may stay
	// tentative: wait for the first that goes through the rule.
	before := proxy.count(target)
	deadline := time.Now().Add(15 * time.Second)
	for proxy.count(target) == before {
		if time.Now().After(deadline) {
			t.Fatalf("leak: no datagram from %s to %s went through the rule; proxy saw %s", conn.LocalAddr(), target, proxy.summary())
		}
		send()
		time.Sleep(300 * time.Millisecond)
	}
	// From then on, every datagram does.
	time.Sleep(500 * time.Millisecond)
	before = proxy.count(target)
	for range ttE2ELeakSends {
		send()
		time.Sleep(100 * time.Millisecond)
	}
	wait := time.Now().Add(5 * time.Second)
	for proxy.count(target)-before < ttE2ELeakSends && time.Now().Before(wait) {
		time.Sleep(100 * time.Millisecond)
	}
	if got := proxy.count(target) - before; got != ttE2ELeakSends {
		t.Fatalf("leak: %d of %d datagrams from %s to %s went through the rule; proxy saw %s", got, ttE2ELeakSends, conn.LocalAddr(), target, proxy.summary())
	}
	if !ttE2EUDPSendAndRead(t, conn, target, string(payload)) && !ttE2EUDPSendAndRead(t, conn, target, string(payload)) {
		t.Errorf("the datagrams from %s went through the rule, but no echo came back from %s; proxy saw %s", conn.LocalAddr(), target, proxy.summary())
	}
	t.Logf("%d datagrams from %s to %s through the rule", ttE2ELeakSends, conn.LocalAddr(), target)
}

// ttE2ELeakDNSUDP sends ttE2ELeakSends queries, each of a name of its own, to target from one socket and fails unless
// each is answered with ttE2ELeakAnswer, which only the rule's proxy answers: a query that left past the rule gets
// another answer, or none.
func ttE2ELeakDNSUDP(t *testing.T, proxy *ttE2ESOCKS5, network string, local netip.Addr, target *net.UDPAddr) {
	t.Helper()
	conn := ttE2ELeakListen(t, network, local)
	buf := make([]byte, 1500)
	for n := 1; n <= ttE2ELeakSends; n++ {
		query := ttE2EDNSQuery(t, n)
		// The first query may be lost while the capture learns the flow; every one may be asked again.
		wait := 5 * time.Second
		if n == 1 {
			wait = 15 * time.Second
		}
		deadline := time.Now().Add(wait)
		for answered := false; !answered; {
			if time.Now().After(deadline) {
				t.Fatalf("leak: query %d from %s to %s got no answer through the rule; proxy saw %s", n, conn.LocalAddr(), target, proxy.summary())
			}
			if _, err := conn.WriteTo(query, target); err != nil {
				t.Logf("send to %s: %v", target, err)
			}
			conn.SetReadDeadline(time.Now().Add(time.Second))
			for {
				size, _, err := conn.ReadFrom(buf)
				if err != nil {
					break
				}
				if ttE2EDNSCheckAnswer(t, buf[:size], n, conn.LocalAddr(), target) {
					answered = true
					break
				}
			}
		}
	}
	t.Logf("%d queries from %s to %s answered through the rule", ttE2ELeakSends, conn.LocalAddr(), target)
}

// ttE2ELeakDNSTCP sends a query over TCP to target and fails unless it is answered with ttE2ELeakAnswer.
func ttE2ELeakDNSTCP(t *testing.T, proxy *ttE2ESOCKS5, network string, local netip.Addr, target *net.UDPAddr) {
	t.Helper()
	dialer := ttE2ELeakDialer(local)
	deadline := time.Now().Add(15 * time.Second)
	for attempts := 1; ; attempts++ {
		if conn, err := dialer.Dial(network, target.String()); err == nil {
			conn.SetDeadline(time.Now().Add(3 * time.Second))
			query := ttE2EDNSQuery(t, attempts)
			conn.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(query))), query...))
			answer, err := ttE2EReadDNSTCP(conn)
			conn.Close()
			if err == nil && ttE2EDNSCheckAnswer(t, answer, attempts, dialer.LocalAddr, target) {
				t.Logf("%s query from %v to %s answered through the rule after %d attempts", network, dialer.LocalAddr, target, attempts)
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("leak: %s query from %v to %s got no answer through the rule after %d attempts; proxy saw %s", network, dialer.LocalAddr, target, attempts, proxy.summary())
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// ttE2EDNSCheckAnswer reports whether answer answers query n; it fails the test at once when that answer is not
// ttE2ELeakAnswer, as the query then left past the rule.
func ttE2EDNSCheckAnswer(t *testing.T, answer []byte, n int, from net.Addr, target *net.UDPAddr) bool {
	t.Helper()
	var parser dnsmessage.Parser
	header, err := parser.Start(answer)
	if err != nil || !header.Response || header.ID != uint16(n) {
		return false
	}
	parser.SkipAllQuestions()
	for {
		resource, err := parser.Answer()
		if err != nil {
			break
		}
		if a, ok := resource.Body.(*dnsmessage.AResource); ok && netip.AddrFrom4(a.A) == ttE2ELeakAnswer {
			return true
		}
	}
	t.Fatalf("leak: query %d from %v to %s was answered past the rule (rcode %v)", n, from, target, header.RCode)
	return false
}

// ttE2ELeakAnswer is the address the rule's proxy answers every query with.
var ttE2ELeakAnswer = netip.MustParseAddr("192.0.2.53")

// ttE2EDNSAnswer answers query with ttE2ELeakAnswer; nil when it is no query.
func ttE2EDNSAnswer(query []byte) []byte {
	return ttE2EDNSAnswerWith(query, ttE2ELeakAnswer)
}

// ttE2EDNSAnswerWith answers query with addr, an IPv4 address, to a query of A, and no address to the others; nil
// when it is no query.
func ttE2EDNSAnswerWith(query []byte, addr netip.Addr) []byte {
	var parser dnsmessage.Parser
	header, err := parser.Start(query)
	if err != nil || header.Response {
		return nil
	}
	question, err := parser.Question()
	if err != nil {
		return nil
	}
	builder := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: header.ID, Response: true, RecursionDesired: header.RecursionDesired, RecursionAvailable: true})
	builder.StartQuestions()
	builder.Question(question)
	builder.StartAnswers()
	if question.Type == dnsmessage.TypeA {
		builder.AResource(dnsmessage.ResourceHeader{Name: question.Name, Class: dnsmessage.ClassINET, TTL: 1}, dnsmessage.AResource{A: addr.As4()})
	}
	answer, err := builder.Finish()
	if err != nil {
		return nil
	}
	return answer
}

// ttE2EReadDNSTCP reads one length-prefixed DNS message of conn.
func ttE2EReadDNSTCP(conn net.Conn) ([]byte, error) {
	var size [2]byte
	if _, err := io.ReadFull(conn, size[:]); err != nil {
		return nil, err
	}
	message := make([]byte, binary.BigEndian.Uint16(size[:]))
	_, err := io.ReadFull(conn, message)
	return message, err
}

// ttE2EDNSDialer is the forward dialer of the rule's proxy: it takes a CONNECT to port 53 to a loopback server that
// answers every query with ttE2ELeakAnswer, and the rest out of the capture of the app escape holds, once it holds
// one, see ttE2EEscape: the machine's own traffic, such as that of the CI runner, goes on working instead of being
// refused, which has its programs retry by the hundred and, on Windows, run out of the ports of loopback.
type ttE2EDNSDialer struct {
	server string
	escape *atomic.Pointer[Engine]
}

// ttE2EEscape dials out of the captures of app, as its own sockets do.
func ttE2EEscape(app *Engine) ttE2EDialer {
	base, _ := splitBase(&app.tproxyEscape, app.tunRoutes.load)
	return base
}

func ttStartE2EDNSDialer(t *testing.T) ttE2EDNSDialer {
	return ttE2EDNSDialer{server: ttStartE2EDNSServer(t, ttE2EDNSAnswer), escape: &atomic.Pointer[Engine]{}}
}

// ttStartE2EDNSServer serves DNS over TCP on loopback until t ends, answering each query with answer, and returns its
// address.
func ttStartE2EDNSServer(t *testing.T, answer func(query []byte) []byte) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				for {
					query, err := ttE2EReadDNSTCP(conn)
					if err != nil {
						return
					}
					reply := answer(query)
					if reply == nil {
						return
					}
					if _, err := conn.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(reply))), reply...)); err != nil {
						return
					}
				}
			}()
		}
	}()
	return ln.Addr().String()
}

func (d ttE2EDNSDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if _, port, _ := net.SplitHostPort(address); port != "53" {
		app := d.escape.Load()
		if app == nil {
			return nil, errors.New("the test proxy reaches nothing over TCP but DNS before the app runs")
		}
		return ttE2EEscape(app).DialContext(ctx, network, address)
	}
	var dialer net.Dialer
	return dialer.DialContext(ctx, "tcp", d.server)
}

// ttE2ELeakDialer dials from local, or from the default route when it is invalid.
func ttE2ELeakDialer(local netip.Addr) *net.Dialer {
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	if local.IsValid() {
		dialer.LocalAddr = &net.TCPAddr{IP: local.AsSlice()}
	}
	return dialer
}

// ttE2ELeakListen opens a UDP socket on local, or of the default route when it is invalid, closed when the test ends.
func ttE2ELeakListen(t *testing.T, network string, local netip.Addr) net.PacketConn {
	t.Helper()
	address := ":0"
	if local.IsValid() {
		address = net.JoinHostPort(local.String(), "0")
	}
	conn, err := net.ListenPacket(network, address)
	if err != nil {
		t.Fatalf("listen %s on %s: %v", network, address, err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// ttE2EConnects counts the CONNECTs of the proxy to address.
func ttE2EConnects(proxy *ttE2ESOCKS5, address string) int {
	proxy.mu.Lock()
	defer proxy.mu.Unlock()
	n := 0
	for _, connect := range proxy.connects {
		if connect == address {
			n++
		}
	}
	return n
}

// ttE2EDNSQuery is the A query n of a name of its own, so that no cache nor query in flight answers it.
func ttE2EDNSQuery(t *testing.T, n int) []byte {
	t.Helper()
	builder := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: uint16(n), RecursionDesired: true})
	if err := builder.StartQuestions(); err != nil {
		t.Fatal(err)
	}
	name := dnsmessage.MustNewName(fmt.Sprintf("leak-%d-%d.example.com.", time.Now().UnixNano(), n))
	if err := builder.Question(dnsmessage.Question{Name: name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}); err != nil {
		t.Fatal(err)
	}
	query, err := builder.Finish()
	if err != nil {
		t.Fatal(err)
	}
	return query
}

// ttE2EHasRoute reports whether the machine routes network to target, by the address a connected UDP socket takes.
func ttE2EHasRoute(network string, target *net.UDPAddr) bool {
	conn, err := net.DialUDP(network, nil, target)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// ttE2EPhysicalAddr is an address of the family of an interface of the machine that is up and neither the loopback,
// a point-to-point interface, such as a TUN, nor of the TUN's addresses, nor link-local, nor, for IPv6, unique local;
// invalid when there is none.
func ttE2EPhysicalAddr(t *testing.T, six bool) netip.Addr {
	t.Helper()
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatalf("interfaces: %v", err)
	}
	benchmark := netip.MustParsePrefix("198.18.0.0/15")
	unique := netip.MustParsePrefix("fc00::/7")
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			prefix, err := netip.ParsePrefix(a.String())
			if err != nil {
				continue
			}
			addr := prefix.Addr()
			if addr.Is4() == six || addr.IsLinkLocalUnicast() || benchmark.Contains(addr) || unique.Contains(addr) {
				continue
			}
			return addr
		}
	}
	return netip.Addr{}
}

// TestE2ETransparentRejectsDisabledFamily turns each family off in turn, with the presets that run the TPROXY entry, and
// connects over TCP to a public address of it: the packet filter, or the TUN under auto, must refuse the connection before it is made, so that
// an app falls back to the other family at once, rather than connecting to the relay of the TPROXY entry, which only
// then refuses it; and the proxy must see nothing of it.
func TestE2ETransparentRejectsDisabledFamily(t *testing.T) {
	ttE2EGate(t)
	if os.Getenv("JUMPWAY_TPROXY_E2E") != "1" {
		t.Skip("changes the host's packet filter rules as well; set JUMPWAY_TPROXY_E2E=1 to run")
	}
	previousProxy := setSystemProxy
	setSystemProxy = func(systemProxyWant) {}
	t.Cleanup(func() { setSystemProxy = previousProxy })
	previousNoProxy, previousOnlyProxy := chain.NoProxy, chain.OnlyProxy
	chain.NoProxy, chain.OnlyProxy = nil, nil
	t.Cleanup(func() { chain.NoProxy, chain.OnlyProxy = previousNoProxy, previousOnlyProxy })

	routed := map[string]bool{"4": ttE2EHasRoute("udp4", ttE2EUDPTarget4), "6": ttE2EHasRoute("udp6", ttE2EUDPTarget6)}
	targets := map[string]string{
		"4": net.JoinHostPort(ttE2EUDPTarget4.IP.String(), "443"),
		"6": net.JoinHostPort(ttE2EUDPTarget6.IP.String(), "443"),
	}
	for _, mode := range []string{config.CaptureTPROXY, config.CaptureAuto} {
		for _, family := range []string{"4", "6"} {
			t.Run(mode+"/ipv"+family+" off", func(t *testing.T) {
				if !routed[family] {
					t.Skipf("the machine has no IPv%s route of its own to connect over", family)
				}
				forward := ttStartE2EDNSDialer(t)
				proxy := ttStartE2ESOCKS5(t, forward, ttE2EUDPTarget4, ttE2EUDPTarget6)
				conf := &config.Config{
					Rules:   []config.Rule{ttTUNRule("e2e", 0)},
					Capture: config.Capture{Mode: mode},
					IP:      config.IP{DisableIPv4: family == "4", DisableIPv6: family == "6"},
				}
				conf.Rules[0].Forward.Way = []bridgeconfig.Node{{LB: []string{"socks5://" + proxy.addr}}}
				ttE2EVariant(t, conf)

				app := newTestApp(t, conf)
				forward.escape.Store(app)
				opener := &ttE2EOpener{}
				app.openTUN = opener.open
				app.runTPROXY = func(ctx context.Context, args []string, out io.Writer, _ tproxyelevated.RunFunc) error {
					return tproxyelevated.Run(ctx, nil, args, out, tunproxy.RunRelay)
				}
				watchdog := time.AfterFunc(2*time.Minute, func() {
					app.stop()
					opener.closeAll()
				})
				t.Cleanup(func() { watchdog.Stop() })
				ttStart(t, app)
				t.Cleanup(func() {
					if t.Failed() {
						t.Logf("on failure, proxy saw %s", proxy.summary())
						ttE2ELogPacketFilter(t, ttE2EUDPTarget4.IP.String(), ttE2EUDPTarget6.IP.String())
					}
				})
				app.selectTransparentProxy("e2e")
				ttE2EWaitStatus(t, app, opener, "the rule to run with the TPROXY entry", func(rule api.RuleStatus) bool {
					return rule.Running && rule.TProxy != ""
				})

				// The packet filter takes a moment to load the rules once the entry runs.
				deadline := time.Now().Add(15 * time.Second)
				for {
					start := time.Now()
					conn, err := net.DialTimeout("tcp"+family, targets[family], 6*time.Second)
					if conn != nil {
						// macOS reports an IPv6 connect done before the reset pf sends to its SYN lands, which
						// refuses the connection at its first read: as refused all the same, no byte gone.
						_ = conn.SetReadDeadline(time.Now().Add(time.Second))
						if _, rerr := conn.Read(make([]byte, 1)); rerr != nil && (errors.Is(rerr, syscall.ECONNREFUSED) || errors.Is(rerr, syscall.ENOTCONN) || errors.Is(rerr, syscall.ECONNRESET)) {
							err = rerr
						}
						conn.Close()
					}
					elapsed := time.Since(start)
					// Refused, as a port no socket listens on: not unreachable, nor timed out, and at once, IPv6 as
					// IPv4. Windows sends a SYN a reset refused twice more before it gives up, about 2s, as it does
					// to a closed port of its own.
					within := 800 * time.Millisecond
					if runtime.GOOS == "windows" {
						within = 4 * time.Second
					}
					if err != nil && elapsed < within && (strings.Contains(err.Error(), "refused") || errors.Is(err, syscall.ENOTCONN) || errors.Is(err, syscall.ECONNRESET)) {
						t.Logf("tcp%s to %s refused after %v (connect done %v): %v", family, targets[family], elapsed, conn != nil, err)
						break
					}
					if time.Now().After(deadline) {
						t.Fatalf("tcp%s to %s: connected %v, error %v after %v; want it refused at once", family, targets[family], conn != nil, err, elapsed)
					}
					time.Sleep(500 * time.Millisecond)
				}
				if seen := proxy.summary(); strings.Contains(seen, strings.Trim(targets[family], "[]")) || strings.Contains(seen, targets[family]) {
					t.Errorf("the proxy saw the connection of the disabled family: %s", seen)
				}
			})
		}
	}
}
