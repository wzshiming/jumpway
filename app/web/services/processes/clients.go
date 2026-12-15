package processes

import (
	"net/netip"
	"sort"

	"github.com/wzshiming/jumpway/metrics"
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

// newListeners indexes the listening TCP sockets of process self. localIPs are this host's addresses.
func newListeners(self int32, localIPs []netip.Addr, sockets []socket) listeners {
	l := listeners{exact: map[netip.AddrPort]bool{}, wildcard: map[uint16]bool{}, local: map[netip.Addr]bool{}}
	for _, ip := range localIPs {
		l.local[ip.Unmap()] = true
	}
	for _, s := range sockets {
		if s.pid == self && s.proto == "tcp" && s.listening() {
			if s.local.Addr().IsUnspecified() {
				l.wildcard[s.local.Port()] = true
			} else {
				l.exact[s.local] = true
			}
		}
	}
	return l
}

// clientIndex finds the rule connections a local socket belongs to.
type clientIndex struct {
	byAddr map[addrKey]metrics.LiveClient
	// udpPorts lists the UDP clients of each port, by ID, for a socket bound to an unspecified address.
	udpPorts map[uint16][]metrics.LiveClient
}

func newClientIndex(clients []metrics.LiveClient) clientIndex {
	index := clientIndex{byAddr: map[addrKey]metrics.LiveClient{}, udpPorts: map[uint16][]metrics.LiveClient{}}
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
func (c clientIndex) lookup(s socket) (metrics.LiveClient, bool) {
	if client, ok := c.byAddr[addrKey{s.proto, s.local}]; ok {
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
