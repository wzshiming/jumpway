package processes

import (
	"net/netip"
	"sort"

	"github.com/wzshiming/jumpway/app/traffic"
)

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

// newListeners indexes the listening TCP sockets of the processes self. localIPs are this host's addresses.
func newListeners(self map[int32]bool, localIPs []netip.Addr, sockets []socket) listeners {
	l := listeners{exact: map[netip.AddrPort]bool{}, wildcard: map[uint16]bool{}, local: map[netip.Addr]bool{}}
	for _, ip := range localIPs {
		l.local[ip.Unmap()] = true
	}
	for _, s := range sockets {
		if self[s.pid] && s.proto == "tcp" && s.listening() {
			l.add(s.local)
		}
	}
	return l
}

func (l listeners) add(address netip.AddrPort) {
	if address.Addr().IsUnspecified() {
		l.wildcard[address.Port()] = true
	} else {
		l.exact[address] = true
	}
}

// clientIndex finds the rule connections a local socket belongs to.
type clientIndex struct {
	byAddr map[addrKey]traffic.LiveClient
	// udpPorts lists the UDP clients of each port, by ID, for a socket bound to an unspecified address.
	udpPorts map[uint16][]traffic.LiveClient
}

func newClientIndex(clients []traffic.LiveClient) clientIndex {
	index := clientIndex{byAddr: map[addrKey]traffic.LiveClient{}, udpPorts: map[uint16][]traffic.LiveClient{}}
	for _, client := range clients {
		network := client.Network
		if network != "udp" {
			network = "tcp"
		}
		key := addrKey{network, client.Client}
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
func (c clientIndex) lookup(s socket) (traffic.LiveClient, bool) {
	if client, ok := c.byAddr[addrKey{s.proto, s.local}]; ok {
		return client, true
	}
	if s.proto != "udp" || s.remote.IsValid() || !s.local.Addr().IsUnspecified() {
		return traffic.LiveClient{}, false
	}
	for _, client := range c.udpPorts[s.local.Port()] {
		// A socket bound to [::] is dual-stack: it also sends from IPv4 addresses.
		if s.family == 6 || client.Client.Addr().Is4() {
			return client, true
		}
	}
	return traffic.LiveClient{}, false
}
