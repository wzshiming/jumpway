package lists

import (
	"context"
	"errors"
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	"github.com/wzshiming/jumpway/route"
)

// The lists that browser extensions keep are rules on URLs, and of the URLs asked through it a connection tells the
// host alone. The formats of such lists read each rule for the hosts it names, into a hostRules: a rule on less than
// a host, as a path or a port of it, is either widened to the host, where the list is one of what to send somewhere
// and missing a host costs more than taking it whole, or left out.

var (
	// errNotHost is why a rule that names no host is left out.
	errNotHost = errors.New("names no host")
	// errNarrow is why a rule on a part of a host is left out.
	errNarrow = errors.New("is narrower than a host")
	// errBadHost is why a rule whose host is written with what no host has is left out.
	errBadHost = errors.New("holds what no host has")
)

// hostRules collects the rules of one side of a list of rules on URLs, what it holds or what it excepts.
type hostRules struct {
	// set is where the domains and the networks of the rules go.
	set *route.SetBuilder
	// urls are the regular expressions on URLs, see urlRegexps.
	urls []*regexp.Regexp
	// everything tells that a rule matches every host.
	everything bool
}

// flush adds to b what the rules hold besides their set. hosts tells that the regular expressions are written of
// hosts as well as of URLs.
func (h *hostRules) flush(b *Builder, hosts bool) {
	if h.everything {
		b.AddCondition(route.ConditionFunc(func(context.Context, *route.Env, *route.Request) route.Result { return route.Yes }))
	}
	if len(h.urls) != 0 {
		b.AddCondition(urlRegexps{exprs: h.urls, hosts: hosts})
	}
}

// normalizeHost returns host as the sets hold hosts: in lower case, without the dot that ends a full name.
func normalizeHost(host string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
}

// isHostChars reports whether s is made of what a host name is, and of the wildcards "*" and "?" if wildcards.
func isHostChars(s string, wildcards bool) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		switch c := s[i]; {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '.', c == '-', c == '_':
		case wildcards && (c == '*' || c == '?'):
		default:
			return false
		}
	}
	return true
}

// isDomainName reports whether host reads as the name of a host of the Internet: labels with dots between them, the
// last of which is no number.
func isDomainName(host string) bool {
	if !isHostChars(host, false) || !strings.Contains(host, ".") || strings.Contains(host, "..") ||
		strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return false
	}
	last := host[strings.LastIndexByte(host, '.')+1:]
	return strings.Trim(last, "0123456789") != ""
}

func hasWildcard(s string) bool { return strings.ContainsAny(s, "*?") }

// wildcardRegexp returns the regular expression of the shell pattern: "*" is any text and "?" any character.
func wildcardRegexp(pattern string) string {
	var expr strings.Builder
	for _, c := range pattern {
		switch c {
		case '*':
			expr.WriteString(".*")
		case '?':
			expr.WriteByte('.')
		default:
			expr.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	return expr.String()
}

// octetPrefix returns the network of the addresses that start with s, whole octets of an IPv4 address as "192.168.".
func octetPrefix(s string) (netip.Prefix, bool) {
	if !strings.HasSuffix(s, ".") {
		return netip.Prefix{}, false
	}
	parts := strings.Split(strings.TrimSuffix(s, "."), ".")
	if len(parts) > 3 {
		return netip.Prefix{}, false
	}
	var octets [4]byte
	for i, part := range parts {
		octet, err := strconv.ParseUint(part, 10, 8)
		if err != nil {
			return netip.Prefix{}, false
		}
		octets[i] = byte(octet)
	}
	return netip.PrefixFrom(netip.AddrFrom4(octets), 8*len(parts)), true
}

// addExact adds host alone, a name or an address.
func (h *hostRules) addExact(host string) error {
	host = normalizeHost(host)
	if prefix, err := route.ParsePrefix(host); err == nil {
		return h.set.AddPrefix(prefix)
	}
	if !isHostChars(host, false) {
		return errBadHost
	}
	h.set.Domains().AddExact(host)
	return nil
}

// addSuffix adds host and every domain under it; host may hold wildcards, or be an address, which is added alone.
func (h *hostRules) addSuffix(host string) error {
	host = normalizeHost(host)
	if prefix, err := route.ParsePrefix(host); err == nil {
		return h.set.AddPrefix(prefix)
	}
	if !isHostChars(host, true) {
		return errBadHost
	}
	domains := h.set.Domains()
	if hasWildcard(host) {
		return domains.AddRegexp(`(?:^|\.)` + wildcardRegexp(host) + `$`)
	}
	domains.AddExact(host)
	domains.AddUnder(host)
	return nil
}

// addWildcard adds the hosts pattern matches, a shell pattern on the whole host: "*.example.com" is example.com and the domains under it, "**.example.com" those alone, as is
// ".example.com", and a "*" at an end lets the host go on there, so that "*example*" is a text of it. A pattern on
// the first octets of an address, as "192.168.*", is their network.
func (h *hostRules) addWildcard(pattern string) error {
	pattern = normalizeHost(pattern)
	if prefix, err := route.ParsePrefix(pattern); err == nil {
		return h.set.AddPrefix(prefix)
	}
	if strings.HasPrefix(pattern, ".") {
		pattern = "*" + pattern
	}
	if !isHostChars(pattern, true) {
		return errBadHost
	}
	domains := h.set.Domains()
	if rest, ok := strings.CutPrefix(pattern, "**."); ok {
		if hasWildcard(rest) {
			return domains.AddRegexp(`\.` + wildcardRegexp(rest) + `$`)
		}
		domains.AddUnder(rest)
		return nil
	}
	if rest, ok := strings.CutPrefix(pattern, "*."); ok && strings.Trim(rest, "*") != "" {
		return h.addSuffix(rest)
	}
	lead, trail := strings.HasPrefix(pattern, "*"), strings.HasSuffix(pattern, "*")
	core := strings.Trim(pattern, "*")
	if core == "" {
		h.everything = true
		return nil
	}
	if !hasWildcard(core) {
		switch {
		case !lead && !trail:
			return h.addExact(core)
		case lead && trail:
			return domains.AddKeyword(core)
		case trail:
			if prefix, ok := octetPrefix(core); ok {
				return h.set.AddPrefix(prefix)
			}
		}
	}
	expr := wildcardRegexp(core)
	if !lead {
		expr = "^" + expr
	}
	if !trail {
		expr += "$"
	}
	return domains.AddRegexp(expr)
}

// isSchemePattern reports whether s is the scheme of a pattern on URLs, which may hold wildcards.
func isSchemePattern(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		switch c := s[i] | 0x20; {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', s[i] == '*', s[i] == '?', s[i] == '+', s[i] == '-', s[i] == '.':
		default:
			return false
		}
	}
	return true
}

// cutPort returns host without the port after it, and whether it had one.
func cutPort(host string) (string, bool) {
	i := strings.LastIndexByte(host, ':')
	if i < 0 || strings.Contains(host[:i], ":") {
		return host, false
	}
	return host[:i], true
}

// addURLWildcard adds the hosts of the URLs pattern matches, a shell pattern on the whole URL: the host is what stands
// between the scheme and the path, and a pattern without a scheme reaches it only through a "*" it starts with. A
// pattern of a path or of a port of its host is narrower than the host: it is added as the host if widen, and left
// out otherwise.
func (h *hostRules) addURLWildcard(pattern string, widen bool) error {
	rest := strings.TrimSpace(pattern)
	scheme, after, anchored := strings.Cut(rest, "://")
	if anchored {
		if !isSchemePattern(scheme) {
			return errNotHost
		}
		rest = after
	}
	host, path, slash := strings.Cut(rest, "/")
	whole := !slash || path == "" || path == "*"
	if name, ok := cutPort(host); ok {
		host, whole = name, false
	}
	if !anchored && !strings.HasPrefix(host, "*") {
		return errNotHost
	}
	if !whole && !widen {
		return errNarrow
	}
	return h.addWildcard(host)
}

// addURLText adds the hosts of the URLs that hold text, which is how a rule without anything else is read: the host
// text names and the domains under it, or, for a word without a dot, the hosts with that word in them. A text with a
// path or a port after its host is narrower than the host: it is added as the host if widen, and left out otherwise.
func (h *hostRules) addURLText(text string, widen bool) error {
	text = strings.TrimSpace(text)
	if _, after, ok := strings.Cut(text, "://"); ok {
		text = after
	}
	host, path, slash := strings.Cut(text, "/")
	whole := !slash || path == ""
	if name, ok := cutPort(host); ok {
		host, whole = name, false
	}
	if !whole && !widen {
		return errNarrow
	}
	host = strings.TrimPrefix(normalizeHost(host), ".")
	if prefix, err := route.ParsePrefix(host); err == nil {
		return h.set.AddPrefix(prefix)
	}
	domains := h.set.Domains()
	switch {
	case isDomainName(host):
		domains.AddExact(host)
		domains.AddUnder(host)
		return nil
	case !slash && isHostChars(host, false) && !strings.Contains(host, "."):
		return domains.AddKeyword(host)
	}
	return errNotHost
}

// addURLRegexp adds the hosts of the URLs the regular expression matches, see urlRegexps. The lists write theirs for
// JavaScript: one that is not also of the syntax of package regexp is refused.
func (h *hostRules) addURLRegexp(expr string) error {
	if expr == "" {
		return errNotHost
	}
	compiled, err := regexp.Compile(expr)
	if err != nil {
		return err
	}
	h.urls = append(h.urls, compiled)
	return nil
}

// urlRegexps matches a connection by regular expressions on URLs: they are tried on the URL of the root of its host,
// over http and over https, which is all of the URLs asked through it that a connection tells.
type urlRegexps struct {
	exprs []*regexp.Regexp
	// hosts tells that the expressions are tried on the host itself as well, for the lists that write them of hosts.
	hosts bool
}

func (u urlRegexps) Match(_ context.Context, _ *route.Env, r *route.Request) route.Result {
	host := r.Domain
	if host == "" {
		if !r.Sniffed {
			return route.Sniff
		}
		if !r.Addr.IsValid() {
			return route.No
		}
		if host = r.Addr.String(); r.Addr.Is6() {
			host = "[" + host + "]"
		}
	}
	candidates := []string{"http://" + host + "/", "https://" + host + "/"}
	if u.hosts {
		candidates = append(candidates, host)
	}
	for _, expr := range u.exprs {
		for _, candidate := range candidates {
			if expr.MatchString(candidate) {
				return route.Yes
			}
		}
	}
	return route.No
}
