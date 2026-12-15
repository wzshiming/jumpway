package routing

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wzshiming/netflow/rule"
)

// Location is where an address is, as the IP location databases tell it.
type Location struct {
	// Country is the upper-case ISO 3166-1 alpha-2 code, empty when unknown.
	Country string
	// ASN is the autonomous system announcing the address, 0 when unknown.
	ASN uint32
}

// Options are what a Table looks up beyond its rules.
type Options struct {
	// Locate tells where a public address is; nil, or ok false, matches no country and no autonomous system.
	Locate func(ctx context.Context, addr netip.Addr) (loc Location, ok bool)
	// LookupHost resolves a domain to its addresses for the rules that match destinations by address; nil resolves no domain,
	// so that those rules match a domain by its name alone.
	LookupHost func(ctx context.Context, host string) ([]netip.Addr, error)
}

// Table decides the traffic by its rules, see Decide. It is only read once made, and may be used by many goroutines at once.
type Table struct {
	rules []compiled
	opts  Options
}

// compiled is a Rule with its matchers: head matches the network, ports and sources, full the destinations as well.
type compiled struct {
	Rule
	head, full *rule.Matcher
}

// NewTable is the Table of rules, the sets they name those of sets and rule.Reserved: a set sets has not matches nothing.
func NewTable(rules []Rule, sets Sets, opts Options) *Table {
	t := &Table{rules: make([]compiled, len(rules)), opts: opts}
	for i, r := range rules {
		head := r.Match
		head.Destinations, head.Sets, head.Domains = nil, nil, nil
		t.rules[i] = compiled{
			Rule: r,
			head: rule.NewMatcher([]rule.Rule{head}, sets),
			full: rule.NewMatcher([]rule.Rule{r.Match}, sets),
		}
	}
	return t
}

// Rules are the rules of t, in order.
func (t *Table) Rules() []Rule {
	rules := make([]Rule, len(t.rules))
	for i, r := range t.rules {
		rules[i] = r.Rule
	}
	return rules
}

// Empty reports whether t sends everything through the rule's own way, as no table does.
func (t *Table) Empty() bool {
	return t == nil || !slices.ContainsFunc(t.rules, func(r compiled) bool { return r.Outbound != Proxy })
}

// Domains reports whether a rule of t matches domains, which the captures find in the first bytes of a flow.
func (t *Table) Domains() bool {
	return t != nil && slices.ContainsFunc(t.rules, func(r compiled) bool { return len(r.Match.Domains) != 0 })
}

// Locates reports whether a rule of t matches countries or autonomous systems.
func (t *Table) Locates() bool {
	return t != nil && slices.ContainsFunc(t.rules, func(r compiled) bool { return r.Locates() })
}

// Outbounds are the outbounds the rules of t name, but Proxy, Direct and Reject, once each.
func (t *Table) Outbounds() []string {
	var names []string
	if t == nil {
		return nil
	}
	for _, r := range t.rules {
		switch r.Outbound {
		case Proxy, Direct, Reject:
		default:
			if !slices.Contains(names, r.Outbound) {
				names = append(names, r.Outbound)
			}
		}
	}
	return names
}

// Traffic is what a Table decides: a connection or a datagram's destination.
type Traffic struct {
	// Network is tcp or udp, tcp4 and the like taken for tcp.
	Network string
	// Address is the destination, host:port, the host a domain or an IP.
	Address string
	// Domain, unless empty, is the domain the client asked for, which an IP Address does not tell, as a capture finds it in
	// the first bytes of the flow.
	Domain string
	// Source is the address the client connected from, invalid when unknown.
	Source netip.AddrPort
}

// Decision is what a Table decided.
type Decision struct {
	// Index is that of the rule that matched, -1 when none did.
	Index int
	// Rule is the rule that matched, as written; empty when none did.
	Rule string
	// Outbound is where the traffic goes: Proxy when no rule matched.
	Outbound string
	// Domain is the domain the rules matched by, empty when the traffic named none.
	Domain string
	// Addrs are the addresses of the destination the rules matched by: the IP of Address, or those its domain resolved to.
	Addrs []netip.Addr
	// Addr is the address of Addrs the rule matched by, invalid when it matched by the domain or matched every destination.
	Addr netip.Addr
	// Location is where Addr is, for a rule that matched by country or autonomous system.
	Location Location
	// ResolveErr is why the domain could not be resolved, which left the rules matching by address unmatched.
	ResolveErr error
}

// Decide finds the first rule of t that matches tr and where tr goes; a nil t sends everything through the rule's own way.
// A rule that matches destinations by address resolves a domain destination, unless an earlier rule decided it, once.
func (t *Table) Decide(ctx context.Context, tr Traffic) Decision {
	d := Decision{Index: -1, Outbound: Proxy}
	if t == nil {
		return d
	}
	host, portText, err := net.SplitHostPort(tr.Address)
	if err != nil {
		host = tr.Address
	}
	port, _ := strconv.ParseUint(portText, 10, 16)
	q := rule.Traffic{
		Network: rule.Network(strings.TrimRight(tr.Network, "46")),
		Src:     tr.Source,
		Dst:     netip.AddrPortFrom(netip.Addr{}, uint16(port)),
	}
	addr, isIP := netip.ParseAddr(strings.Trim(host, "[]"))
	if isIP == nil {
		addr = addr.WithZone("").Unmap()
		d.Addrs = []netip.Addr{addr}
	} else {
		d.Domain = normalizeDomain(host)
	}
	if d.Domain == "" {
		d.Domain = normalizeDomain(tr.Domain)
	}
	q.Domain = d.Domain
	resolved := isIP == nil
	locations := map[netip.Addr]*Location{}
	for i, r := range t.rules {
		if _, ok := r.head.First(q); !ok {
			continue
		}
		matched := false
		switch {
		case r.AnyDestination():
			matched = true
		case len(r.Match.Domains) != 0 && d.Domain != "":
			_, matched = r.full.First(q)
		}
		if !matched && r.ByAddress() {
			if !resolved {
				resolved = true
				d.Addrs, d.ResolveErr = t.lookup(ctx, host)
			}
			for _, a := range d.Addrs {
				if t.matchesAddr(ctx, r, q, a, locations) {
					matched, d.Addr = true, a
					if loc := locations[a]; loc != nil && r.Locates() {
						d.Location = *loc
					}
					break
				}
			}
		}
		if matched {
			d.Index, d.Rule, d.Outbound = i, r.Text, r.Outbound
			return d
		}
	}
	return d
}

// matchesAddr reports whether r matches q sent to a: by its networks and sets, or by where a is.
func (t *Table) matchesAddr(ctx context.Context, r compiled, q rule.Traffic, a netip.Addr, locations map[netip.Addr]*Location) bool {
	if len(r.Match.Destinations) != 0 || len(r.Match.Sets) != 0 {
		q.Dst = netip.AddrPortFrom(a, q.Dst.Port())
		q.Domain = ""
		if _, ok := r.full.First(q); ok {
			return true
		}
	}
	if !r.Locates() || t.opts.Locate == nil {
		return false
	}
	loc, seen := locations[a]
	if !seen {
		if found, ok := t.opts.Locate(ctx, a); ok {
			loc = &found
		}
		locations[a] = loc
	}
	if loc == nil {
		return false
	}
	return loc.Country != "" && slices.Contains(r.Countries, strings.ToUpper(loc.Country)) ||
		loc.ASN != 0 && slices.Contains(r.ASNs, loc.ASN)
}

func (t *Table) lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	if t.opts.LookupHost == nil || host == "" {
		return nil, nil
	}
	addrs, err := t.opts.LookupHost(ctx, host)
	for i, a := range addrs {
		addrs[i] = a.WithZone("").Unmap()
	}
	return addrs, err
}

// normalizeDomain is domain in lower case without a trailing dot, as the rules match it.
func normalizeDomain(domain string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), ".")
}

// HostCache resolves domains with lookup and remembers the answers for ttl, at most size of them.
type HostCache struct {
	lookup func(ctx context.Context, host string) ([]netip.Addr, error)
	ttl    time.Duration
	size   int
	now    func() time.Time

	mu      sync.Mutex
	answers map[string]hostAnswer
}

type hostAnswer struct {
	addrs   []netip.Addr
	err     error
	expires time.Time
}

// NewHostCache remembers the answers of lookup, nil the system resolver's, for ttl, a failure for a tenth of it.
func NewHostCache(lookup func(ctx context.Context, host string) ([]netip.Addr, error), ttl time.Duration, size int) *HostCache {
	if lookup == nil {
		lookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		}
	}
	return &HostCache{lookup: lookup, ttl: ttl, size: size, now: time.Now, answers: map[string]hostAnswer{}}
}

// LookupHost returns the addresses of host, from the cache while they last.
func (c *HostCache) LookupHost(ctx context.Context, host string) ([]netip.Addr, error) {
	host = normalizeDomain(host)
	now := c.now()
	c.mu.Lock()
	answer, ok := c.answers[host]
	c.mu.Unlock()
	if ok && now.Before(answer.expires) {
		return slices.Clone(answer.addrs), answer.err
	}
	addrs, err := c.lookup(ctx, host)
	if ctx.Err() != nil {
		// The caller gave up: nothing is learnt of host.
		return addrs, err
	}
	ttl := c.ttl
	if err != nil {
		ttl /= 10
	}
	c.mu.Lock()
	if len(c.answers) >= c.size {
		for key, old := range c.answers {
			if !now.Before(old.expires) || len(c.answers) >= c.size {
				delete(c.answers, key)
			}
		}
	}
	c.answers[host] = hostAnswer{addrs: slices.Clone(addrs), err: err, expires: now.Add(ttl)}
	c.mu.Unlock()
	return addrs, err
}
