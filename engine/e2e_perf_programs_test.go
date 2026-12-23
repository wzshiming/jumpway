//go:build e2e && (darwin || linux || windows)

package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/process"
	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
)

// ttPerfProgram is a transparent proxy the performance is measured of, JumpWay among them: a binary that runs in a
// process of its own, with administrator privileges, and sends every flow it captures through the same SOCKS5 proxy on
// loopback. Each runs with its own defaults but for what it captures, which is the targets of the test alone, see
// ttPerfCaptured: the rest of the machine's traffic, such as that of a CI runner with its server, goes on as before.
type ttPerfProgram struct {
	name, path string
	// command returns how to run variant with its files under dir, forwarding everything to proxy; the TUN takes an
	// IPv6 address as well with ipv6, as the system cannot give it one without IPv6.
	command func(t *testing.T, dir string, variant ttPerfVariant, proxy string, ipv6 bool) ttPerfCommand
}

// ttPerfCommand is how to run a program: its args, what it adds to the environment, and ready, unless nil, which tells
// why it does not capture yet.
type ttPerfCommand struct {
	args, env []string
	ready     func() error
}

// ttPerfPrograms returns JumpWay, at JUMPWAY_E2E_PERF_JUMPWAY, and the programs it is compared with that are given,
// sing-box and mihomo, built with gVisor, at JUMPWAY_E2E_PERF_SINGBOX and JUMPWAY_E2E_PERF_MIHOMO.
func ttPerfPrograms(t *testing.T) (jumpway *ttPerfProgram, others []*ttPerfProgram) {
	t.Helper()
	path := os.Getenv("JUMPWAY_E2E_PERF_JUMPWAY")
	if path == "" {
		t.Fatal("set JUMPWAY_E2E_PERF_JUMPWAY to a build of ./cmd/jumpway, which the test runs in a process of its own")
	}
	jumpway = &ttPerfProgram{name: "jumpway", path: path, command: ttPerfJumpWay}
	if path := os.Getenv("JUMPWAY_E2E_PERF_SINGBOX"); path != "" {
		others = append(others, &ttPerfProgram{name: "sing-box", path: path, command: ttPerfSingBox})
	}
	if path := os.Getenv("JUMPWAY_E2E_PERF_MIHOMO"); path != "" {
		others = append(others, &ttPerfProgram{name: "mihomo", path: path, command: ttPerfMihomo})
	}
	return jumpway, others
}

// ttPerfCaptured are the targets of the test, the only destinations a program captures: the IPv6 one with ipv6 alone.
func ttPerfCaptured(ipv6 bool) []string {
	captured := []string{ttE2EUDPTarget4.IP.String() + "/32"}
	if ipv6 {
		captured = append(captured, ttE2EUDPTarget6.IP.String()+"/128")
	}
	return captured
}

// ttPerfJumpWayRules are defaults, the default rules of an entry, with those that capture everything narrowed to the
// set perf of the captured targets, and without those that capture the DNS queries to every server.
func ttPerfJumpWayRules(defaults []string) []string {
	var rules []string
	for _, rule := range defaults {
		switch rule {
		case "tcp", "udp":
			rule += "->@perf"
		case "tcp->53", "udp->53":
			continue
		}
		rules = append(rules, rule)
	}
	return rules
}

// ttPerfJumpWay runs JumpWay headless in a home of its own, with one rule that carries the transparent proxy. It
// is ready once the entries of the variant run, as its web API tells: with the preset auto the first of the two would
// otherwise answer for both.
func ttPerfJumpWay(t *testing.T, dir string, variant ttPerfVariant, proxy string, ipv6 bool) ttPerfCommand {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	web := ln.Addr().(*net.TCPAddr)
	ln.Close()

	tray := false
	conf := &config.Config{
		WebUI:   config.Address{Host: web.IP.String(), Port: uint32(web.Port)},
		Rules:   []config.Rule{ttTUNRule("perf", 0)},
		Capture: config.Capture{Rule: "perf", Mode: variant.mode},
		Tray:    &tray,
	}
	conf.Rules[0].Forward.Way = []bridgeconfig.Node{{LB: []string{"socks5://" + proxy}}}
	conf.TUN.Stack = variant.stack
	conf.TPROXY.Backend = variant.backend
	captured := map[string][]string{"perf": ttPerfCaptured(ipv6)}
	conf.TUN.Rules, conf.TUN.Sets = ttPerfJumpWayRules(config.TUNDefaultRules(variant.mode, nil)), captured
	conf.TPROXY.Rules, conf.TPROXY.Sets = ttPerfJumpWayRules(config.TPROXYDefaultRules(variant.mode, conf.IP, nil)), captured
	if err := config.NewStore(filepath.Join(dir, ".jumpway")).Save(conf); err != nil {
		t.Fatal(err)
	}

	wantTUN, wantTPROXY := variant.mode != config.CaptureTPROXY, variant.mode != config.CaptureTUN
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	return ttPerfCommand{
		// The home of the user, by the name each system gives it.
		env: []string{"HOME=" + dir, "USERPROFILE=" + dir},
		ready: func() error {
			response, err := client.Get("http://" + web.String() + "/apis/configs/status")
			if err != nil {
				return err
			}
			defer response.Body.Close()
			var status api.Status
			if err := json.NewDecoder(response.Body).Decode(&status); err != nil {
				return err
			}
			if len(status.Rules) != 1 || !status.Rules[0].Running || (status.Rules[0].Tun != "") != wantTUN || (status.Rules[0].TProxy != "") != wantTPROXY {
				return fmt.Errorf("status %+v", status)
			}
			return nil
		},
	}
}

func ttPerfSingBox(t *testing.T, dir string, variant ttPerfVariant, proxy string, ipv6 bool) ttPerfCommand {
	host, port, _ := net.SplitHostPort(proxy)
	addresses := `"172.19.0.1/30"`
	if ipv6 {
		addresses += `, "fdfe:dcba:9876::1/126"`
	}
	file := ttPerfWriteConfig(t, dir, "sing-box.json", fmt.Sprintf(`{
  "log": {"level": "warn"},
  "inbounds": [{"type": "tun", "tag": "tun", "address": [%s], "auto_route": true, "route_address": [%s], "stack": %q}],
  "outbounds": [{"type": "socks", "tag": "proxy", "server": %q, "server_port": %s, "version": "5"}],
  "route": {"final": "proxy"}
}`, addresses, ttPerfQuotedList(ttPerfCaptured(ipv6)), variant.stack, host, port))
	return ttPerfCommand{args: []string{"run", "-c", file}}
}

func ttPerfMihomo(t *testing.T, dir string, variant ttPerfVariant, proxy string, ipv6 bool) ttPerfCommand {
	host, port, _ := net.SplitHostPort(proxy)
	inet6 := "\n  inet6-address: []"
	if ipv6 {
		inet6 = ""
	}
	file := ttPerfWriteConfig(t, dir, "config.yaml", fmt.Sprintf(`log-level: warning
ipv6: %t
tun:
  enable: true
  stack: %s
  auto-route: true
  route-address: [%s]
  auto-detect-interface: false%s
proxies:
  - {name: up, type: socks5, server: %s, port: %s, udp: true}
rules:
  - MATCH,up
`, ipv6, variant.stack, ttPerfQuotedList(ttPerfCaptured(ipv6)), inet6, host, port))
	return ttPerfCommand{args: []string{"-d", dir, "-f", file}}
}

func ttPerfQuotedList(values []string) string {
	return `"` + strings.Join(values, `", "`) + `"`
}

func ttPerfWriteConfig(t *testing.T, dir, name, content string) string {
	t.Helper()
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

// ttPerfStart runs the program of variant, forwarding everything to proxy, until the test ends, and waits until it is
// ready; ttPerfMeasure waits for its capture to answer. It returns the process, to measure what it uses.
func ttPerfStart(t *testing.T, variant ttPerfVariant, proxy string) *process.Process {
	t.Helper()
	dir := t.TempDir()
	command := variant.program.command(t, dir, variant, proxy, ttE2EHasRoute("udp6", ttE2EUDPTarget6))
	out := &ttPerfOutput{}
	cmd := exec.Command(variant.program.path, command.args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), command.env...)
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s: %v", variant, err)
	}
	// exited is closed once the program exited, with its error in waitErr.
	exited := make(chan struct{})
	var waitErr error
	go func() {
		waitErr = cmd.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		if runtime.GOOS == "windows" {
			cmd.Process.Kill()
		} else {
			cmd.Process.Signal(os.Interrupt)
		}
		select {
		case <-exited:
		case <-time.After(15 * time.Second):
			t.Errorf("%s did not exit within 15s of the interrupt", variant)
			cmd.Process.Kill()
			<-exited
		}
		if text := out.String(); text != "" {
			t.Logf("%s output:\n%s", variant, text)
		}
		// Its routes go with its TUN; give the system a moment before the next variant adds its own.
		time.Sleep(time.Second)
	})
	deadline := time.Now().Add(60 * time.Second)
	for command.ready != nil {
		err := command.ready()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited 60s for %s: %v", variant, err)
		}
		select {
		case <-exited:
			t.Fatalf("%s exited: %v", variant, waitErr)
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.Logf("%s runs, pid %d", variant, cmd.Process.Pid)
	running, err := process.NewProcess(int32(cmd.Process.Pid))
	if err != nil {
		t.Fatalf("%s: %v", variant, err)
	}
	return running
}

// ttPerfUsage is what a program uses while it is measured: its processor time, in user and system mode, and its
// resident memory. What the kernel does for it outside its process, such as the filtering of packets, is not in it.
type ttPerfUsage struct {
	process *process.Process
	// idle is the resident memory before the load, in bytes, zero until ttPerfUsage.settled.
	idle uint64
}

// ttPerfMemoryInterval is how often the resident memory is read for its peak: on macOS each takes a run of ps.
const ttPerfMemoryInterval = 250 * time.Millisecond

// cpu is the processor time the program has used, in seconds, zero for the baseline.
func (u *ttPerfUsage) cpu() (float64, error) {
	if u == nil {
		return 0, nil
	}
	times, err := u.process.Times()
	if err != nil {
		return 0, fmt.Errorf("processor time: %w", err)
	}
	return times.User + times.System, nil
}

// memory is the resident memory of the program, in bytes.
func (u *ttPerfUsage) memory() (uint64, error) {
	info, err := u.process.MemoryInfo()
	if err != nil {
		return 0, fmt.Errorf("resident memory: %w", err)
	}
	return info.RSS, nil
}

// settled takes the memory of the program that answers, but has carried nothing yet; once, whatever the family.
func (u *ttPerfUsage) settled() (err error) {
	if u == nil || u.idle != 0 {
		return nil
	}
	u.idle, err = u.memory()
	return err
}

// watchMemory reads the memory of the program until stop is called, which returns its peak.
func (u *ttPerfUsage) watchMemory() (stop func() uint64) {
	if u == nil {
		return func() uint64 { return 0 }
	}
	quit, done := make(chan struct{}), make(chan struct{})
	var peak uint64
	go func() {
		defer close(done)
		ticker := time.NewTicker(ttPerfMemoryInterval)
		defer ticker.Stop()
		for {
			if memory, err := u.memory(); err == nil {
				peak = max(peak, memory)
			}
			select {
			case <-quit:
				return
			case <-ticker.C:
			}
		}
	}()
	return sync.OnceValue(func() uint64 {
		close(quit)
		<-done
		return peak
	})
}

// ttPerfOutput keeps what a process writes to both of its streams.
type ttPerfOutput struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (out *ttPerfOutput) Write(p []byte) (int, error) {
	out.mu.Lock()
	defer out.mu.Unlock()
	return out.buf.Write(p)
}

func (out *ttPerfOutput) String() string {
	out.mu.Lock()
	defer out.mu.Unlock()
	return strings.TrimSpace(out.buf.String())
}
