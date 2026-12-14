package geoip

import "net/netip"

// Scope says where an address can be reached from.
type Scope string

const (
	// ScopePublic is routed on the internet, and so has a location.
	ScopePublic Scope = "public"
	// ScopeLoopback is this machine: 127.0.0.0/8 and ::1.
	ScopeLoopback Scope = "loopback"
	// ScopePrivate is a local network: 10/8, 172.16/12, 192.168/16 and fc00::/7.
	ScopePrivate Scope = "private"
	// ScopeLinkLocal is the local link only: 169.254/16 and fe80::/10.
	ScopeLinkLocal Scope = "link-local"
	// ScopeShared is carrier-grade NAT space, 100.64/10 (RFC 6598).
	ScopeShared Scope = "shared"
	// ScopeMulticast is a multicast group.
	ScopeMulticast Scope = "multicast"
	// ScopeUnspecified is 0.0.0.0 or ::, any address.
	ScopeUnspecified Scope = "unspecified"
	// ScopeBroadcast is 255.0.0.0/8, including the limited broadcast 255.255.255.255.
	ScopeBroadcast Scope = "broadcast"
)

// sharedSpace is the carrier-grade NAT range of RFC 6598.
var sharedSpace = netip.MustParsePrefix("100.64.0.0/10")

// ScopeOf classifies addr; IPv4-mapped IPv6 addresses count as IPv4. It is empty for an invalid address.
func ScopeOf(addr netip.Addr) Scope {
	addr = addr.Unmap()
	switch {
	case !addr.IsValid():
		return ""
	case addr.IsUnspecified():
		return ScopeUnspecified
	case addr.IsLoopback():
		return ScopeLoopback
	case addr.IsMulticast():
		return ScopeMulticast
	case addr.IsLinkLocalUnicast():
		return ScopeLinkLocal
	case addr.IsPrivate():
		return ScopePrivate
	case sharedSpace.Contains(addr):
		return ScopeShared
	case addr.Is4() && addr.As4()[0] == 255:
		return ScopeBroadcast
	}
	return ScopePublic
}

// Public reports whether addr is routed on the internet, and so has a location.
func Public(addr netip.Addr) bool {
	return ScopeOf(addr) == ScopePublic
}
