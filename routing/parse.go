// Package routing decides where the connections and datagrams a proxy rule dials go: through the rule's own way, directly
// from this machine, refused, or through a named outbound, by an ordered list of route rules that match their network, ports,
// destination (IP, CIDR, set, domain, country or autonomous system) and source.
//
// A route rule is written as
//
//	OUTBOUND[:tcp|udp][->DESTINATIONS][<-SOURCES]
//
// OUTBOUND is "proxy" (the rule's own way), "direct" (from this machine), "reject" (refused), or the name of an outbound.
// DESTINATIONS and SOURCES are those of the TUN and TPROXY rules, see github.com/wzshiming/netflow/rule: IPs, CIDRs, ports
// and port ranges, networks with their port, domains ("example.com", "*.example.com", destinations only) and sets after
// "@"; DESTINATIONS also take "geo:CC", the country of ISO 3166-1 code CC, and "asn:N", the autonomous system N, of the
// destination's address. The first rule that matches decides; what no rule matches goes through the rule's own way.
package routing

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/wzshiming/netflow/rule"
)

// The outbounds every route rule may name besides those of the config.
const (
	// Proxy is the way of the rule the connection came in through, which goes from this machine for a rule without one.
	Proxy = "proxy"
	// Direct connects from this machine.
	Direct = "direct"
	// Reject refuses the connection.
	Reject = "reject"
)

// Rule is a parsed route rule.
type Rule struct {
	// Text is the rule as it is written.
	Text string
	// Outbound is where the traffic the rule matches goes: Proxy, Direct, Reject or the name of an outbound.
	Outbound string
	// Match is what the rule matches but the countries and the autonomous systems: its network, ports, destinations and sources.
	// Its Action is always rule.Capture, and it has no Protocol, Name or Local.
	Match rule.Rule
	// Countries are the upper-case ISO 3166-1 alpha-2 codes of the countries of the destinations the rule matches as well.
	Countries []string
	// ASNs are the autonomous systems of the destinations the rule matches as well.
	ASNs []uint32
}

// AnyDestination reports whether r matches every destination.
func (r Rule) AnyDestination() bool {
	return r.Match.AnyDestination() && len(r.Countries) == 0 && len(r.ASNs) == 0
}

// Locates reports whether r matches destinations by where their addresses are, which takes the IP location databases.
func (r Rule) Locates() bool {
	return len(r.Countries) != 0 || len(r.ASNs) != 0
}

// ByAddress reports whether r matches destinations by their address: networks, sets, countries or autonomous systems,
// which a domain is resolved for.
func (r Rule) ByAddress() bool {
	return len(r.Match.Destinations) != 0 || len(r.Match.Sets) != 0 || r.Locates()
}

// String is the rule in its canonical form.
func (r Rule) String() string {
	var b strings.Builder
	b.WriteString(r.Outbound)
	if r.Match.Network != rule.AnyNetwork {
		b.WriteString(":" + string(r.Match.Network))
	}
	match := r.Match
	match.Network = rule.AnyNetwork
	text := ""
	if !match.AnyDestination() || len(match.Ports) != 0 || !match.AnySource() || len(match.SourcePorts) != 0 {
		text = match.String()
	}
	dsts, srcs, _ := strings.Cut(text, "<-")
	_, dsts, _ = strings.Cut(dsts, "->")
	var items []string
	if dsts != "" {
		items = append(items, dsts)
	}
	for _, country := range r.Countries {
		items = append(items, "geo:"+strings.ToLower(country))
	}
	for _, asn := range r.ASNs {
		items = append(items, "asn:"+strconv.FormatUint(uint64(asn), 10))
	}
	if len(items) != 0 {
		b.WriteString("->" + strings.Join(items, ","))
	}
	if srcs != "" {
		b.WriteString("<-" + srcs)
	}
	return b.String()
}

// Parse reads a route rule, see the package documentation.
func Parse(s string) (Rule, error) {
	r, err := parse(s)
	if err != nil {
		return Rule{}, fmt.Errorf("route %q: %w", s, err)
	}
	return r, nil
}

func parse(s string) (Rule, error) {
	r := Rule{Text: s}
	text := strings.TrimSpace(s)
	if text == "" {
		return r, errors.New("the route is empty, it starts with where the traffic goes: proxy, direct, reject or an outbound")
	}
	end := len(text)
	for _, sep := range []string{":", "->", "<-"} {
		if i := strings.Index(text, sep); i >= 0 && i < end {
			end = i
		}
	}
	r.Outbound, text = strings.TrimSpace(text[:end]), text[end:]
	if r.Outbound == "" {
		return r, errors.New("the route starts with where the traffic goes: proxy, direct, reject or an outbound")
	}
	if err := CheckOutbound(r.Outbound, true); err != nil {
		return r, err
	}
	if strings.Contains(text, "=") {
		return r, errors.New("unexpected \"=\": a route has no name, it starts with where the traffic goes")
	}
	if rest, ok := strings.CutPrefix(text, ":"); ok {
		text = rest
		head, _, _ := strings.Cut(text, "-")
		head, _, _ = strings.Cut(head, "<")
		if head = strings.TrimSpace(head); rule.Network(head) != rule.TCP && rule.Network(head) != rule.UDP {
			return r, fmt.Errorf("%q after the outbound is not a network: a route matches tcp or udp, or both without one", head)
		}
	}
	text, err := r.takeLocations(text)
	if err != nil {
		return r, err
	}
	if strings.TrimSpace(text) != "" {
		if r.Match, err = rule.Parse(text); err != nil {
			// rule.Parse names the text it read, which is not the route.
			var unwrapped interface{ Unwrap() error }
			if errors.As(err, &unwrapped) && unwrapped.Unwrap() != nil {
				err = unwrapped.Unwrap()
			}
			return r, err
		}
	}
	switch {
	case r.Match.Action != rule.Capture:
		return r, fmt.Errorf("%q is a word of the TUN and TPROXY rules: a route starts with where the traffic goes instead", r.Match.Action)
	case r.Match.Protocol != rule.AnyProtocol:
		return r, fmt.Errorf("a route matches no protocol, %q: the proxies dial before the client sends anything", r.Match.Protocol)
	case r.Match.Local:
		return r, errors.New("a route cannot match @local, the addresses of this machine are among @reserved")
	}
	return r, nil
}

// takeLocations moves the "geo:" and "asn:" items of the destinations of text into r, and returns text without them.
func (r *Rule) takeLocations(text string) (string, error) {
	start := strings.Index(text, "->")
	if start < 0 {
		return text, nil
	}
	head, dsts := text[:start], text[start+2:]
	srcs := ""
	if i := strings.Index(dsts, "<-"); i >= 0 {
		dsts, srcs = dsts[:i], dsts[i:]
	}
	var kept []string
	for item := range strings.SplitSeq(dsts, ",") {
		item = strings.TrimSpace(item)
		kind, value, ok := strings.Cut(item, ":")
		switch kind = strings.ToLower(kind); {
		case ok && kind == "geo":
			code := strings.ToUpper(strings.TrimSpace(value))
			if len(code) != 2 || strings.ContainsFunc(code, func(c rune) bool { return c < 'A' || c > 'Z' }) {
				return "", fmt.Errorf("%q: a country is its ISO 3166-1 alpha-2 code, two letters as geo:us", item)
			}
			if !slices.Contains(r.Countries, code) {
				r.Countries = append(r.Countries, code)
			}
		case ok && kind == "asn":
			asn, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(value)), "as"), 10, 32)
			if err != nil || asn == 0 {
				return "", fmt.Errorf("%q: an autonomous system is its number, as asn:13335", item)
			}
			if !slices.Contains(r.ASNs, uint32(asn)) {
				r.ASNs = append(r.ASNs, uint32(asn))
			}
		default:
			kept = append(kept, item)
		}
	}
	if len(kept) == 0 {
		if r.Locates() {
			return head + srcs, nil
		}
		return text, nil
	}
	return head + "->" + strings.Join(kept, ",") + srcs, nil
}

// CheckOutbound reports why name cannot name an outbound: it is a name of the rules, see rule.CheckName. With builtin, the
// outbounds every route may name, Proxy, Direct and Reject, are names; without, they are taken.
func CheckOutbound(name string, builtin bool) error {
	switch name {
	case Proxy, Direct, Reject:
		if builtin {
			return nil
		}
		return fmt.Errorf("the outbound %q is built in and cannot be defined", name)
	}
	if err := rule.CheckName(name); err != nil {
		return fmt.Errorf("outbound: %w", err)
	}
	return nil
}

// Sets are the sets of networks the routes name by name, as rule.Sets.
type Sets = rule.Sets

// Validate checks routes, the sets they name are those of sets, rule.Reserved and those of extra, and the outbounds they name
// those of outbounds.
func Validate(routes []string, sets Sets, outbounds func(name string) bool, extra ...string) ([]Rule, error) {
	parsed := make([]Rule, 0, len(routes))
	for index, text := range routes {
		r, err := Parse(text)
		if err != nil {
			return nil, fmt.Errorf("[%d]: %w", index, err)
		}
		switch r.Outbound {
		case Proxy, Direct, Reject:
		default:
			if outbounds == nil || !outbounds(r.Outbound) {
				return nil, fmt.Errorf("[%d] %q goes to the outbound %q, which is not defined", index, text, r.Outbound)
			}
		}
		for _, name := range slices.Concat(r.Match.Sets, r.Match.SourceSets) {
			if _, ok := sets[name]; !ok && name != rule.Reserved && !slices.Contains(extra, name) {
				return nil, fmt.Errorf("[%d] %q names the set %q, which is not defined", index, text, name)
			}
		}
		parsed = append(parsed, r)
	}
	return parsed, nil
}
