//go:build e2e && (darwin || linux || windows)

package engine

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/socks5"
)

// The commands the perf sink takes as the first byte of a TCP connection.
const (
	ttPerfPing     = 'p' // answers one byte and closes
	ttPerfDownload = 'd' // followed by a size of 8 bytes: sends that many bytes and closes
	ttPerfUpload   = 'u' // reads until the client closes its side, then answers one byte
)

const (
	ttPerfConnects     = 200
	ttPerfBulk         = 128 << 20
	ttPerfBulkRounds   = 3
	ttPerfUDPPings     = 500
	ttPerfUDPSize      = 1200
	ttPerfUDPWindow    = 64
	ttPerfUDPDuration  = 2 * time.Second
	ttPerfUDPPingWait  = time.Second
	ttPerfReadyTimeout = 20 * time.Second
)

// ttPerfVariant is one way to run a program: its TUN stack and, for JumpWay, the mode of its transparent proxy with the
// TPROXY backend it uses. The baseline runs none, and measures the sink over loopback, the ceiling of every other.
type ttPerfVariant struct {
	program              *ttPerfProgram
	mode, stack, backend string
}

func (v ttPerfVariant) String() string {
	if v.program == nil {
		return "loopback"
	}
	parts := []string{v.program.name}
	for _, part := range []string{v.mode, v.stack, v.backend} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "/")
}

// ttPerfVariants returns the baseline, every mode of JumpWay with every TUN stack and TPROXY backend it can run on this
// system, and the programs it is compared with, with every stack of their TUN.
func ttPerfVariants(t *testing.T) []ttPerfVariant {
	t.Helper()
	jumpway, others := ttPerfPrograms(t)
	stacks := []string{config.TUNStackGVisor, config.TUNStackMixed}
	var backends []string
	switch runtime.GOOS {
	case "linux":
		backends = []string{"iptables", "nftables"}
	case "darwin":
		backends = []string{"pf"}
	case "windows":
		backends = []string{"windivert"}
	}
	variants := []ttPerfVariant{{}}
	for _, stack := range stacks {
		variants = append(variants, ttPerfVariant{program: jumpway, mode: config.CaptureTUN, stack: stack})
	}
	for _, backend := range backends {
		variants = append(variants, ttPerfVariant{program: jumpway, mode: config.CaptureTPROXY, backend: backend})
	}
	for _, stack := range stacks {
		for _, backend := range backends {
			variants = append(variants, ttPerfVariant{program: jumpway, mode: config.CaptureAuto, stack: stack, backend: backend})
		}
	}
	for _, program := range others {
		for _, stack := range []string{"system", "gvisor", "mixed"} {
			variants = append(variants, ttPerfVariant{program: program, stack: stack})
		}
	}
	return variants
}

// ttPerfResult is what one variant measured over one family.
type ttPerfResult struct {
	variant, family string
	// connectP50, connectP99: from the dial to the first byte of the answer, for a new connection.
	connectP50, connectP99 time.Duration
	// download, upload: MB/s over one connection, the median of the rounds.
	download, upload float64
	// udpP50, udpP99: the round trip of a datagram; udpLost the pings with no answer.
	udpP50, udpP99 time.Duration
	udpLost        int
	// udpRate: MB/s of datagrams answered with a window of them in flight; udpLoss the share of those never answered.
	udpRate, udpLoss float64
	// cpuDownload, cpuUpload, cpuUDP: the processor time of the program for a GB of each, in seconds.
	cpuDownload, cpuUpload, cpuUDP float64
	// memoryIdle, memoryPeak: the resident memory of the program before any load and the most under it, in bytes.
	memoryIdle, memoryPeak uint64
	err                    string
}

// TestE2EPerfTransparent measures the transparent proxy in each mode, with each TUN stack and TPROXY backend, beside
// other programs, see ttPerfPrograms: the time to the first byte of a new TCP connection, the TCP throughput both ways,
// and the round trip and the throughput of UDP, over IPv4 and IPv6, with the processor time and the memory the program
// takes for it. Each program runs in a process of its own; the test
// is the client, and serves a SOCKS5 proxy on loopback every flow goes through, which answers every target from a sink
// of its own: what differs between the variants is the capture alone. The baseline measures the sink over loopback with
// nothing in between. The results are logged as a table, and written to JUMPWAY_E2E_PERF_OUT as Markdown when it is
// set. Run with JUMPWAY_E2E_PERF=1 and JUMPWAY_E2E_PERF_JUMPWAY, in a build without -race, which slows the client and
// the proxy down.
func TestE2EPerfTransparent(t *testing.T) {
	ttE2EGate(t)
	if os.Getenv("JUMPWAY_TPROXY_E2E") != "1" || os.Getenv("JUMPWAY_E2E_PERF") != "1" {
		t.Skip("measures every mode, changing the host's packet filter rules as well; set JUMPWAY_TPROXY_E2E=1 and JUMPWAY_E2E_PERF=1 to run")
	}
	routed := map[string]bool{"4": ttE2EHasRoute("udp4", ttE2EUDPTarget4), "6": ttE2EHasRoute("udp6", ttE2EUDPTarget6)}
	sink := ttStartPerfSink(t)
	proxy := ttStartPerfSOCKS5(t, sink)

	var results []ttPerfResult
	for _, variant := range ttPerfVariants(t) {
		t.Run(variant.String(), func(t *testing.T) {
			var usage *ttPerfUsage
			if variant.program != nil {
				usage = &ttPerfUsage{process: ttPerfStart(t, variant, proxy.addr)}
			}
			families := []string{"4", "6"}
			if variant.program == nil {
				// The sink listens on 127.0.0.1 alone: the baseline is one, over IPv4.
				families = []string{"4"}
			}
			for _, family := range families {
				if variant.program != nil && !routed[family] {
					t.Logf("IPv%s skipped: the machine has no route of it", family)
					continue
				}
				targets := ttPerfTargets(family)
				if variant.program == nil {
					targets = ttPerfTargets("loopback")
				}
				result := ttPerfMeasure(t, variant.String(), "IPv"+family, targets, usage)
				if result.err != "" {
					// What another program fails at is its own, and shows in the table; JumpWay must not fail.
					report := t.Errorf
					if variant.program != nil && variant.program.name != "jumpway" {
						report = t.Logf
					}
					report("%s over IPv%s: %s", variant, family, result.err)
				}
				results = append(results, result)
			}
		})
	}
	table := ttPerfTable(results)
	t.Logf("%s, %s/%s:\n%s", "transparent proxy performance", runtime.GOOS, runtime.GOARCH, table)
	if out := os.Getenv("JUMPWAY_E2E_PERF_OUT"); out != "" {
		text := fmt.Sprintf("### Transparent proxy performance (%s)\n\n%s\n", runtime.GOOS, table)
		if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
			t.Errorf("write %s: %v", out, err)
		}
	}
}

// ttPerfTargetSet is where a family's flows go: public addresses the capture takes, or the sink itself for the baseline.
type ttPerfTargetSet struct {
	tcp, udp string
}

func ttPerfTargets(family string) ttPerfTargetSet {
	switch family {
	case "4":
		return ttPerfTargetSet{tcp: net.JoinHostPort(ttE2EUDPTarget4.IP.String(), "443"), udp: ttE2EUDPTarget4.String()}
	case "6":
		return ttPerfTargetSet{tcp: net.JoinHostPort(ttE2EUDPTarget6.IP.String(), "443"), udp: ttE2EUDPTarget6.String()}
	}
	return ttPerfTargetSet{tcp: ttPerfSinkTCP, udp: ttPerfSinkUDP}
}

// The sink's addresses for the baseline, set by ttStartPerfSink.
var ttPerfSinkTCP, ttPerfSinkUDP string

// ttPerfMeasure measures one family of one variant, once the capture answers both TCP and UDP; usage is that of
// its program, nil for the baseline.
func ttPerfMeasure(t *testing.T, variant, family string, targets ttPerfTargetSet, usage *ttPerfUsage) ttPerfResult {
	t.Helper()
	result := ttPerfResult{variant: variant, family: family}
	network := "tcp"
	udpNetwork := "udp"
	if family == "IPv6" {
		network, udpNetwork = "tcp6", "udp6"
	} else if family == "IPv4" {
		network, udpNetwork = "tcp4", "udp4"
	}

	// The packet filter takes a moment to load its rules once the entry runs.
	deadline := time.Now().Add(ttPerfReadyTimeout)
	for {
		if _, err := ttPerfPingTCP(network, targets.tcp); err == nil {
			break
		} else if time.Now().After(deadline) {
			result.err = fmt.Sprintf("TCP to %s never answered: %v", targets.tcp, err)
			return result
		}
		time.Sleep(200 * time.Millisecond)
	}
	var udp net.Conn
	for {
		// A socket of each attempt: one connected before the capture may keep the route it was given then.
		conn, err := net.Dial(udpNetwork, targets.udp)
		if err == nil {
			if _, err = ttPerfPingUDP(conn, 0); err == nil {
				udp = conn
				break
			}
			conn.Close()
		}
		if time.Now().After(deadline) {
			result.err = fmt.Sprintf("UDP to %s never answered: %v", targets.udp, err)
			return result
		}
		time.Sleep(200 * time.Millisecond)
	}
	defer udp.Close()

	if err := usage.settled(); err != nil {
		result.err = err.Error()
		return result
	}
	peak := usage.watchMemory()
	defer peak()
	// cpuOf runs load and adds the processor time the program took for it to total.
	cpuOf := func(total *float64, load func() error) error {
		before, err := usage.cpu()
		if err != nil {
			return err
		}
		if err := load(); err != nil {
			return err
		}
		after, err := usage.cpu()
		*total += after - before
		return err
	}

	var connects []time.Duration
	for range ttPerfConnects {
		elapsed, err := ttPerfPingTCP(network, targets.tcp)
		if err != nil {
			result.err = fmt.Sprintf("TCP connect to %s: %v", targets.tcp, err)
			return result
		}
		connects = append(connects, elapsed)
	}
	result.connectP50, result.connectP99 = ttPerfPercentile(connects, 50), ttPerfPercentile(connects, 99)

	var downloads, uploads []float64
	for range ttPerfBulkRounds {
		var rate float64
		err := cpuOf(&result.cpuDownload, func() (err error) {
			rate, err = ttPerfDownloadTCP(network, targets.tcp, ttPerfBulk)
			return err
		})
		if err != nil {
			result.err = fmt.Sprintf("TCP download from %s: %v", targets.tcp, err)
			return result
		}
		downloads = append(downloads, rate)
		err = cpuOf(&result.cpuUpload, func() (err error) {
			rate, err = ttPerfUploadTCP(network, targets.tcp, ttPerfBulk)
			return err
		})
		if err != nil {
			result.err = fmt.Sprintf("TCP upload to %s: %v", targets.tcp, err)
			return result
		}
		uploads = append(uploads, rate)
	}
	result.download, result.upload = ttPerfMedian(downloads), ttPerfMedian(uploads)
	result.cpuDownload /= ttPerfBulkRounds * ttPerfBulk / 1e9
	result.cpuUpload /= ttPerfBulkRounds * ttPerfBulk / 1e9

	var rtts []time.Duration
	for i := range ttPerfUDPPings {
		rtt, err := ttPerfPingUDP(udp, uint32(i+1))
		if err != nil {
			result.udpLost++
			continue
		}
		rtts = append(rtts, rtt)
	}
	if len(rtts) > 0 {
		result.udpP50, result.udpP99 = ttPerfPercentile(rtts, 50), ttPerfPercentile(rtts, 99)
	}
	var echoed int64
	err := cpuOf(&result.cpuUDP, func() error {
		result.udpRate, result.udpLoss, echoed = ttPerfFloodUDP(udp)
		return nil
	})
	if err != nil {
		result.err = err.Error()
		return result
	}
	if echoed > 0 {
		result.cpuUDP /= float64(echoed) / 1e9
	}
	result.memoryPeak = peak()
	if usage != nil {
		result.memoryIdle = usage.idle
	}
	t.Logf("%s %s: connect p50 %v p99 %v; download %.0f MB/s, upload %.0f MB/s; UDP rtt p50 %v p99 %v, %d of %d lost; UDP %.1f MB/s, %.1f%% lost; CPU s/GB %.2f down, %.2f up, %.2f UDP; memory %d idle, %d peak",
		variant, family, result.connectP50, result.connectP99, result.download, result.upload, result.udpP50, result.udpP99, result.udpLost, ttPerfUDPPings, result.udpRate, result.udpLoss,
		result.cpuDownload, result.cpuUpload, result.cpuUDP, result.memoryIdle, result.memoryPeak)
	return result
}

// ttPerfPingTCP opens a connection and waits for the first byte of the answer.
func ttPerfPingTCP(network, target string) (time.Duration, error) {
	start := time.Now()
	conn, err := net.DialTimeout(network, target, 5*time.Second)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte{ttPerfPing}); err != nil {
		return 0, err
	}
	answer := make([]byte, 1)
	if _, err := io.ReadFull(conn, answer); err != nil {
		return 0, err
	}
	elapsed := time.Since(start)
	// The target itself answers a connection the capture missed.
	if answer[0] != 1 {
		return 0, fmt.Errorf("answered %#x, not by the sink", answer[0])
	}
	return elapsed, nil
}

// ttPerfDownloadTCP reads size bytes the sink sends, in MB/s.
func ttPerfDownloadTCP(network, target string, size int64) (float64, error) {
	conn, err := net.DialTimeout(network, target, 5*time.Second)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Minute))
	command := make([]byte, 9)
	command[0] = ttPerfDownload
	binary.BigEndian.PutUint64(command[1:], uint64(size))
	start := time.Now()
	if _, err := conn.Write(command); err != nil {
		return 0, err
	}
	n, err := io.CopyBuffer(io.Discard, conn, make([]byte, 256<<10))
	if err != nil {
		return 0, err
	}
	if n != size {
		return 0, fmt.Errorf("read %d bytes of %d", n, size)
	}
	return float64(size) / 1e6 / time.Since(start).Seconds(), nil
}

// ttPerfUploadTCP sends size bytes to the sink and waits for it to have read them all, in MB/s.
func ttPerfUploadTCP(network, target string, size int64) (float64, error) {
	conn, err := net.DialTimeout(network, target, 5*time.Second)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Minute))
	start := time.Now()
	if _, err := conn.Write([]byte{ttPerfUpload}); err != nil {
		return 0, err
	}
	buf := make([]byte, 256<<10)
	for sent := int64(0); sent < size; {
		chunk := buf[:min(int64(len(buf)), size-sent)]
		n, err := conn.Write(chunk)
		if err != nil {
			return 0, err
		}
		sent += int64(n)
	}
	if closer, ok := conn.(interface{ CloseWrite() error }); ok {
		if err := closer.CloseWrite(); err != nil {
			return 0, err
		}
	}
	if _, err := io.ReadFull(conn, make([]byte, 1)); err != nil {
		return 0, fmt.Errorf("no answer once the upload ended: %w", err)
	}
	return float64(size) / 1e6 / time.Since(start).Seconds(), nil
}

// ttPerfPingUDP sends a datagram carrying seq and waits for its echo, skipping late echoes of earlier ones.
func ttPerfPingUDP(conn net.Conn, seq uint32) (time.Duration, error) {
	payload := make([]byte, 64)
	binary.BigEndian.PutUint32(payload, seq)
	start := time.Now()
	if _, err := conn.Write(payload); err != nil {
		return 0, err
	}
	conn.SetReadDeadline(start.Add(ttPerfUDPPingWait))
	buf := make([]byte, 2048)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			return 0, err
		}
		if n >= 4 && binary.BigEndian.Uint32(buf) == seq {
			return time.Since(start), nil
		}
	}
}

// ttPerfFloodUDP keeps ttPerfUDPWindow datagrams in flight for ttPerfUDPDuration: the MB/s of those echoed, the
// share of those sent that never came back, and the bytes echoed.
func ttPerfFloodUDP(conn net.Conn) (rate, loss float64, echoed int64) {
	const flood = 1 << 31 // marks the datagrams of the flood apart from the pings
	var received atomic.Int64
	window := make(chan struct{}, ttPerfUDPWindow)
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 2048)
		for {
			conn.SetReadDeadline(time.Now().Add(ttPerfUDPPingWait))
			n, err := conn.Read(buf)
			if err != nil {
				return
			}
			if n == ttPerfUDPSize && binary.BigEndian.Uint32(buf)&flood != 0 {
				received.Add(1)
				select {
				case <-window:
				default:
				}
			}
		}
	}()
	payload := make([]byte, ttPerfUDPSize)
	var sent int64
	start := time.Now()
	for time.Since(start) < ttPerfUDPDuration {
		select {
		case window <- struct{}{}:
		case <-time.After(50 * time.Millisecond):
			// A datagram lost frees no slot: let one more go.
			select {
			case <-window:
			default:
			}
			continue
		}
		binary.BigEndian.PutUint32(payload, flood|uint32(sent))
		if _, err := conn.Write(payload); err != nil {
			break
		}
		sent++
	}
	elapsed := time.Since(start)
	<-done
	got := received.Load()
	if sent > 0 {
		loss = 100 * float64(sent-got) / float64(sent)
	}
	echoed = got * ttPerfUDPSize
	return float64(echoed) / 1e6 / elapsed.Seconds(), loss, echoed
}

func ttPerfPercentile(values []time.Duration, p int) time.Duration {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return sorted[min(len(sorted)-1, len(sorted)*p/100)]
}

func ttPerfMedian(values []float64) float64 {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return sorted[len(sorted)/2]
}

func ttPerfTable(results []ttPerfResult) string {
	var b strings.Builder
	b.WriteString("| variant | family | TCP connect p50 / p99 | TCP down MB/s | TCP up MB/s | UDP rtt p50 / p99 | UDP MB/s (loss) | CPU s/GB down / up / UDP | memory MB idle / peak |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|\n")
	round := func(d time.Duration) string {
		return d.Round(time.Microsecond).String()
	}
	for _, r := range results {
		if r.err != "" {
			fmt.Fprintf(&b, "| %s | %s | failed: %s | | | | | | |\n", r.variant, r.family, r.err)
			continue
		}
		lost := ""
		if r.udpLost > 0 {
			lost = fmt.Sprintf(", %d lost", r.udpLost)
		}
		usage := "| | |"
		if r.memoryIdle > 0 {
			usage = fmt.Sprintf("| %.2f / %.2f / %.2f | %.0f / %.0f |", r.cpuDownload, r.cpuUpload, r.cpuUDP, float64(r.memoryIdle)/1e6, float64(r.memoryPeak)/1e6)
		}
		fmt.Fprintf(&b, "| %s | %s | %s / %s | %.0f | %.0f | %s / %s%s | %.1f (%.1f%%) %s\n",
			r.variant, r.family, round(r.connectP50), round(r.connectP99), r.download, r.upload,
			round(r.udpP50), round(r.udpP99), lost, r.udpRate, r.udpLoss, usage)
	}
	return b.String()
}

// ttStartPerfSink serves the perf commands over TCP and echoes every datagram over UDP, on loopback.
func ttStartPerfSink(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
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
			go ttPerfServe(conn)
		}
	}()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 65536)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			pc.WriteTo(buf[:n], from)
		}
	}()
	ttPerfSinkTCP, ttPerfSinkUDP = ln.Addr().String(), pc.LocalAddr().String()
	return ln.Addr().String()
}

func ttPerfServe(conn net.Conn) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Minute))
	command := make([]byte, 1)
	if _, err := io.ReadFull(conn, command); err != nil {
		return
	}
	switch command[0] {
	case ttPerfPing:
		conn.Write([]byte{1})
	case ttPerfDownload:
		size := make([]byte, 8)
		if _, err := io.ReadFull(conn, size); err != nil {
			return
		}
		buf := make([]byte, 256<<10)
		for left := int64(binary.BigEndian.Uint64(size)); left > 0; {
			n, err := conn.Write(buf[:min(int64(len(buf)), left)])
			if err != nil {
				return
			}
			left -= int64(n)
		}
	case ttPerfUpload:
		if _, err := io.CopyBuffer(io.Discard, conn, make([]byte, 256<<10)); err != nil {
			return
		}
		conn.Write([]byte{1})
	}
}

// ttPerfSOCKS5 is a SOCKS5 proxy that connects every CONNECT to the sink, whatever its target, and echoes every
// datagram of an association from the target it was sent to.
type ttPerfSOCKS5 struct {
	addr string
}

func ttStartPerfSOCKS5(t *testing.T, sink string) *ttPerfSOCKS5 {
	t.Helper()
	server, err := socks5.NewSimpleServer("socks5://127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server.ProxyDial = func(ctx context.Context, network, address string) (net.Conn, error) {
		var dialer net.Dialer
		return dialer.DialContext(ctx, "tcp4", sink)
	}
	server.ProxyListenPacket = func(ctx context.Context, network, address string) (net.PacketConn, error) {
		return net.ListenPacket("udp4", "127.0.0.1:0")
	}
	server.ProxyOutgoingListenPacket = func(context.Context, string, string) (net.PacketConn, error) {
		return &ttPerfEchoConn{replies: make(chan ttDatagram, 4096), closed: make(chan struct{})}, nil
	}
	if err := server.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	return &ttPerfSOCKS5{addr: server.Address}
}

// ttPerfEchoConn is the target side of an association: every datagram written to a target comes back from it.
type ttPerfEchoConn struct {
	net.PacketConn
	replies chan ttDatagram
	closed  chan struct{}
	once    sync.Once
}

func (conn *ttPerfEchoConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	select {
	case conn.replies <- ttDatagram{payload: slices.Clone(p), source: addr}:
	case <-conn.closed:
		return 0, net.ErrClosed
	default:
	}
	return len(p), nil
}

func (conn *ttPerfEchoConn) ReadFrom(p []byte) (int, net.Addr, error) {
	select {
	case datagram := <-conn.replies:
		return copy(p, datagram.payload), datagram.source, nil
	case <-conn.closed:
		return 0, nil, net.ErrClosed
	}
}

func (conn *ttPerfEchoConn) Close() error {
	conn.once.Do(func() { close(conn.closed) })
	return nil
}

func (conn *ttPerfEchoConn) LocalAddr() net.Addr {
	return &net.UDPAddr{IP: net.IPv4zero}
}

func (conn *ttPerfEchoConn) SetDeadline(time.Time) error      { return nil }
func (conn *ttPerfEchoConn) SetReadDeadline(time.Time) error  { return nil }
func (conn *ttPerfEchoConn) SetWriteDeadline(time.Time) error { return nil }
