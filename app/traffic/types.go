// Package traffic is the statistics of the rules, their connections and those the rules serve now, as the app tells them:
// a Source makes them of what the runtime does.
package traffic

import "net/netip"

// Snapshot is the statistics of every enabled rule, in configuration order.
type Snapshot struct {
	Since string      `json:"since"`
	Rules []RuleStats `json:"rules"`
}

// Summary is the totals of every enabled rule, in configuration order: a Snapshot without the hops, targets and live
// connections of the rules.
type Summary struct {
	Since string        `json:"since"`
	Rules []RuleSummary `json:"rules"`
}

// RuleSummary is a rule's own statistics.
type RuleSummary struct {
	Name  string `json:"name"`
	Stats Stats  `json:"stats"`
}

// Stats is the traffic and dial statistics of a rule, hop, URL, target or connection since the last reset.
type Stats struct {
	Up           int64   `json:"up"`
	Down         int64   `json:"down"`
	RateUp       int64   `json:"rate_up"`
	RateDown     int64   `json:"rate_down"`
	PeakRateUp   int64   `json:"peak_rate_up"`
	PeakRateDown int64   `json:"peak_rate_down"`
	Active       int64   `json:"active"`
	Total        int64   `json:"total"`
	Dials        int64   `json:"dials"`
	DialFailures int64   `json:"dial_failures"`
	LatencyMs    float64 `json:"latency_ms"`
	AvgLatencyMs float64 `json:"avg_latency_ms"`
	LastActive   string  `json:"last_active,omitempty"`
	LastUp       string  `json:"last_up,omitempty"`
	LastDown     string  `json:"last_down,omitempty"`
}

// RuleStats is a rule's statistics, with those of its hops, targets and live connections.
type RuleStats struct {
	Name           string       `json:"name"`
	Stats          Stats        `json:"stats"`
	Listen         []Hop        `json:"listen"`
	Forward        []Hop        `json:"forward"`
	Targets        []Target     `json:"targets"`
	Connections    []Connection `json:"connections"`
	TargetsEvicted int64        `json:"targets_evicted"`
	// Routes are the statistics of the connections by the routes of the forward way they took; see RouteStats.
	Routes []RouteStats `json:"routes"`
}

// RouteStats is the statistics of the connections that took one route of a rule's forward way, wherever they went
// after it, or matched none of the routes of one fork.
type RouteStats struct {
	// Path is what was taken at each fork on the way to the route, joined by dots: the index of a route, or * for
	// none of them. 2.0 is the first route of the fork after the way of the third, 2.* none of them, and * none of
	// the routes of the rule's own way.
	Path  string `json:"path"`
	Stats Stats  `json:"stats"`
}

// Hop is one hop of a rule's listen or forward way, with the statistics of each of its URLs. The forward hops are
// those of the way and, after them, those of the ways of its routes, as config.Forward.Tree lists them.
type Hop struct {
	Index int `json:"index"`
	// ParentIndex is the index of the hop this one is dialed through, -1 for this machine.
	ParentIndex int        `json:"parent_index"`
	Stats       Stats      `json:"stats"`
	URLs        []URLStats `json:"urls"`
}

// URLStats is the statistics of one redacted proxy URL of a hop.
type URLStats struct {
	URL   string `json:"url"`
	Stats Stats  `json:"stats"`
}

// Target is the statistics of the traffic of a rule to one address through one exit server.
type Target struct {
	// Network is the transport of the traffic to Address: tcp or udp.
	Network string `json:"network"`
	Address string `json:"address"`
	// Host is the name a DNS reply through the TUN last answered with Address's IP.
	Host  string `json:"host,omitempty"`
	Via   string `json:"via"`
	Stats Stats  `json:"stats"`
}

// Connection is a live connection or UDP session of a rule.
type Connection struct {
	ID uint64 `json:"id"`
	// Network is the transport the connection was dialed over, through the way or directly: tcp or udp.
	Network string   `json:"network"`
	Client  string   `json:"client,omitempty"`
	Process *Process `json:"process,omitempty"`
	Target  string   `json:"target"`
	// Host is the name a DNS reply through the TUN answered with Target's IP before the connection opened.
	Host string    `json:"host,omitempty"`
	Via  string    `json:"via"`
	Path []PathHop `json:"path"`
	// Route is the path of the routes of its rule's forward way it took, see RouteStats.Path; absent where the way
	// does not fork.
	Route   *string `json:"route,omitempty"`
	Started string  `json:"started"`
	Stats   Stats   `json:"stats"`
}

// PathHop is one hop of a connection's actual route, from the hop it leaves from back to the one this machine dials;
// Dialed is false when a cached transport was reused and URL was inferred (or unknown).
type PathHop struct {
	Index  int    `json:"index"`
	URL    string `json:"url"`
	Dialed bool   `json:"dialed"`
}

// Process identifies the local process that owns a socket.
type Process struct {
	PID int `json:"pid"`
	// Name may be empty when the process cannot be inspected.
	Name string `json:"name"`
}

// LiveClient is a current connection, keyed by the client's address.
type LiveClient struct {
	ID   uint64
	Rule string
	// Network is the transport the client reached this machine over: tcp or udp.
	Network string
	Client  netip.AddrPort
	Target  string
}
