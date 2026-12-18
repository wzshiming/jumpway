package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/lists"
	"github.com/wzshiming/jumpway/route"
	"gopkg.in/yaml.v3"
)

// Route is a branch of a fork of the forward way of a proxy rule. A way forks after its hops, where its routes are
// tried in their order for each connection that came that far, from the listener of the rule or from the TUN or
// TPROXY entry: the first that matches decides how the connection goes on, and a connection none matches leaves
// there, through the hops before the fork, as without routes. The way of a route forks after its own hops by the
// routes of the route, and so on: the forward way of a rule is a tree, of which each connection takes one path.
//
//	forward:
//	  way:
//	  - lb: [socks5://gate.example:1080]        # every connection passes it
//	  routes:
//	  - match: {geoip: [cn, private]}           # leaves after gate.example
//	  - match: {list: gfw}
//	    way:
//	    - lb: [socks5://jp.example:1080]        # gate.example, then jp.example
//	    routes:
//	    - {match: {protocol: quic}, action: reject}
//	  - way:
//	    - lb: [socks5://us.example:1080]        # the rest: gate.example, then us.example
//
// no_proxy comes first: what it names leaves from this machine whatever the routes.
//
// The UDP of a rule with routes is carried one destination at a time, as udp.nat symmetric does, for each to take its
// path; udp.mode direct and block keep deciding it all.
type Route struct {
	// Match is the conditions of the route, see Match; without any, every connection matches, as the last route may
	// to catch the rest.
	Match Match `yaml:"match,omitempty" json:"match,omitzero"`
	// Way are the hops the connections go on through after those before the fork, written as those of a forward way
	// are: its first hop is the nearest to the destination, and its last is dialed through the hops before the fork.
	// Without hops the connections leave where the fork is, unless Routes send them on.
	Way []bridgeconfig.Node `yaml:"way,omitempty" json:"way,omitempty"`
	// Routes fork the way again after the hops of Way.
	Routes []Route `yaml:"routes,omitempty" json:"routes,omitempty"`
	// Action ends the path instead of Way and Routes: direct dials the connections from this machine, whatever hops
	// come before the fork, and reject refuses them.
	Action string `yaml:"action,omitempty" json:"action,omitempty"`
}

// MarshalJSON writes Way with every hop as an object, see hopsJSON.
func (r Route) MarshalJSON() ([]byte, error) {
	type plain Route
	return json.Marshal(struct {
		plain
		Way hopsJSON `json:"way,omitempty"`
	}{plain(r), hopsJSON(r.Way)})
}

// Route actions, the values of Route.Action.
const (
	RouteDirect = "direct"
	RouteReject = "reject"
)

// TreeHop is a hop of the tree a forward way and the ways of its routes make.
type TreeHop struct {
	bridgeconfig.Node
	// Parent is the index, in the tree, of the hop this one is dialed through, -1 for this machine.
	Parent int
}

// Tree lists the hops of the forward way and of the ways of its routes, those of Way first, as Way has them, then
// those of each route in their order, each followed by those of its own routes: the index of a hop there names it
// among the hops of the rule, see package metrics.
func (f Forward) Tree() []TreeHop {
	return appendTree(nil, -1, f.Way, f.Routes)
}

// appendTree adds to hops those of way, dialed through the hop at through, and those of the ways of routes after it.
func appendTree(hops []TreeHop, through int, way []bridgeconfig.Node, routes []Route) []TreeHop {
	first := len(hops)
	for index, node := range way {
		parent := first + index + 1
		if index == len(way)-1 {
			parent = through
		}
		hops = append(hops, TreeHop{Node: node, Parent: parent})
	}
	if len(way) != 0 {
		through = first
	}
	for _, r := range routes {
		hops = appendTree(hops, through, r.Way, r.Routes)
	}
	return hops
}

// Ways are the forward way and the ways of its routes, and of theirs, in the order Tree lists their hops.
func (f Forward) Ways() [][]bridgeconfig.Node {
	return appendWays(nil, f.Way, f.Routes)
}

func appendWays(ways [][]bridgeconfig.Node, way []bridgeconfig.Node, routes []Route) [][]bridgeconfig.Node {
	ways = append(ways, way)
	for _, r := range routes {
		ways = appendWays(ways, r.Way, r.Routes)
	}
	return ways
}

// EachRoute calls visit with every route of the forward way, and of the ways of its routes, in their order.
func (f Forward) EachRoute(visit func(Route)) {
	eachRoute(f.Routes, visit)
}

func eachRoute(routes []Route, visit func(Route)) {
	for _, r := range routes {
		visit(r)
		eachRoute(r.Routes, visit)
	}
}

// Values are the values of one kind of condition of a route. YAML and JSON read a single value as a list of one, and
// a number as its text.
type Values []string

// UnmarshalYAML reads a scalar or a sequence of scalars.
func (v *Values) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		*v = Values{node.Value}
		return nil
	case yaml.SequenceNode:
		values := make(Values, 0, len(node.Content))
		for _, item := range node.Content {
			if item.Kind != yaml.ScalarNode {
				return fmt.Errorf("line %d: a value of a route is a text or a number", item.Line)
			}
			values = append(values, item.Value)
		}
		*v = values
		return nil
	}
	return fmt.Errorf("line %d: the values of a route are a value or a list of them", node.Line)
}

// UnmarshalJSON reads a string, a number or an array of them.
func (v *Values) UnmarshalJSON(data []byte) error {
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	items, ok := raw.([]any)
	if !ok {
		items = []any{raw}
	}
	values := make(Values, 0, len(items))
	for _, item := range items {
		switch item := item.(type) {
		case string:
			values = append(values, item)
		case float64:
			values = append(values, fmt.Sprint(item))
		default:
			return fmt.Errorf("a value of a route is a text or a number, not %s", data)
		}
	}
	*v = values
	return nil
}

// Match is the conditions of a route. It names kinds, each with its values: a connection matches when every kind
// has a value that matches it. A kind with one value may give it without a list. The kinds, see package route:
//
//   - domain: the domain the client asked for, as the rules of the capture write them: example.com is that domain
//     alone, *.example.com every domain under it. A client that dialled an address has the domain sniffing found.
//   - ip: the addresses of the destination, as addresses and CIDRs.
//   - geoip: the country of those addresses, as ISO 3166-1 alpha-2 codes such as cn, by the databases of
//     ip_location, or "private" for the addresses that are not routed on the Internet.
//   - asn: the autonomous system announcing those addresses, by its number.
//   - list: the lists of the config, by name: the domain by their domains, the addresses by their networks.
//   - protocol: the protocol the client speaks, as sniffing tells it: tls, http, http2, ssh, socks4, socks5, quic
//     or unknown.
//   - network: tcp or udp.
//   - port: the destination port, as ports and ranges of them such as 8000-8999.
//   - source: the address the client connects from, as addresses and CIDRs.
//
// Beside the kinds, not, and and or put matches together, to any depth: a connection matches when it also matches
// none of not, every one of and, and one of or at least.
//
//	match:
//	  network: tcp                          # tcp,
//	  not: {geoip: [cn, private]}           # to no address in China or off the Internet,
//	  or:                                   # and either
//	  - {list: work}                        #   of the list,
//	  - {domain: "*.example.com", port: 443} #   or to that port of those domains
//
// A destination given as a domain is matched by ip, geoip, asn and the networks of a list by the addresses it
// resolves to on this machine, asked only when a route before them did not decide, and not at all when
// ip_location.resolve_domains is off. The connections the TUN and TPROXY entries capture are sniffed for a route
// that matches by protocol or by domain; those of a proxy listener are not: they have the domain their client
// names, and no protocol.
type Match struct {
	// Kinds are the values of each kind the match names, written beside not, and and or.
	Kinds map[string]Values `yaml:",inline" json:"-"`
	// Not are matches of which the connection matches none; a single one may be given without a list.
	Not Matches `yaml:"not,omitempty" json:"not,omitempty"`
	// And are matches of which the connection matches every one.
	And Matches `yaml:"and,omitempty" json:"and,omitempty"`
	// Or are matches of which the connection matches one at least.
	Or Matches `yaml:"or,omitempty" json:"or,omitempty"`
}

// IsZero reports whether m has no conditions, which is not written.
func (m Match) IsZero() bool {
	return len(m.Kinds) == 0 && len(m.Not) == 0 && len(m.And) == 0 && len(m.Or) == 0
}

// MarshalJSON writes the kinds beside not, and and or, as YAML does.
func (m Match) MarshalJSON() ([]byte, error) {
	fields := make(map[string]any, len(m.Kinds)+3)
	for kind, values := range m.Kinds {
		fields[kind] = values
	}
	for name, matches := range map[string]Matches{route.OpNot: m.Not, route.OpAnd: m.And, route.OpOr: m.Or} {
		if len(matches) != 0 {
			fields[name] = matches
		}
	}
	return json.Marshal(fields)
}

// UnmarshalJSON reads what MarshalJSON writes.
func (m *Match) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	*m = Match{}
	for name, raw := range fields {
		var err error
		switch name {
		case route.OpNot:
			err = json.Unmarshal(raw, &m.Not)
		case route.OpAnd:
			err = json.Unmarshal(raw, &m.And)
		case route.OpOr:
			err = json.Unmarshal(raw, &m.Or)
		default:
			var values Values
			if err = json.Unmarshal(raw, &values); err == nil {
				if m.Kinds == nil {
					m.Kinds = map[string]Values{}
				}
				m.Kinds[name] = values
			}
		}
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// Expr converts m for package route.
func (m Match) Expr() route.Expr {
	expr := route.Expr{Not: m.Not.exprs(), And: m.And.exprs(), Or: m.Or.exprs()}
	if len(m.Kinds) != 0 {
		expr.Kinds = make(route.Match, len(m.Kinds))
		for kind, values := range m.Kinds {
			expr.Kinds[kind] = values
		}
	}
	return expr
}

// Matches are matches put together. YAML and JSON read a single match as a list of one.
type Matches []Match

func (m Matches) exprs() []route.Expr {
	if len(m) == 0 {
		return nil
	}
	exprs := make([]route.Expr, len(m))
	for i, match := range m {
		exprs[i] = match.Expr()
	}
	return exprs
}

// UnmarshalYAML reads a mapping or a sequence of them.
func (m *Matches) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.MappingNode {
		var match Match
		if err := node.Decode(&match); err != nil {
			return err
		}
		*m = Matches{match}
		return nil
	}
	var matches []Match
	if err := node.Decode(&matches); err != nil {
		return err
	}
	*m = matches
	return nil
}

// UnmarshalJSON reads an object or an array of them.
func (m *Matches) UnmarshalJSON(data []byte) error {
	if trimmed := strings.TrimSpace(string(data)); strings.HasPrefix(trimmed, "{") {
		var match Match
		if err := json.Unmarshal(data, &match); err != nil {
			return err
		}
		*m = Matches{match}
		return nil
	}
	var matches []Match
	if err := json.Unmarshal(data, &matches); err != nil {
		return err
	}
	*m = matches
	return nil
}

// RouteExprs are the conditions of routes as package route compiles them.
func RouteExprs(routes []Route) []route.Expr {
	exprs := make([]route.Expr, len(routes))
	for i, r := range routes {
		exprs[i] = r.Match.Expr()
	}
	return exprs
}

// List is a list the routes match by its name with the kind list: mostly the domains and the networks of a
// destination. It holds Entries and what File or URL, at most one of them, lists in its Format.
type List struct {
	// Entries are entries given here, as those of a file of the format text: an address, a CIDR or a domain, which
	// stands for itself and the domains under it; .example.com the domains under it alone, full:example.com the
	// domain alone, keyword:example the domains with that text in them and regexp:^ads[0-9]*\. those the regular
	// expression matches.
	Entries []string `yaml:"entries,omitempty" json:"entries,omitempty"`
	// File is a file of the list; a leading tilde is the home directory and a leading dot the config directory, as
	// for no_proxy. It is read at every reload.
	File string `yaml:"file,omitempty" json:"file,omitempty"`
	// URL is an http or https URL of such a file. It is downloaded in the background, with no time limit, kept under
	// the config directory, and downloaded again every UpdateInterval; until its first download the list holds its
	// Entries alone. The lists of one URL share its download.
	URL string `yaml:"url,omitempty" json:"url,omitempty"`
	// Format names the format of File or URL, one of those package lists has registered; empty means text.
	//   - text: one entry per line, written as Entries are, with comments after a hash sign.
	//   - abp: the filters of Adblock Plus: a filter of a whole host, as ||example.com^, is that host and the
	//     domains under it, and the exceptions, after @@, are not of the list; the filters of a path or of some
	//     requests of a host are left out.
	//   - autoproxy: the rules of AutoProxy, in base64 or not: the filters of abp, of which one of a path stands
	//     for its host.
	Format string `yaml:"format,omitempty" json:"format,omitempty"`
	// Options are the options of Format, which each format defines for itself; text, abp and autoproxy take none.
	// An option with one value may give it without a list.
	Options map[string]Values `yaml:"options,omitempty" json:"options,omitempty"`
	// UpdateInterval is how often URL is downloaded again, as a Go duration such as "24h", an hour at least; empty
	// means a day.
	UpdateInterval string `yaml:"update_interval,omitempty" json:"update_interval,omitempty"`
	// DownloadRule names the proxy rule whose forward way downloads URL, whether or not the rule runs; empty downloads
	// it directly, through the HTTP_PROXY and HTTPS_PROXY environment variables if set. Of the lists of one URL, each
	// downloads it through its own when it is due, and the others take that download while it is fresh.
	DownloadRule string `yaml:"download_rule,omitempty" json:"download_rule,omitempty"`
}

// ListCacheDir is where the lists are downloaded, under the config directory.
func ListCacheDir(configDir string) string {
	return filepath.Join(configDir, "cache", "lists")
}

// Source converts the list for package lists, its file resolved against configDir.
func (l List) Source(configDir string) (lists.Source, error) {
	source := lists.Source{Entries: l.Entries, URL: l.URL, Format: l.Format, Via: l.DownloadRule}
	if len(l.Options) != 0 {
		source.Options = make(lists.Options, len(l.Options))
		for name, values := range l.Options {
			source.Options[name] = values
		}
	}
	if l.File != "" {
		file, err := localPath(configDir, l.File)
		if err != nil {
			return source, err
		}
		source.File = file
	}
	if l.UpdateInterval != "" {
		interval, err := time.ParseDuration(l.UpdateInterval)
		if err != nil {
			return source, fmt.Errorf("update_interval %q is not a duration such as \"24h\"", l.UpdateInterval)
		}
		source.Interval = interval
	}
	return source, source.Check()
}

// ListSources are the lists of c for package lists, by name; one that Validate would refuse is left out.
func (c *Config) ListSources(configDir string) map[string]lists.Source {
	sources := make(map[string]lists.Source, len(c.Lists))
	for name, list := range c.Lists {
		if source, err := list.Source(configDir); err == nil {
			sources[name] = source
		}
	}
	return sources
}

// localPath is the path of a local file of the config: a leading "~" is the home directory, a leading "." configDir.
func localPath(configDir, file string) (string, error) {
	if strings.HasPrefix(file, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, file[1:]), nil
	}
	if strings.HasPrefix(file, ".") {
		return filepath.Join(configDir, file[1:]), nil
	}
	return file, nil
}
