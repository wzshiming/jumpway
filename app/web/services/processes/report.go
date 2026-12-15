package processes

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

// add counts one socket of route r.
func (c *Counts) add(r Route) {
	switch r {
	case RouteProxied:
		c.Proxied++
	case RouteJumpway:
		c.Jumpway++
	case RouteDirect:
		c.Direct++
	case RouteLocal:
		c.Local++
	case RouteListen:
		c.Listen++
	case RouteSelf:
		c.Self++
	}
}
