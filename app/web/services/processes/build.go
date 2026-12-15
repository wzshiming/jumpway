package processes

import (
	"net/netip"
	"sort"

	gnet "github.com/shirou/gopsutil/v4/net"
	"github.com/wzshiming/jumpway/metrics"
)

// build makes one Report from a scan of the system's sockets.
type build struct {
	self     int32
	clients  []metrics.LiveClient
	localIPs []netip.Addr
	// tun are the TUN device's addresses: a socket bound to one is routed through the TUN.
	tun       []netip.Addr
	info      func(pid int32) Info
	listeners listeners
	// selfPeers are the peers of jumpway's own connected sockets. A connection the TPROXY entry
	// captured is accepted by jumpway, so its client's local address is the peer of one of them.
	selfPeers map[addrKey]bool
	tunAddrs  map[netip.Addr]bool
	// direct collects the direct sockets of the report that are connected to their peer.
	direct []direct
}

func (b *build) report(stats []gnet.ConnectionStat) Report {
	sockets, hidden := partition(stats)
	b.indexSelf(sockets)
	report := Report{Processes: b.groupByPID(sockets, newClientIndex(b.clients)), Unattributed: hidden}
	sortReport(&report)
	return report
}

// partition parses the sockets whose owner is visible, and counts those whose owner is hidden.
func partition(stats []gnet.ConnectionStat) (sockets []socket, hidden int) {
	for _, stat := range stats {
		if unattributed(stat) {
			hidden++
			continue
		}
		if s, ok := parseSocket(stat); ok && s.pid != 0 {
			sockets = append(sockets, s)
		}
	}
	return sockets, hidden
}

// indexSelf records what jumpway's own sockets and TUN addresses tell about the others:
// its listeners, its connections' peers and the TUN addresses.
func (b *build) indexSelf(sockets []socket) {
	b.listeners = newListeners(b.self, b.localIPs, sockets)
	b.selfPeers = make(map[addrKey]bool)
	for _, s := range sockets {
		if s.pid == b.self && s.remote.IsValid() {
			b.selfPeers[addrKey{s.proto, s.remote}] = true
		}
	}
	b.tunAddrs = make(map[netip.Addr]bool, len(b.tun))
	for _, ip := range b.tun {
		b.tunAddrs[ip.Unmap()] = true
	}
}

// groupByPID routes each socket and lists them by process, in no particular order. It collects
// the observable direct sockets in b.direct.
func (b *build) groupByPID(sockets []socket, clients clientIndex) []Process {
	byPID := make(map[int32]*Process)
	for _, s := range sockets {
		process := byPID[s.pid]
		if process == nil {
			info := b.info(s.pid)
			process = &Process{PID: s.pid, Name: info.Name, Exe: info.Exe, User: info.User, Self: s.pid == b.self}
			byPID[s.pid] = process
		}
		entry := Socket{Proto: s.proto, Family: s.family, State: s.state, Local: s.local.String()}
		if s.remote.IsValid() {
			entry.Remote = s.remote.String()
		}
		entry.Route, entry.Connection = b.route(s, clients)
		if entry.Route == RouteDirect && observable(s) {
			b.direct = append(b.direct, direct{socket: s, name: process.Name})
		}
		process.Counts.add(entry.Route)
		process.Sockets = append(process.Sockets, entry)
	}
	processes := make([]Process, 0, len(byPID))
	for _, process := range byPID {
		processes = append(processes, *process)
	}
	return processes
}

// sortReport orders each process's sockets by route, then address, and puts jumpway first, then
// the processes by name and PID.
func sortReport(report *Report) {
	for _, process := range report.Processes {
		sort.SliceStable(process.Sockets, func(i, j int) bool {
			a, b := process.Sockets[i], process.Sockets[j]
			if a.Route != b.Route {
				return routeOrder[a.Route] < routeOrder[b.Route]
			}
			if a.Proto != b.Proto {
				return a.Proto < b.Proto
			}
			if a.Local != b.Local {
				return a.Local < b.Local
			}
			return a.Remote < b.Remote
		})
	}
	sort.Slice(report.Processes, func(i, j int) bool {
		a, b := report.Processes[i], report.Processes[j]
		if a.Self != b.Self {
			return a.Self
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.PID < b.PID
	})
}
