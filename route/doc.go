// Package route decides which of the routes of a rule a connection takes, by what is known of the connection: its
// network, its destination, as a domain, an address or both, its port, its source and the protocol its client speaks.
//
// A route is a set of conditions, one per kind, each with the values it matches any of: a route matches a connection
// that every one of its conditions matches. An Expr puts such sets together, to any depth: the connections none of
// some match, those every one of them matches, and those one of them does. A Table, the routes of a rule in their order, gives a connection to the
// first route that matches it. The package does not know where a route leads: a Table tells the index of the route, and
// its caller, the engine, dials the connection there.
//
// # Kinds
//
// The kinds of conditions are registered by name, see Register, and a new one is one more Kind: nothing else of the
// package, of the config or of the engine names them. A Kind compiles the values a route lists into a Condition, which
// reads what it needs from the Request and, for what the connection itself does not tell, from the Env its caller
// provides: the addresses of a domain, the location of an address and the lists by name. A Request asks the Env at most
// once for each, when the first condition needs it, so that the routes before it decide without.
//
// The kinds the package registers itself are domain, ip, port, network, protocol, source, geoip, asn and list, see
// kinds.go.
//
// # Lists
//
// A list is a Condition kept outside the routes, which the kind list matches by its name through the Env: what holds
// it, package lists for the engine, reads it from a file or a download in one of its formats and may replace it at any
// time. Most are a Set, domains and networks held so that a lookup takes the same time however many there are; a format
// whose lists match by something else returns a Condition of its own.
//
// # Sniffing
//
// What a client asked for, its protocol and, when it dialled an address, its domain, is known only once its first
// bytes were read. A Condition that depends on them answers Sniff for a Request that was not sniffed yet, and the Table
// then gives no route: its caller sniffs the connection, where it can, and asks again, with Request.Sniffed set, which
// is final.
package route
