package lists

import (
	"encoding/base64"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	// FormatABP is the format of the filter lists of Adblock Plus and of the blockers that read them, see decodeFilters.
	FormatABP = "abp"
	// FormatAutoProxy is the format of the rule lists of AutoProxy, as gfwlist is, see decodeFilters.
	FormatAutoProxy = "autoproxy"
)

func init() {
	RegisterFormat(Format{Name: FormatABP, New: newFilters(false), Detect: detectors[FormatABP]})
	RegisterFormat(Format{Name: FormatAutoProxy, New: newFilters(true), Detect: detectors[FormatAutoProxy]})
}

// newFilters is Format.New of FormatABP, or of FormatAutoProxy if autoproxy; neither takes options.
func newFilters(autoproxy bool) func(options Options) (Decoder, error) {
	return func(Options) (Decoder, error) {
		return func(r io.Reader, b *Builder) error { return decodeFilters(r, b, autoproxy) }, nil
	}
}

// decodeFilters reads a list of filters, one per line, as Adblock Plus writes them and AutoProxy took them over. A
// line that starts with "!" or with "[" is a comment, and the filters are read for the hosts they name, see hostRules:
//
//   - ||example.com is example.com and the domains under it;
//   - |https://example.com/ is that host alone, whatever its scheme, and may hold "*";
//   - /expression/ is the hosts whose root URL the regular expression matches;
//   - @@ before a filter makes it an exception: its hosts are not of the list, whatever else it holds.
//
// The two formats differ in what the browser lets them tell and a connection does not.
//
// FormatABP lists what to block, so a filter narrower than a host is left out rather than blocking the host: one of
// a path, and one with options after a "$" that narrow it to some requests, as $script or $domain=; the options
// that leave it whole, as $third-party, $popup, $document, $all and $important, are not read. A filter without "|"
// is a text of the URL, and is read only when it is the name of a host, which it then is alone, or the end of one, as
// .example.com is the domains under example.com; the rules that hide elements, with "##", are not filters of
// requests. As the lists made for DNS write them, a regular expression is tried on the host as well, and a "|"
// without a scheme is the start of the host. A filter with the option badfilter turns off the filter it is without it.
// What is left out of a list of filters is ignored, see filterError, unless it is not of their syntax.
//
// FormatAutoProxy lists what to send through a proxy, so a filter of a path stands for its host, unless it is an
// exception. A filter without "|" is a text of the URL: the host it names and the domains under it, as
// .example.com/path, or a word that the host has in it; one with "*" is a pattern of the URL. The whole list may be
// in base64, as gfwlist is published.
func decodeFilters(r io.Reader, b *Builder, autoproxy bool) error {
	content, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	text := strings.TrimPrefix(string(content), "\ufeff")
	if autoproxy {
		text = unwrapBase64(text)
	}
	include, except := &hostRules{set: b.Set()}, &hostRules{set: b.Except().Set()}
	var disabled map[string]bool
	if !autoproxy {
		disabled = badFilters(text)
	}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '!' || line[0] == '[' || !autoproxy && (line == "#" || strings.HasPrefix(line, "# ")) {
			continue
		}
		if _, ok := badFilter(line); ok && !autoproxy {
			// It holds nothing of its own.
			b.Entry(ignore(errBadFilter))
			continue
		}
		if disabled[line] {
			b.Entry(ignore(errDisabled))
			continue
		}
		if filter, ok := strings.CutPrefix(line, "@@"); ok {
			b.Entry(filterError(addFilter(except, filter, autoproxy, false)))
		} else {
			b.Entry(filterError(addFilter(include, line, autoproxy, autoproxy)))
		}
	}
	include.flush(b, !autoproxy)
	except.flush(b.Except(), !autoproxy)
	return nil
}

var (
	// errDisabled is why a filter that a filter with the option badfilter turns off is left out.
	errDisabled = errors.New("is turned off by a filter with $badfilter")
	// errBadFilter is why a filter with the option badfilter, which turns off another, adds nothing.
	errBadFilter = errors.New("turns off another filter")
)

// badFilters returns the filters of the lines of text that others turn off, see badFilter.
func badFilters(text string) map[string]bool {
	var disabled map[string]bool
	for line := range strings.Lines(text) {
		if filter, ok := badFilter(strings.TrimSpace(line)); ok {
			if disabled == nil {
				disabled = make(map[string]bool)
			}
			disabled[filter] = true
		}
	}
	return disabled
}

// badFilter returns the filter that line turns off, as ||example.com^$badfilter does ||example.com^: line without
// the option badfilter, which the lists of Adblock Plus and AdGuard have it written with.
func badFilter(line string) (string, bool) {
	i := strings.LastIndexByte(line, '$')
	if i < 0 || !filterOptions.MatchString(line[i+1:]) {
		return "", false
	}
	options := strings.Split(line[i+1:], ",")
	at := slices.IndexFunc(options, func(option string) bool { return strings.EqualFold(option, "badfilter") })
	if at < 0 {
		return "", false
	}
	options = slices.Delete(options, at, at+1)
	if len(options) == 0 {
		return line[:i], true
	}
	return line[:i+1] + strings.Join(options, ","), true
}

// filterError returns err, why a filter was left out, as ignore has it when the filter is well written and only tells
// what a connection does not: a rule that hides a part of a page, a filter of a path or of some requests where it is
// not widened to its host, and a text of URLs that names no host. A filter that is not of the syntax, as a host with
// what no host has or a regular expression that does not compile, is not understood.
func filterError(err error) error {
	if errors.Is(err, errNarrow) || errors.Is(err, errNotHost) {
		return ignore(err)
	}
	return err
}

// unwrapBase64 returns the text that text is the base64 of, or text itself when it is none.
func unwrapBase64(text string) string {
	// The alphabet of base64 has none of what every list of filters has.
	if strings.ContainsAny(text, "[|!.") {
		return text
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
	if err != nil || !utf8.Valid(decoded) {
		return text
	}
	return strings.TrimPrefix(string(decoded), "\ufeff")
}

// addFilter adds the hosts of filter, without its "@@", to rules. widen tells that a filter narrower than a host
// stands for the host.
func addFilter(rules *hostRules, filter string, autoproxy, widen bool) error {
	if len(filter) > 1 && filter[0] == '/' {
		end, options := cutRegexpFilter(filter, autoproxy)
		switch {
		case end < 0:
			// The text of a path.
			return errNotHost
		case options != "" && !filterOptionsKeepWhole(options):
			return errNarrow
		}
		return rules.addURLRegexp(filter[1:end])
	}
	if !autoproxy {
		if cosmeticFilter.MatchString(filter) {
			return errNotHost
		}
		if i := strings.LastIndexByte(filter, '$'); i >= 0 && filterOptions.MatchString(filter[i+1:]) {
			if !filterOptionsKeepWhole(filter[i+1:]) {
				return errNarrow
			}
			filter = filter[:i]
		}
	}
	if rest, ok := strings.CutPrefix(filter, "||"); ok {
		host, whole := cutFilterHost(rest)
		if !whole && !widen {
			return errNarrow
		}
		if strings.HasSuffix(host, ".") {
			// A name that ends where a label does, whatever follows it.
			host += "*"
		}
		return rules.addSuffix(host)
	}
	if rest, ok := strings.CutPrefix(filter, "|"); ok {
		if scheme, after, ok := strings.Cut(rest, "://"); ok && isSchemePattern(scheme) {
			host, whole := cutFilterHost(after)
			if !whole && !widen {
				return errNarrow
			}
			return rules.addWildcard(strictWildcard(host))
		}
		if autoproxy {
			// A URL starts with its scheme.
			return errNotHost
		}
		// As the lists made for DNS write it: the start of the host, and all of it when its end follows.
		host, whole := cutFilterHost(rest)
		if !whole {
			return errNotHost
		}
		if len(host) == len(rest) {
			host += "*"
		}
		return rules.addWildcard(strictWildcard(host))
	}
	if autoproxy {
		if strings.Contains(filter, "*") {
			// As AutoProxy reads it: a pattern of the URLs over http.
			return rules.addURLWildcard("http://*"+filter+"*", widen)
		}
		return rules.addURLText(filter, widen)
	}
	if rest, ok := strings.CutPrefix(filter, "://"); ok {
		// What follows the scheme of a URL is the start of its host, and all of it when its end follows.
		host, whole := cutFilterHost(rest)
		if !whole {
			return errNarrow
		}
		if len(host) == len(rest) {
			host += "*"
		}
		return rules.addWildcard(strictWildcard(host))
	}
	host, whole := cutFilterHost(filter)
	if host = normalizeHost(host); !whole {
		return errNotHost
	}
	if under, ok := strings.CutPrefix(host, "."); ok && isDomainName(under) {
		// The end of a host after a dot: the domains under it.
		rules.set.Domains().AddUnder(under)
		return nil
	}
	switch {
	case isDomainName(host):
		return rules.addExact(host)
	case hasWildcard(host) && isDomainName(strings.NewReplacer("*", "x", "?", "x").Replace(host)):
		// A pattern of the end of a host.
		return rules.addWildcard("*" + strings.TrimLeft(host, "*"))
	}
	return errNotHost
}

// cutRegexpFilter returns where the regular expression of filter, which starts with "/", ends, at the "/" after it,
// and the options that follow it after a "$", or -1 when filter is no regular expression. The first "/" after which
// nothing or options follow ends it, as the options may hold one of their own, as $header=name:/expression/ does.
func cutRegexpFilter(filter string, autoproxy bool) (int, string) {
	for end := 1; end < len(filter); end++ {
		if filter[end] != '/' || escaped(filter, end) {
			continue
		}
		if end == len(filter)-1 {
			return end, ""
		}
		if options, ok := strings.CutPrefix(filter[end+1:], "$"); ok && !autoproxy && filterOptions.MatchString(options) {
			return end, options
		}
	}
	return -1, ""
}

// escaped reports whether the character at i of expr is escaped: after an odd number of backslashes.
func escaped(expr string, i int) bool {
	n := 0
	for i > 0 && expr[i-1] == '\\' {
		n++
		i--
	}
	return n%2 == 1
}

// strictWildcard returns the pattern of hosts host for addWildcard, which reads a "*." it starts with as the domain
// after it as well: in a filter it is a label and its dot.
func strictWildcard(host string) string {
	if strings.HasPrefix(host, "*.") {
		return "*" + host
	}
	return host
}

var (
	// cosmeticFilter is what a rule that hides elements of a page has between the domains and the selector.
	cosmeticFilter = regexp.MustCompile(`#[@?$%]?#`)
	// filterOptions is what the options of a filter read as, after its "$".
	filterOptions = regexp.MustCompile(`^~?[\w-]+(=[^,]*)?(,~?[\w-]+(=[^,]*)?)*$`)
)

// filterOptionsKeepWhole reports whether every option of options, separated by commas, leaves a filter of a host one
// of the whole host for a connection: those the lists made for DNS drop from the filters they take over.
func filterOptionsKeepWhole(options string) bool {
	for option := range strings.SplitSeq(options, ",") {
		switch strings.ToLower(option) {
		case "important", "third-party", "3p", "document", "doc", "all", "popup", "network":
		default:
			return false
		}
	}
	return true
}

// cutFilterHost returns the host a filter starts with, and whether nothing but the end of the host follows it: "^",
// the separator of the filters, "/", or the end of the URL. A "*" before what no host has, as the query of
// example.com*&id=, ends the host, as what follows is more of the URL.
func cutFilterHost(filter string) (host string, whole bool) {
	i := strings.IndexAny(filter, "/^?|:")
	if i < 0 {
		i = len(filter)
	}
	if j := strings.IndexFunc(filter[:i], func(r rune) bool {
		return r < utf8.RuneSelf && !isHostChars(strings.ToLower(string(r)), true)
	}); j > 0 && filter[j-1] == '*' {
		// The "*" stands for the rest of the host, if any, as well.
		return filter[:j], false
	}
	if i == len(filter) {
		return filter, true
	}
	switch filter[i:] {
	case "^", "/", "^*", "/*", "^|", "|":
		return filter[:i], true
	}
	return filter[:i], false
}
