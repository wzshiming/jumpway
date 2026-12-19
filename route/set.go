package route

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"path"
	"regexp"
	"regexp/syntax"
	"strings"

	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/netflow/rule"
)

// Domains is a set of domains, held so that a domain is looked up in the time its labels take, however many the set
// holds: the lists of the routes hold many thousands.
type Domains struct {
	// exact are the domains held as they are.
	exact map[string]struct{}
	// under are the domains every domain under which is held: "example.com" holds "www.example.com", not itself.
	under map[string]struct{}
	// patterns are the patterns with a "*" elsewhere than before their first dot, tried one by one.
	patterns []string
	// keywords are the texts a domain with one of them anywhere in it is held by, tried one by one.
	keywords []string
	// regexps are the expressions a domain one of them matches is held by, tried one by one.
	regexps []domainRegexp
}

// domainRegexp is a regular expression on domains.
type domainRegexp struct {
	expr *regexp.Regexp
	// literal is a text every domain expr matches has in it, the longest that expr tells; a domain without it is
	// spared the expression, which costs many times the search of a text.
	literal string
}

// Len is the number of entries of d.
func (d *Domains) Len() int {
	return len(d.exact) + len(d.under) + len(d.patterns) + len(d.keywords) + len(d.regexps)
}

// AddPattern adds the domains pattern matches, as the rules of a capture write them, see rule.CheckDomain:
// "example.com" is that domain alone, "*.example.com" every domain under it and "*" any characters, dots included.
func (d *Domains) AddPattern(pattern string) error {
	if err := rule.CheckDomain(pattern); err != nil {
		return err
	}
	rest, wild := strings.CutPrefix(pattern, "*.")
	switch {
	case !strings.Contains(pattern, "*"):
		d.AddExact(pattern)
	case wild && !strings.Contains(rest, "*"):
		d.AddUnder(rest)
	default:
		d.patterns = append(d.patterns, pattern)
	}
	return nil
}

// AddExact adds domain alone, in lower case without a trailing dot.
func (d *Domains) AddExact(domain string) {
	if d.exact == nil {
		d.exact = map[string]struct{}{}
	}
	d.exact[domain] = struct{}{}
}

// AddUnder adds every domain under domain, without domain itself.
func (d *Domains) AddUnder(domain string) {
	if d.under == nil {
		d.under = map[string]struct{}{}
	}
	d.under[domain] = struct{}{}
}

// AddKeyword adds every domain with keyword anywhere in it, as the lists of some formats write them.
func (d *Domains) AddKeyword(keyword string) error {
	if keyword = strings.ToLower(strings.TrimSpace(keyword)); keyword == "" {
		return errors.New("a keyword is empty")
	}
	d.keywords = append(d.keywords, keyword)
	return nil
}

// AddRegexp adds every domain the regular expression expr matches, of the syntax of package regexp.
func (d *Domains) AddRegexp(expr string) error {
	if expr == "" {
		return errors.New("a regular expression is empty")
	}
	compiled, err := regexp.Compile(expr)
	if err != nil {
		return err
	}
	d.regexps = append(d.regexps, domainRegexp{expr: compiled, literal: requiredLiteral(expr)})
	return nil
}

// requiredLiteral returns the longest text that everything the regular expression expr matches has in it, as far as
// the parts expr is a sequence of tell; "" when they tell none.
func requiredLiteral(expr string) string {
	parsed, err := syntax.Parse(expr, syntax.Perl)
	if err != nil {
		return ""
	}
	parts := []*syntax.Regexp{parsed}
	if parsed.Op == syntax.OpConcat {
		parts = parsed.Sub
	}
	literal := ""
	for _, part := range parts {
		// A text in any case is no text to search for.
		if part.Op == syntax.OpLiteral && part.Flags&syntax.FoldCase == 0 && len(part.Rune) > len([]rune(literal)) {
			literal = string(part.Rune)
		}
	}
	return literal
}

// Contains reports whether d holds domain, in lower case without a trailing dot.
func (d *Domains) Contains(domain string) bool {
	if domain == "" {
		return false
	}
	if _, ok := d.exact[domain]; ok {
		return true
	}
	if len(d.under) != 0 {
		for rest := domain; ; {
			i := strings.IndexByte(rest, '.')
			if i < 0 {
				break
			}
			rest = rest[i+1:]
			if _, ok := d.under[rest]; ok {
				return true
			}
		}
	}
	for _, pattern := range d.patterns {
		// As package rule of netflow matches them.
		if ok, _ := path.Match(pattern, domain); ok {
			return true
		}
	}
	for _, keyword := range d.keywords {
		if strings.Contains(domain, keyword) {
			return true
		}
	}
	for _, r := range d.regexps {
		if strings.Contains(domain, r.literal) && r.expr.MatchString(domain) {
			return true
		}
	}
	return false
}

// Set is a list of destinations: domains and networks. It is the Condition most lists are, see Env.List, and is only
// read once built.
type Set struct {
	domains Domains
	addrs   netset.Prefixes
	// networks is the number of networks the Set was built of.
	networks int
}

// SetBuilder collects the entries of a Set.
type SetBuilder struct {
	domains  Domains
	prefixes []netip.Prefix
}

// Domains are the domains of the Set to build, to add to.
func (b *SetBuilder) Domains() *Domains { return &b.domains }

// AddPrefix adds the addresses of prefix, those of IPv4 mapped into IPv6 as IPv4.
func (b *SetBuilder) AddPrefix(prefix netip.Prefix) error {
	if !prefix.IsValid() {
		return fmt.Errorf("%s is no network", prefix)
	}
	addr := prefix.Addr().WithZone("")
	if addr.Is4In6() {
		if prefix.Bits() < 96 {
			return fmt.Errorf("%s holds IPv4-mapped addresses and more", prefix)
		}
		prefix = netip.PrefixFrom(addr.Unmap(), prefix.Bits()-96)
	} else {
		prefix = netip.PrefixFrom(addr, prefix.Bits())
	}
	b.prefixes = append(b.prefixes, prefix.Masked())
	return nil
}

// Add adds entry, a network, an address or a domain pattern, see ParsePrefix and Domains.AddPattern.
func (b *SetBuilder) Add(entry string) error {
	if prefix, err := ParsePrefix(entry); err == nil {
		return b.AddPrefix(prefix)
	}
	return b.domains.AddPattern(entry)
}

// Len is the number of entries added so far.
func (b *SetBuilder) Len() int { return b.domains.Len() + len(b.prefixes) }

// Build returns the Set of what was added.
func (b *SetBuilder) Build() *Set {
	return &Set{domains: b.domains, addrs: netset.PrefixesOf(b.prefixes...), networks: len(b.prefixes)}
}

// Len is the number of entries s was built of; a nil Set has none.
func (s *Set) Len() int {
	if s == nil {
		return 0
	}
	return s.domains.Len() + s.networks
}

// HasDomains reports whether s holds domains.
func (s *Set) HasDomains() bool { return s != nil && s.domains.Len() != 0 }

// HasAddrs reports whether s holds addresses.
func (s *Set) HasAddrs() bool { return s != nil && !s.addrs.IsEmpty() }

// ContainsDomain reports whether s holds domain, in lower case without a trailing dot.
func (s *Set) ContainsDomain(domain string) bool { return s != nil && s.domains.Contains(domain) }

// ContainsAddr reports whether s holds addr, unmapped.
func (s *Set) ContainsAddr(addr netip.Addr) bool { return s != nil && s.addrs.Contains(addr) }

// Match is how the routes match a list that is a Set: r is in s by its domain, or by one of its addresses, which are
// asked for only when s holds networks. While sniffing may still find the domain of r, a Set that holds domains
// answers Sniff.
func (s *Set) Match(ctx context.Context, env *Env, r *Request) Result {
	if s == nil {
		return No
	}
	if s.domains.Contains(r.Domain) {
		return Yes
	}
	if !s.addrs.IsEmpty() {
		for _, addr := range r.Addrs(ctx, env) {
			if s.addrs.Contains(addr) {
				return Yes
			}
		}
	}
	if s.domains.Len() != 0 {
		return sniffDomain(r)
	}
	return No
}

// ParsePrefix reads an address, as the network of that address alone, or a CIDR.
func ParsePrefix(entry string) (netip.Prefix, error) {
	if addr, err := netip.ParseAddr(entry); err == nil {
		return netip.PrefixFrom(addr, addr.BitLen()), nil
	}
	return netip.ParsePrefix(entry)
}
