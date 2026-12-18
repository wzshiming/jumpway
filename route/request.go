package route

import (
	"context"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// Request is what is known of a connection as it is routed.
type Request struct {
	// Network is "tcp" or "udp".
	Network string
	// Domain is the domain the client asked for, in lower case without a trailing dot: the host it named, or the one
	// sniffing found; empty when only the address is known.
	Domain string
	// Addr is the address the client dialled, unmapped; invalid when only the domain is known.
	Addr netip.Addr
	// Port is the destination port.
	Port uint16
	// Source is where the client connects from; invalid when it is not known.
	Source netip.AddrPort
	// Protocol is the protocol sniffing told the connection by, as package sniff of netflow names them, "unknown" for
	// none of them; empty when the connection was not sniffed.
	Protocol string
	// Sniffed tells that the connection was sniffed, or cannot be: what the Request holds is all that will be known of
	// it, and no Condition answers Sniff.
	Sniffed bool

	// resolved tells that addrs holds the addresses of the destination, and located that locations holds their locations.
	resolved  bool
	addrs     []netip.Addr
	located   bool
	locations []Location
}

// NewRequest is the Request of a dial of network to address, a host:port whose host is a domain or an address. The
// domain of a host that is an address, and the rest, are for the caller to set.
func NewRequest(network, address string) Request {
	r := Request{Network: network}
	for _, family := range []string{"tcp", "udp"} {
		// tcp4, udp6 and the like.
		if strings.HasPrefix(network, family) {
			r.Network = family
		}
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	if n, err := strconv.ParseUint(port, 10, 16); err == nil {
		r.Port = uint16(n)
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		r.Addr = addr.Unmap().WithZone("")
	} else {
		r.Domain = NormalizeDomain(host)
	}
	return r
}

// NormalizeDomain is domain in lower case without a trailing dot, the form the conditions compare domains in.
func NormalizeDomain(domain string) string {
	return strings.ToLower(strings.TrimSuffix(domain, "."))
}

// Location is where an address is.
type Location struct {
	// Country is its ISO 3166-1 alpha-2 code in upper case, empty when unknown.
	Country string
	// ASN is the number of the autonomous system announcing it, 0 when unknown.
	ASN uint32
	// Private tells that the address is not routed on the Internet, and so has neither.
	Private bool
}

// Env is what the conditions ask that a connection does not tell itself. A nil func answers nothing: the conditions
// that need it match no connection.
type Env struct {
	// Resolve returns the addresses of a domain, for the conditions on addresses to match a connection to a domain by.
	Resolve func(ctx context.Context, domain string) ([]netip.Addr, error)
	// Locate returns where an address is.
	Locate func(ctx context.Context, addr netip.Addr) (Location, error)
	// List returns the list of a name as it is now, nil for a name that is no list. A list is a Condition kept outside
	// the routes: a Set of domains and networks, or what the format it was read in makes of it.
	List func(name string) Condition
}

// Addrs are the addresses of the destination: the one the client dialled, or else those its domain resolves to, asked
// of env once; none when they are not known.
func (r *Request) Addrs(ctx context.Context, env *Env) []netip.Addr {
	if r.resolved {
		return r.addrs
	}
	r.resolved = true
	switch {
	case r.Addr.IsValid():
		r.addrs = []netip.Addr{r.Addr}
	case r.Domain != "" && env != nil && env.Resolve != nil:
		addrs, _ := env.Resolve(ctx, r.Domain)
		for _, addr := range addrs {
			r.addrs = append(r.addrs, addr.Unmap().WithZone(""))
		}
	}
	return r.addrs
}

// Locations are where the addresses of the destination are, see Addrs, asked of env once; those env cannot tell are
// left out.
func (r *Request) Locations(ctx context.Context, env *Env) []Location {
	if r.located {
		return r.locations
	}
	r.located = true
	if env == nil || env.Locate == nil {
		return nil
	}
	for _, addr := range r.Addrs(ctx, env) {
		if location, err := env.Locate(ctx, addr); err == nil || location != (Location{}) {
			r.locations = append(r.locations, location)
		}
	}
	return r.locations
}
