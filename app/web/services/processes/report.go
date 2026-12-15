package processes

import (
	"net/netip"
	"sort"
	"syscall"

	gnet "github.com/shirou/gopsutil/v4/net"
	"github.com/wzshiming/jumpway/metrics"
)

// Report lists the local processes that hold network sockets.
type Report struct {
	Processes []Process `json:"processes"`
	// Unattributed counts sockets whose owner is hidden from jumpway,
	// typically those of other users when it does not run as root or administrator.
	Unattributed int `json:"unattributed"`
}

// Process is one local process and its sockets.
type Process struct {
	PID  int32  `json:"pid"`
	Name string `json:"name"`
	Exe  string `json:"exe,omitempty"`
	User string `json:"user,omitempty"`
	// Self marks jumpway's own process.
	Self    bool     `json:"self,omitempty"`
	Counts  Counts   `json:"counts"`
	Sockets []Socket `json:"sockets"`
}

// Counts tallies a process's sockets by route.
type Counts struct {
	Proxied int `json:"proxied"`
	Jumpway int `json:"jumpway"`
	Direct  int `json:"direct"`
	Local   int `json:"local"`
	Listen  int `json:"listen"`
	Self    int `json:"self"`
}

// Route says how a socket's traffic reaches its peer.
type Route string

const (
	// RouteProxied is a rule's connection: one to a jumpway listener, or one the TUN or TPROXY
	// entry captured on its way to its target, matched by its local address.
	RouteProxied Route = "proxied"
	// RouteJumpway is a connection to a jumpway listener, or one the TUN or TPROXY entry captured, with
	// no matching rule connection, such as one to the web UI or one whose rule is still dialing its target.
	RouteJumpway Route = "jumpway"
	// RouteDirect is a connection to a non-loopback peer that bypasses jumpway.
	RouteDirect Route = "direct"
	// RouteLocal is a connection to another loopback service.
	RouteLocal Route = "local"
	// RouteListen is a listening TCP socket or an unconnected UDP socket no captured flow came from.
	RouteListen Route = "listen"
	// RouteSelf is a connection jumpway itself made or accepted.
	RouteSelf Route = "self"
)

// Socket is one TCP or UDP socket.
type Socket struct {
	Proto  string `json:"proto"`
	Family int    `json:"family"`
	State  string `json:"state,omitempty"`
	Local  string `json:"local"`
	Remote string `json:"remote,omitempty"`
	Route  Route  `json:"route"`
	// Connection is the rule connection a proxied socket belongs to.
	Connection *Connection `json:"connection,omitempty"`
}

// Connection identifies a rule's current connection, as listed by /stats.
type Connection struct {
	ID     uint64 `json:"id"`
	Rule   string `json:"rule"`
	Target string `json:"target"`
}

// Info describes a process beyond its PID.
type Info struct {
	Name string
	Exe  string
	User string
}

// socket is a parsed TCP or UDP socket with a visible owner.
type socket struct {
	pid    int32
	proto  string
	family int
	state  string
	local  netip.AddrPort
	remote netip.AddrPort
}

func parseSocket(stat gnet.ConnectionStat) (socket, bool) {
	s := socket{pid: stat.Pid, state: stat.Status}
	switch stat.Type {
	case syscall.SOCK_STREAM:
		s.proto = "tcp"
	case syscall.SOCK_DGRAM:
		s.proto = "udp"
		s.state = ""
	default:
		return socket{}, false
	}
	switch stat.Family {
	case syscall.AF_INET:
		s.family = 4
	case syscall.AF_INET6:
		s.family = 6
	default:
		return socket{}, false
	}
	s.local = parseAddr(stat.Laddr, s.family)
	s.remote = parseAddr(stat.Raddr, s.family)
	if s.state == "NONE" {
		s.state = ""
	}
	return s, s.local.IsValid()
}

// parseAddr reads an address, treating "*" and an empty IP as unspecified.
// It returns an invalid AddrPort for an unconnected peer.
func parseAddr(addr gnet.Addr, family int) netip.AddrPort {
	ip, err := netip.ParseAddr(addr.IP)
	if err != nil {
		if addr.IP != "" && addr.IP != "*" {
			return netip.AddrPort{}
		}
		ip = netip.IPv4Unspecified()
		if family == 6 {
			ip = netip.IPv6Unspecified()
		}
	}
	if ip.IsUnspecified() && addr.Port == 0 {
		return netip.AddrPort{}
	}
	return netip.AddrPortFrom(ip.Unmap().WithZone(""), uint16(addr.Port))
}

// unattributed reports whether a socket without a visible owner should be
// counted as hidden. TIME_WAIT sockets belong to no process.
func unattributed(stat gnet.ConnectionStat) bool {
	return stat.Pid == 0 && stat.Status != "TIME_WAIT" && (stat.Type == syscall.SOCK_STREAM || stat.Type == syscall.SOCK_DGRAM)
}

func (s socket) listening() bool {
	if s.proto == "tcp" {
		return s.state == "LISTEN"
	}
	return !s.remote.IsValid()
}

// listeners holds jumpway's own listening TCP addresses.
type listeners struct {
	exact map[netip.AddrPort]bool
	// wildcard holds the ports jumpway listens on at an unspecified address.
	wildcard map[uint16]bool
	// local holds this host's addresses, which reach a wildcard listener.
	local map[netip.Addr]bool
}

func (l listeners) reaches(remote netip.AddrPort) bool {
	if l.exact[remote] {
		return true
	}
	return l.wildcard[remote.Port()] && (remote.Addr().IsLoopback() || l.local[remote.Addr()])
}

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
	selfPeers map[clientKey]bool
	tunAddrs  map[netip.Addr]bool
	// direct collects the direct sockets of the report that are connected to their peer.
	direct []direct
}

func (b *build) report(stats []gnet.ConnectionStat) Report {
	report := Report{Processes: []Process{}}
	var sockets []socket
	for _, stat := range stats {
		if unattributed(stat) {
			report.Unattributed++
			continue
		}
		if s, ok := parseSocket(stat); ok && s.pid != 0 {
			sockets = append(sockets, s)
		}
	}

	b.listeners = listeners{exact: map[netip.AddrPort]bool{}, wildcard: map[uint16]bool{}, local: map[netip.Addr]bool{}}
	for _, ip := range b.localIPs {
		b.listeners.local[ip.Unmap()] = true
	}
	for _, s := range sockets {
		if s.pid == b.self && s.proto == "tcp" && s.listening() {
			if s.local.Addr().IsUnspecified() {
				b.listeners.wildcard[s.local.Port()] = true
			} else {
				b.listeners.exact[s.local] = true
			}
		}
	}
	b.selfPeers = make(map[clientKey]bool)
	for _, s := range sockets {
		if s.pid == b.self && s.remote.IsValid() {
			b.selfPeers[clientKey{s.proto, s.remote}] = true
		}
	}
	b.tunAddrs = make(map[netip.Addr]bool, len(b.tun))
	for _, ip := range b.tun {
		b.tunAddrs[ip.Unmap()] = true
	}
	clients := newClientIndex(b.clients)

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
		switch entry.Route {
		case RouteProxied:
			process.Counts.Proxied++
		case RouteJumpway:
			process.Counts.Jumpway++
		case RouteDirect:
			process.Counts.Direct++
		case RouteLocal:
			process.Counts.Local++
		case RouteListen:
			process.Counts.Listen++
		case RouteSelf:
			process.Counts.Self++
		}
		process.Sockets = append(process.Sockets, entry)
	}

	for _, process := range byPID {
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
		report.Processes = append(report.Processes, *process)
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
	return report
}

var routeOrder = map[Route]int{RouteProxied: 0, RouteJumpway: 1, RouteDirect: 2, RouteLocal: 3, RouteListen: 4, RouteSelf: 5}

// clientKey is the address a rule's client used on this machine, and its transport.
type clientKey struct {
	network string
	addr    netip.AddrPort
}

// clientIndex finds the rule connections a local socket belongs to.
type clientIndex struct {
	byAddr map[clientKey]metrics.LiveClient
	// udpPorts lists the UDP clients of each port, by ID, for a socket bound to an unspecified address.
	udpPorts map[uint16][]metrics.LiveClient
}

func newClientIndex(clients []metrics.LiveClient) clientIndex {
	index := clientIndex{byAddr: map[clientKey]metrics.LiveClient{}, udpPorts: map[uint16][]metrics.LiveClient{}}
	for _, client := range clients {
		network := client.Network
		if network != "udp" {
			network = "tcp"
		}
		key := clientKey{network, client.Client}
		if earlier, ok := index.byAddr[key]; !ok || client.ID < earlier.ID {
			index.byAddr[key] = client
		}
		if network == "udp" {
			index.udpPorts[client.Client.Port()] = append(index.udpPorts[client.Client.Port()], client)
		}
	}
	for _, clients := range index.udpPorts {
		sort.Slice(clients, func(i, j int) bool { return clients[i].ID < clients[j].ID })
	}
	return index
}

// lookup returns the client whose address is s's local address. An unconnected UDP socket sends a
// session per destination, so it gets the oldest; bound to an unspecified address, it matches a
// client of its port and family on any address.
func (c clientIndex) lookup(s socket) (metrics.LiveClient, bool) {
	if client, ok := c.byAddr[clientKey{s.proto, s.local}]; ok {
		return client, true
	}
	if s.proto != "udp" || s.remote.IsValid() || !s.local.Addr().IsUnspecified() {
		return metrics.LiveClient{}, false
	}
	for _, client := range c.udpPorts[s.local.Port()] {
		// A socket bound to [::] is dual-stack: it also sends from IPv4 addresses.
		if s.family == 6 || client.Client.Addr().Is4() {
			return client, true
		}
	}
	return metrics.LiveClient{}, false
}

// captured reports whether client is the flow s carried to its target, as the TUN and TPROXY
// entries see it: a connected socket's peer is the target, when the target is an address.
func captured(s socket, client metrics.LiveClient) bool {
	if !s.remote.IsValid() {
		return true
	}
	target, err := netip.ParseAddrPort(client.Target)
	if err != nil {
		return true
	}
	return netip.AddrPortFrom(target.Addr().Unmap(), target.Port()) == s.remote
}

func proxied(client metrics.LiveClient) (Route, *Connection) {
	return RouteProxied, &Connection{ID: client.ID, Rule: client.Rule, Target: client.Target}
}

func (b *build) route(s socket, clients clientIndex) (Route, *Connection) {
	if s.pid != b.self && !(s.proto == "tcp" && s.listening()) {
		if client, ok := clients.lookup(s); ok && (s.proto == "tcp" && b.listeners.reaches(s.remote) || captured(s, client)) {
			return proxied(client)
		}
	}
	switch {
	case s.listening():
		return RouteListen, nil
	case s.pid == b.self:
		return RouteSelf, nil
	case s.proto == "tcp" && b.listeners.reaches(s.remote):
		return RouteJumpway, nil
	case s.remote.Addr().IsLoopback() || b.listeners.local[s.remote.Addr()]:
		return RouteLocal, nil
	case b.captured(s):
		return RouteJumpway, nil
	default:
		return RouteDirect, nil
	}
}

// captured reports whether the TUN or TPROXY entry carries s, a connection to another machine,
// before or without a rule connection to match it: bound to a TUN address, or with a local
// address that is the peer of one of jumpway's own sockets.
func (b *build) captured(s socket) bool {
	return b.tunAddrs[s.local.Addr()] || b.selfPeers[clientKey{s.proto, s.local}]
}
