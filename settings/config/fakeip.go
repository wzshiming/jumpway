package config

// FakeIP has the TUN and TPROXY entries answer the A and AAAA queries they capture with addresses of their own, one per
// domain, taken from Ranges, instead of asking a server: a connection to such an address goes through the way to the
// domain itself, which the far side of the way resolves, and is decided by the rules of the entry by that domain, as if
// sniffed, and by its port, network and source; a rule that names destination addresses alone matches none of them. A
// connection the rules let through goes to an address of the domain that the dns servers answer, from this machine.
//
// The queries of a domain of Filter, of a domain of a single label, of a domain no_proxy names and of the host of a hop
// of a rule are answered by the servers, as without FakeIP. Only the queries the entry captures get fake addresses:
// those of a TUN go to a server its routes take, such as a public one, and not to one of the LAN it lets through.
type FakeIP struct {
	// Enabled answers the queries with fake addresses; without it the other fields are kept, and unused.
	Enabled bool `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	// Ranges are the networks the fake addresses are taken from, at most one per family, as 198.19.0.0/16; empty means
	// those of the runtime. Each address holds the domain it was last given to until it is given to another, the one
	// not asked for or connected to the longest; the smaller range bounds how many domains hold one at once, 65534
	// at most. A family without a range answers its queries with no address, as one ip leaves out does.
	Ranges []string `yaml:"ranges,omitempty" json:"ranges,omitempty"`
	// Filter are the domains answered by the servers, in the syntax of the domains of the rules: example.com, the domain
	// alone, *.example.com, those under it, and "*" for any characters, dots included; empty means that of the runtime.
	Filter []string `yaml:"filter,omitempty" json:"filter,omitempty"`
}
