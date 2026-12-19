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
	// SourceNetwork is the network of the socket of the client, tcp or udp, when it is not Network: a client of a
	// proxy listener asks its UDP over its TCP.
	SourceNetwork string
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
	// owned tells that process holds the process of the client.
	owned   bool
	process Process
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

// Process is a process of this machine, as Env.Process tells it.
type Process struct {
	// Name is the name of its executable, as curl or chrome.exe.
	Name string
	// Path is the whole path of its executable; empty when it cannot be told.
	Path string
}

// Env is what the conditions ask that a connection does not tell itself. A nil func answers nothing: the conditions
// that need it match no connection.
type Env struct {
	// Resolve returns the addresses of a domain, for the conditions on addresses to match a connection to a domain by.
	Resolve func(ctx context.Context, domain string) ([]netip.Addr, error)
	// Locate returns where an address is.
	Locate func(ctx context.Context, addr netip.Addr) (Location, error)
	// Process returns the process of this machine that opened a connection of network, tcp or udp, from source;
	// false for a connection of another machine, or whose process cannot be told.
	Process func(ctx context.Context, network string, source netip.AddrPort) (Process, bool)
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

// Process is the process of this machine that opened the connection, see Env.Process, asked of env once; false when it
// is not known.
func (r *Request) Process(ctx context.Context, env *Env) (Process, bool) {
	if !r.owned {
		r.owned = true
		if env != nil && env.Process != nil && r.Source.IsValid() {
			network := r.SourceNetwork
			if network == "" {
				network = r.Network
			}
			r.process, _ = env.Process(ctx, network, r.Source)
		}
	}
	return r.process, r.process != (Process{})
}

// Asked are the addresses of the destination and where they are, as far as a Condition asked for them, see Addrs and
// Locations: nil for what none did.
func (r *Request) Asked() ([]netip.Addr, []Location) {
	return r.addrs, r.locations
}
