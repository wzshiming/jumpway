package processes

import (
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"os"
	"reflect"
	"syscall"
	"testing"
	"time"

	gnet "github.com/shirou/gopsutil/v4/net"
	"github.com/wzshiming/jumpway/app/traffic"
)

type fakeSource []traffic.LiveClient

func (f fakeSource) LiveClients() []traffic.LiveClient { return f }

func (fakeSource) TUNAddresses() []netip.Addr { return nil }

func (fakeSource) Hosts(addrs []netip.Addr) []string { return make([]string, len(addrs)) }

// fakeRuntime is a runtime in a process, listening on nothing it hides.
type fakeRuntime int

func (f fakeRuntime) PID() int { return int(f) }

func (fakeRuntime) Listening() []netip.AddrPort { return nil }

func (fakeSource) Since() time.Time { return time.Time{} }

func tcp(pid int32, status, local, remote string) gnet.ConnectionStat {
	return stat(syscall.SOCK_STREAM, pid, status, local, remote)
}

func udp(pid int32, local, remote string) gnet.ConnectionStat {
	return stat(syscall.SOCK_DGRAM, pid, "NONE", local, remote)
}

func stat(kind uint32, pid int32, status, local, remote string) gnet.ConnectionStat {
	addr := func(text string) gnet.Addr {
		if text == "" {
			return gnet.Addr{}
		}
		host, port, err := net.SplitHostPort(text)
		if err != nil {
			panic(err)
		}
		var number uint32
		for _, c := range port {
			number = number*10 + uint32(c-'0')
		}
		return gnet.Addr{IP: host, Port: number}
	}
	family := uint32(syscall.AF_INET)
	if l := addr(local); net.ParseIP(l.IP) != nil && net.ParseIP(l.IP).To4() == nil {
		family = syscall.AF_INET6
	}
	return gnet.ConnectionStat{Family: family, Type: kind, Pid: pid, Status: status, Laddr: addr(local), Raddr: addr(remote)}
}

func TestReport(t *testing.T) {
	const self, curl, server = 100, 200, 300
	b := build{
		self: map[int32]bool{self: true},
		clients: []traffic.LiveClient{
			{ID: 7, Rule: "work", Client: netip.MustParseAddrPort("127.0.0.1:50001"), Target: "example.com:443"},
		},
		localIPs: []netip.Addr{netip.MustParseAddr("192.168.1.5")},
		info: func(pid int32) Info {
			return map[int32]Info{
				self:   {Name: "jumpway"},
				curl:   {Name: "curl", Exe: "/usr/bin/curl", User: "alice"},
				server: {Name: "nginx"},
			}[pid]
		},
	}
	stats := []gnet.ConnectionStat{
		// jumpway listens on loopback for one rule and on every address for another.
		tcp(self, "LISTEN", "127.0.0.1:1080", ""),
		tcp(self, "LISTEN", "0.0.0.0:1081", ""),
		tcp(self, "ESTABLISHED", "127.0.0.1:1080", "127.0.0.1:50001"),
		tcp(self, "ESTABLISHED", "10.0.0.2:40000", "203.0.113.9:22"),
		// curl: one proxied connection, one to jumpway not yet matched, one direct, one through the wildcard listener.
		tcp(curl, "ESTABLISHED", "127.0.0.1:50001", "127.0.0.1:1080"),
		tcp(curl, "ESTABLISHED", "127.0.0.1:50002", "127.0.0.1:1080"),
		tcp(curl, "ESTABLISHED", "10.0.0.2:50003", "198.51.100.7:443"),
		tcp(curl, "ESTABLISHED", "192.168.1.5:50004", "192.168.1.5:1081"),
		// Port 1081 elsewhere is not jumpway.
		tcp(curl, "SYN_SENT", "10.0.0.2:50005", "198.51.100.8:1081"),
		udp(curl, "0.0.0.0:5353", ""),
		udp(curl, "10.0.0.2:50006", "8.8.8.8:53"),
		// nginx: a listener and a loopback connection to another service.
		tcp(server, "LISTEN", "*:80", ""),
		tcp(server, "ESTABLISHED", "[::1]:50007", "[::1]:6379"),
		// Owners hidden from the caller, and TIME_WAIT, which no process owns.
		tcp(0, "ESTABLISHED", "10.0.0.2:50008", "198.51.100.9:443"),
		udp(0, "0.0.0.0:68", ""),
		tcp(0, "TIME_WAIT", "10.0.0.2:50009", "198.51.100.9:443"),
		// Unix sockets are ignored.
		{Family: syscall.AF_UNIX, Type: syscall.SOCK_STREAM, Pid: curl, Laddr: gnet.Addr{IP: "/run/x.sock"}},
	}
	report := b.report(stats)
	want := Report{
		Unattributed: 2,
		Processes: []Process{
			{PID: self, Name: "jumpway", Self: true, Counts: Counts{Listen: 2, Self: 2}, Sockets: []Socket{
				{Proto: "tcp", Family: 4, State: "LISTEN", Local: "0.0.0.0:1081", Route: RouteListen},
				{Proto: "tcp", Family: 4, State: "LISTEN", Local: "127.0.0.1:1080", Route: RouteListen},
				{Proto: "tcp", Family: 4, State: "ESTABLISHED", Local: "10.0.0.2:40000", Remote: "203.0.113.9:22", Route: RouteSelf},
				{Proto: "tcp", Family: 4, State: "ESTABLISHED", Local: "127.0.0.1:1080", Remote: "127.0.0.1:50001", Route: RouteSelf},
			}},
			{PID: curl, Name: "curl", Exe: "/usr/bin/curl", User: "alice", Counts: Counts{Proxied: 1, Jumpway: 2, Direct: 3, Listen: 1}, Sockets: []Socket{
				{Proto: "tcp", Family: 4, State: "ESTABLISHED", Local: "127.0.0.1:50001", Remote: "127.0.0.1:1080", Route: RouteProxied,
					Connection: &Connection{ID: 7, Rule: "work", Target: "example.com:443"}},
				{Proto: "tcp", Family: 4, State: "ESTABLISHED", Local: "127.0.0.1:50002", Remote: "127.0.0.1:1080", Route: RouteJumpway},
				{Proto: "tcp", Family: 4, State: "ESTABLISHED", Local: "192.168.1.5:50004", Remote: "192.168.1.5:1081", Route: RouteJumpway},
				{Proto: "tcp", Family: 4, State: "ESTABLISHED", Local: "10.0.0.2:50003", Remote: "198.51.100.7:443", Route: RouteDirect},
				{Proto: "tcp", Family: 4, State: "SYN_SENT", Local: "10.0.0.2:50005", Remote: "198.51.100.8:1081", Route: RouteDirect},
				{Proto: "udp", Family: 4, Local: "10.0.0.2:50006", Remote: "8.8.8.8:53", Route: RouteDirect},
				{Proto: "udp", Family: 4, Local: "0.0.0.0:5353", Route: RouteListen},
			}},
			{PID: server, Name: "nginx", Counts: Counts{Local: 1, Listen: 1}, Sockets: []Socket{
				{Proto: "tcp", Family: 6, State: "ESTABLISHED", Local: "[::1]:50007", Remote: "[::1]:6379", Route: RouteLocal},
				{Proto: "tcp", Family: 4, State: "LISTEN", Local: "0.0.0.0:80", Route: RouteListen},
			}},
		},
	}
	if !reflect.DeepEqual(report, want) {
		got, _ := json.MarshalIndent(report, "", "  ")
		expected, _ := json.MarshalIndent(want, "", "  ")
		t.Fatalf("report =\n%s\nwant\n%s", got, expected)
	}
}

func TestReportCapturedFlows(t *testing.T) {
	const self, browser, game = 100, 200, 300
	b := build{
		self: map[int32]bool{self: true},
		clients: []traffic.LiveClient{
			// Captured by the TUN entry: the client is the app's own socket on the TUN address.
			{ID: 1, Rule: "work", Network: "tcp", Client: netip.MustParseAddrPort("198.18.0.1:50001"), Target: "203.0.113.1:443"},
			// Captured by the TPROXY entry: the client is the app's socket on the LAN address.
			{ID: 2, Rule: "work", Network: "tcp", Client: netip.MustParseAddrPort("192.168.1.5:50002"), Target: "203.0.113.2:443"},
			{ID: 3, Rule: "work", Network: "udp", Client: netip.MustParseAddrPort("192.168.1.5:50003"), Target: "203.0.113.3:443"},
			// One unconnected socket on [::] sends two sessions; the oldest names it.
			{ID: 5, Rule: "work", Network: "udp", Client: netip.MustParseAddrPort("192.168.1.5:50004"), Target: "203.0.113.5:3478"},
			{ID: 4, Rule: "work", Network: "udp", Client: netip.MustParseAddrPort("192.168.1.5:50004"), Target: "203.0.113.4:3478"},
			// A TCP client of the same address as a UDP socket is not that socket.
			{ID: 6, Rule: "work", Network: "tcp", Client: netip.MustParseAddrPort("192.168.1.5:50005"), Target: "203.0.113.6:443"},
			// A client whose socket now talks to another peer, as after a port is reused.
			{ID: 7, Rule: "work", Network: "tcp", Client: netip.MustParseAddrPort("192.168.1.5:50006"), Target: "203.0.113.7:443"},
		},
		localIPs: []netip.Addr{netip.MustParseAddr("192.168.1.5")},
		info: func(pid int32) Info {
			return map[int32]Info{self: {Name: "jumpway"}, browser: {Name: "browser"}, game: {Name: "game"}}[pid]
		},
	}
	stats := []gnet.ConnectionStat{
		// The TPROXY entry accepts the captured connection as its target.
		tcp(self, "ESTABLISHED", "203.0.113.2:443", "192.168.1.5:50002"),
		tcp(browser, "ESTABLISHED", "198.18.0.1:50001", "203.0.113.1:443"),
		tcp(browser, "ESTABLISHED", "192.168.1.5:50002", "203.0.113.2:443"),
		udp(browser, "192.168.1.5:50003", "203.0.113.3:443"),
		udp(game, "[::]:50004", ""),
		udp(game, "0.0.0.0:50005", ""),
		tcp(game, "ESTABLISHED", "192.168.1.5:50006", "198.51.100.1:443"),
		tcp(game, "ESTABLISHED", "192.168.1.5:50007", "203.0.113.8:443"),
	}
	report := b.report(stats)
	want := Report{
		Processes: []Process{
			{PID: self, Name: "jumpway", Self: true, Counts: Counts{Self: 1}, Sockets: []Socket{
				{Proto: "tcp", Family: 4, State: "ESTABLISHED", Local: "203.0.113.2:443", Remote: "192.168.1.5:50002", Route: RouteSelf},
			}},
			{PID: browser, Name: "browser", Counts: Counts{Proxied: 3}, Sockets: []Socket{
				{Proto: "tcp", Family: 4, State: "ESTABLISHED", Local: "192.168.1.5:50002", Remote: "203.0.113.2:443", Route: RouteProxied,
					Connection: &Connection{ID: 2, Rule: "work", Target: "203.0.113.2:443"}},
				{Proto: "tcp", Family: 4, State: "ESTABLISHED", Local: "198.18.0.1:50001", Remote: "203.0.113.1:443", Route: RouteProxied,
					Connection: &Connection{ID: 1, Rule: "work", Target: "203.0.113.1:443"}},
				{Proto: "udp", Family: 4, Local: "192.168.1.5:50003", Remote: "203.0.113.3:443", Route: RouteProxied,
					Connection: &Connection{ID: 3, Rule: "work", Target: "203.0.113.3:443"}},
			}},
			{PID: game, Name: "game", Counts: Counts{Proxied: 1, Direct: 2, Listen: 1}, Sockets: []Socket{
				{Proto: "udp", Family: 6, Local: "[::]:50004", Route: RouteProxied,
					Connection: &Connection{ID: 4, Rule: "work", Target: "203.0.113.4:3478"}},
				{Proto: "tcp", Family: 4, State: "ESTABLISHED", Local: "192.168.1.5:50006", Remote: "198.51.100.1:443", Route: RouteDirect},
				{Proto: "tcp", Family: 4, State: "ESTABLISHED", Local: "192.168.1.5:50007", Remote: "203.0.113.8:443", Route: RouteDirect},
				{Proto: "udp", Family: 4, Local: "0.0.0.0:50005", Route: RouteListen},
			}},
		},
	}
	if !reflect.DeepEqual(report, want) {
		got, _ := json.MarshalIndent(report, "", "  ")
		expected, _ := json.MarshalIndent(want, "", "  ")
		t.Fatalf("report =\n%s\nwant\n%s", got, expected)
	}
}

func TestGetReusesRecentScan(t *testing.T) {
	now := time.Unix(1000, 0)
	scans, lookups := 0, 0
	created := int64(1)
	s := NewProcessesService(fakeSource{}, fakeRuntime(1))
	s.self = 1
	s.now = func() time.Time { return now }
	s.localIPs = func() []netip.Addr { return nil }
	s.connections = func(context.Context) ([]gnet.ConnectionStat, error) {
		scans++
		return []gnet.ConnectionStat{tcp(42, "ESTABLISHED", "10.0.0.2:1", "198.51.100.1:443")}, nil
	}
	s.lookup = func(_ context.Context, pid int32) (Info, int64) {
		lookups++
		return Info{Name: "app"}, created
	}
	s.createTime = func(context.Context, int32) int64 { return created }

	get := func() *Report {
		t.Helper()
		report, err := s.Get()
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	get()
	now = now.Add(reuse / 2)
	get()
	if scans != 1 || lookups != 1 {
		t.Fatalf("within %s: scans = %d, lookups = %d, want 1 and 1", reuse, scans, lookups)
	}
	now = now.Add(reuse)
	get()
	if scans != 2 || lookups != 1 {
		t.Fatalf("after %s: scans = %d, lookups = %d, want 2 and 1 (cached info)", reuse, scans, lookups)
	}
	// The PID now belongs to a new process.
	created = 2
	now = now.Add(reuse)
	if report := get(); scans != 3 || lookups != 2 || report.Processes[0].Name != "app" {
		t.Fatalf("after PID reuse: scans = %d, lookups = %d, report = %+v", scans, lookups, report)
	}
}

func TestGetSelf(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := net.Dial("tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	accepted, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer accepted.Close()

	report, err := NewProcessesService(fakeSource{}, fakeRuntime(os.Getpid())).Get()
	if err != nil {
		t.Skip("platform cannot list connections:", err)
	}
	var self *Process
	for i := range report.Processes {
		if report.Processes[i].PID == int32(os.Getpid()) {
			self = &report.Processes[i]
		}
	}
	if self == nil || !self.Self || self.Name == "" {
		t.Fatalf("own process = %+v, want it marked self with a name", self)
	}
	want := map[Socket]bool{
		{Proto: "tcp", Family: 4, State: "LISTEN", Local: listener.Addr().String(), Route: RouteListen}:                                         false,
		{Proto: "tcp", Family: 4, State: "ESTABLISHED", Local: client.LocalAddr().String(), Remote: listener.Addr().String(), Route: RouteSelf}: false,
	}
	for _, socket := range self.Sockets {
		if _, ok := want[socket]; ok {
			want[socket] = true
		}
	}
	for socket, found := range want {
		if !found {
			t.Errorf("missing %+v in %+v", socket, self.Sockets)
		}
	}
}

// TestReportOfARuntimeThatHides has the runtime run with administrator privileges, its sockets then those of no process
// this one sees.
func TestReportOfARuntimeThatHides(t *testing.T) {
	const self, browser = 100, 200
	b := build{
		self:     map[int32]bool{self: true, 101: true},
		rules:    []netip.AddrPort{netip.MustParseAddrPort("127.0.0.1:1080"), netip.MustParseAddrPort("[::]:1081")},
		localIPs: []netip.Addr{netip.MustParseAddr("192.168.1.5")},
		info:     func(pid int32) Info { return Info{} },
	}
	report := b.report([]gnet.ConnectionStat{
		// The runtime accepted a connection to the rule, and one it captured.
		tcp(0, "ESTABLISHED", "127.0.0.1:1080", "127.0.0.1:50001"),
		tcp(0, "ESTABLISHED", "203.0.113.2:443", "192.168.1.5:50002"),
		// Another hidden process serves the browser on this machine, which is no capture.
		tcp(0, "ESTABLISHED", "192.168.1.5:631", "192.168.1.5:50003"),
		tcp(browser, "ESTABLISHED", "127.0.0.1:50001", "127.0.0.1:1080"),
		tcp(browser, "ESTABLISHED", "192.168.1.5:50002", "203.0.113.2:443"),
		tcp(browser, "ESTABLISHED", "192.168.1.5:50003", "192.168.1.5:631"),
		tcp(browser, "ESTABLISHED", "192.168.1.5:50004", "203.0.113.3:443"),
	})
	if want := (Counts{Jumpway: 2, Direct: 1, Local: 1}); len(report.Processes) != 1 || report.Processes[0].Counts != want {
		t.Fatalf("report = %+v, want the browser with %+v", report, want)
	}
}
