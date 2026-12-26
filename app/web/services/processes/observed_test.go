package processes

import (
	"context"
	"encoding/json"
	"net/netip"
	"reflect"
	"testing"
	"time"

	gnet "github.com/shirou/gopsutil/v4/net"
)

func observedSocket(proto, state, local, remote, name string) direct {
	return direct{
		socket: socket{proto: proto, state: state, local: netip.MustParseAddrPort(local), remote: netip.MustParseAddrPort(remote)},
		name:   name,
	}
}

func TestObservedRecord(t *testing.T) {
	var o observed
	start := time.Unix(1000, 0)
	hosts := map[netip.Addr]string{netip.MustParseAddr("198.51.100.7"): "example.com"}
	host := func(addrs []netip.Addr) []string {
		names := make([]string, len(addrs))
		for i, addr := range addrs {
			names[i] = hosts[addr]
		}
		return names
	}

	o.record(start, time.Time{}, []direct{
		observedSocket("tcp", "ESTABLISHED", "10.0.0.2:50001", "198.51.100.7:443", "curl"),
		observedSocket("tcp", "ESTABLISHED", "10.0.0.2:50002", "198.51.100.7:443", "curl"),
		observedSocket("udp", "", "10.0.0.2:50003", "8.8.8.8:53", "dig"),
	}, host)

	// One socket lasts, one closes, a new one opens from another process, and 8.8.8.8:53 is gone.
	later := start.Add(2 * time.Second)
	o.record(later, time.Time{}, []direct{
		observedSocket("tcp", "ESTABLISHED", "10.0.0.2:50001", "198.51.100.7:443", "curl"),
		observedSocket("tcp", "ESTABLISHED", "10.0.0.2:50004", "198.51.100.7:443", "wget"),
		observedSocket("tcp", "ESTABLISHED", "[fd00::2]:50005", "[2001:db8::1]:22", "ssh"),
	}, host)

	got := o.report()
	want := ObservedReport{Targets: []ObservedTarget{
		{Network: "tcp", Address: "198.51.100.7:443", Host: "example.com", Processes: []string{"curl", "wget"}, Connections: 3, Open: 2, FirstSeen: start, LastSeen: later},
		{Network: "tcp", Address: "[2001:db8::1]:22", Processes: []string{"ssh"}, Connections: 1, Open: 1, FirstSeen: later, LastSeen: later},
		{Network: "udp", Address: "8.8.8.8:53", Processes: []string{"dig"}, Connections: 1, Open: 0, FirstSeen: start, LastSeen: start},
	}}
	if !reflect.DeepEqual(got, want) {
		gotJSON, _ := json.MarshalIndent(got, "", "  ")
		t.Fatalf("report:\n%s", gotJSON)
	}

	// Nothing open: the targets stay, with no open sockets.
	o.record(later.Add(time.Second), time.Time{}, nil, host)
	for _, target := range o.report().Targets {
		if target.Open != 0 {
			t.Errorf("%s open = %d, want 0", target.Address, target.Open)
		}
	}

	// Resetting the statistics clears the observed targets.
	o.record(later.Add(2*time.Second), start, nil, host)
	if targets := o.report().Targets; len(targets) != 0 {
		t.Errorf("targets after reset = %v, want none", targets)
	}
}

func TestObservedEvictsOldest(t *testing.T) {
	var o observed
	start := time.Unix(1000, 0)
	none := func(addrs []netip.Addr) []string { return make([]string, len(addrs)) }
	for i := 0; i < maxObserved; i++ {
		remote := netip.AddrPortFrom(netip.AddrFrom4([4]byte{10, 1, byte(i >> 8), byte(i)}), 443)
		s := direct{socket: socket{proto: "tcp", state: "ESTABLISHED", local: netip.MustParseAddrPort("10.0.0.2:1"), remote: remote}}
		o.record(start.Add(time.Duration(i)*time.Second), time.Time{}, []direct{s}, none)
	}
	o.record(start.Add(time.Hour), time.Time{}, []direct{observedSocket("tcp", "ESTABLISHED", "10.0.0.2:2", "192.0.2.1:443", "")}, none)
	report := o.report()
	if len(report.Targets) != maxObserved || report.Evicted != 1 {
		t.Fatalf("targets = %d, evicted = %d", len(report.Targets), report.Evicted)
	}
	for _, target := range report.Targets {
		if target.Address == "10.1.0.0:443" {
			t.Fatal("the oldest target was kept")
		}
	}
}

type observingSource struct {
	fakeSource
	tun []netip.Addr
}

func (s observingSource) TUNAddresses() []netip.Addr { return s.tun }

func TestGetTargets(t *testing.T) {
	const self, app = 100, 200
	source := observingSource{
		fakeSource: fakeSource{{ID: 1, Rule: "tun", Network: "tcp", Client: netip.MustParseAddrPort("198.18.0.1:50002"), Target: "203.0.113.5:443"}},
		tun:        []netip.Addr{netip.MustParseAddr("198.18.0.1")},
	}
	s := NewProcessesService(source, fakeRuntime(1))
	now := time.Unix(1000, 0)
	s.now = func() time.Time { return now }
	s.self = self
	s.localIPs = func() []netip.Addr {
		return []netip.Addr{netip.MustParseAddr("10.0.0.2"), netip.MustParseAddr("198.18.0.1")}
	}
	s.lookup = func(_ context.Context, pid int32) (Info, int64) {
		return Info{Name: map[int32]string{self: "jumpway", app: "app"}[pid]}, 1
	}
	s.createTime = func(context.Context, int32) int64 { return 1 }
	s.connections = func(context.Context) ([]gnet.ConnectionStat, error) {
		return []gnet.ConnectionStat{
			tcp(self, "ESTABLISHED", "10.0.0.2:40000", "203.0.113.9:443"),
			// Captured by the TUN with a rule connection, and one whose rule is still dialing.
			tcp(app, "ESTABLISHED", "198.18.0.1:50002", "203.0.113.5:443"),
			tcp(app, "ESTABLISHED", "198.18.0.1:50007", "203.0.113.6:443"),
			// Captured by the TPROXY: jumpway accepted it with the target as its local address.
			tcp(self, "ESTABLISHED", "203.0.113.7:443", "10.0.0.2:50008"),
			tcp(app, "ESTABLISHED", "10.0.0.2:50008", "203.0.113.7:443"),
			// A direct connection to an address a rule reaches too, one still dialing, one closing, and unconnected UDP.
			tcp(app, "ESTABLISHED", "10.0.0.2:50009", "203.0.113.5:443"),
			tcp(app, "ESTABLISHED", "10.0.0.2:50003", "198.51.100.7:443"),
			tcp(app, "SYN_SENT", "10.0.0.2:50004", "198.51.100.8:443"),
			tcp(app, "CLOSE_WAIT", "10.0.0.2:50005", "198.51.100.9:443"),
			udp(app, "0.0.0.0:5353", ""),
			udp(app, "10.0.0.2:50006", "192.0.2.53:53"),
		}, nil
	}
	report, err := s.GetTargets()
	if err != nil {
		t.Fatal(err)
	}
	processes, err := s.Get()
	if err != nil {
		t.Fatal(err)
	}
	routes := map[string]Route{}
	for _, process := range processes.Processes {
		for _, socket := range process.Sockets {
			if process.PID == app {
				routes[socket.Local] = socket.Route
			}
		}
	}
	for local, route := range map[string]Route{
		"198.18.0.1:50002": RouteProxied,
		"198.18.0.1:50007": RouteJumpway,
		"10.0.0.2:50008":   RouteJumpway,
		"10.0.0.2:50009":   RouteDirect,
	} {
		if routes[local] != route {
			t.Errorf("route of %s = %q, want %q", local, routes[local], route)
		}
	}
	want := []ObservedTarget{
		{Network: "tcp", Address: "198.51.100.7:443", Processes: []string{"app"}, Connections: 1, Open: 1, FirstSeen: now, LastSeen: now},
		{Network: "tcp", Address: "203.0.113.5:443", Processes: []string{"app"}, Connections: 1, Open: 1, FirstSeen: now, LastSeen: now},
		{Network: "udp", Address: "192.0.2.53:53", Processes: []string{"app"}, Connections: 1, Open: 1, FirstSeen: now, LastSeen: now},
	}
	if !reflect.DeepEqual(report.Targets, want) {
		got, _ := json.MarshalIndent(report.Targets, "", "  ")
		t.Fatalf("targets:\n%s", got)
	}
}
