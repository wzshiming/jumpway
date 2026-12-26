package processes

import (
	"net/netip"

	"github.com/wzshiming/jumpway/app/traffic"
)

// routeOrder sorts a process's sockets by route.
var routeOrder = map[Route]int{RouteProxied: 0, RouteJumpway: 1, RouteDirect: 2, RouteLocal: 3, RouteListen: 4, RouteSelf: 5}

// matchesTarget reports whether client is the flow s carried to its target, as the TUN and TPROXY
// entries see it: a connected socket's peer is the target, when the target is an address.
func matchesTarget(s socket, client traffic.LiveClient) bool {
	if !s.remote.IsValid() {
		return true
	}
	target, err := netip.ParseAddrPort(client.Target)
	if err != nil {
		return true
	}
	return netip.AddrPortFrom(target.Addr().Unmap(), target.Port()) == s.remote
}

func proxied(client traffic.LiveClient) (Route, *Connection) {
	return RouteProxied, &Connection{ID: client.ID, Rule: client.Rule, Target: client.Target}
}

func (b *build) route(s socket, clients clientIndex) (Route, *Connection) {
	if !b.self[s.pid] && !(s.proto == "tcp" && s.listening()) {
		if client, ok := clients.lookup(s); ok && (s.proto == "tcp" && b.listeners.reaches(s.remote) || matchesTarget(s, client)) {
			return proxied(client)
		}
	}
	switch {
	case s.listening():
		return RouteListen, nil
	case b.self[s.pid]:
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
	return b.tunAddrs[s.local.Addr()] || b.selfPeers[addrKey{s.proto, s.local}]
}
