package lists

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/wzshiming/jumpway/route"
)

// FormatSwitchy is the format of the rule lists of SwitchyOmega, and of Proxy Switchy before it, see decodeSwitchy.
const FormatSwitchy = "switchy"

// switchyResult is the option of FormatSwitchy that names the results the list is made of.
const switchyResult = "result"

func init() {
	RegisterFormat(Format{Name: FormatSwitchy, Options: []string{switchyResult}, New: newSwitchy})
}

// newSwitchy is Format.New of FormatSwitchy. Its option result names the results, the profiles after the "+" of a
// list "@with result", whose conditions make the list.
func newSwitchy(options Options) (Decoder, error) {
	results := map[string]bool{}
	for _, result := range options[switchyResult] {
		if result = strings.ToLower(strings.TrimSpace(result)); result == "" {
			return nil, fmt.Errorf("option %s names an empty result", switchyResult)
		}
		results[result] = true
	}
	return func(r io.Reader, b *Builder) error { return decodeSwitchy(r, b, results) }, nil
}

// switchyRule is one condition of a list.
type switchyRule struct {
	// kind is the kind of the condition, one of the switchy constants, and pattern what it matches.
	kind, pattern string
	// result is the profile the condition leads to, in a list with results.
	result string
	// exclusive tells a condition that leads out of the list, written after a "!".
	exclusive bool
}

// The kinds of conditions that are read; SwitchyOmega has others, of the time and of the depth of a host.
const (
	switchyHostWildcard = "HostWildcard"
	switchyHostRegex    = "HostRegex"
	switchyURLWildcard  = "UrlWildcard"
	switchyURLRegex     = "UrlRegex"
	switchyKeyword      = "Keyword"
	switchyIP           = "Ip"
	switchyTrue         = "True"
	switchyFalse        = "False"
)

// switchyKinds has the kind of each name a condition may give it, in upper case, as SwitchyOmega abbreviates them.
var switchyKinds = func() map[string]string {
	kinds := map[string]string{}
	for kind, names := range map[string]string{
		switchyHostWildcard: " H W HW Wild Wildcard Host HostW HWild HWildcard HostWild HostWildcard",
		switchyHostRegex:    "R HR Regex HostR HRegex HostRegex",
		switchyURLWildcard:  "UW UWild UWildcard UrlW UrlWild UrlWildcard",
		switchyURLRegex:     "UR URegex UrlR UrlRegex",
		switchyKeyword:      "K KW Keyword",
		switchyIP:           "Ip",
		switchyTrue:         "True",
		switchyFalse:        "False Disabled",
	} {
		for name := range strings.FieldsSeq(names) {
			kinds[strings.ToUpper(name)] = kind
		}
	}
	// A condition without a name is one on the host.
	kinds[""] = switchyHostWildcard
	return kinds
}()

// decodeSwitchy reads a rule list of SwitchyOmega, one condition per line with comments after a ";", or the list of
// Proxy Switchy it reads as well, between "#BEGIN" and "#END". The conditions are read for the hosts they name, see
// hostRules, and a condition of a path of a host stands for the host:
//
//   - *.example.com, or "HostWildcard: *.example.com", is example.com and the domains under it, and a pattern
//     without "*." the hosts it matches whole; several are separated by "|";
//   - "HostRegex:" is the hosts a regular expression matches, "UrlWildcard:" and "UrlRegex:" those of the URLs a
//     pattern or an expression matches, "Keyword:" those of the URLs with a text, and "Ip:" a network;
//   - a "!" before a condition makes it an exception: its hosts are not of the list.
//
// A list "@with result" gives each condition the profile it leads to, after a "+": the list is made of the conditions
// whose result is one of results, or, without results, of all but those that lead to "direct" or to the profile of
// the last line, "*", which is that of everything else. The others are its exceptions, wherever they stand: a list
// has no order, so a condition that SwitchyOmega would not reach behind a wider one is an exception all the same.
// The conditions of the time and of the depth of a host are not read.
func decodeSwitchy(r io.Reader, b *Builder, results map[string]bool) error {
	content, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	text := strings.TrimPrefix(string(content), "\ufeff")
	var rules []switchyRule
	withResult, fallback := false, ""
	if !strings.HasPrefix(text, "[SwitchyOmega Conditions") && (strings.HasPrefix(text, "#") || strings.Contains(text, "\n#")) {
		rules = parseSwitchyLegacy(text)
	} else {
		rules, withResult, fallback = parseSwitchyOmega(text, b)
	}
	if fallback == "" {
		fallback = "direct"
	}
	include, except := &hostRules{set: b.Set()}, &hostRules{set: b.Except().Set()}
	for _, rule := range rules {
		listed := !rule.exclusive
		if withResult {
			result := rule.result
			if rule.exclusive {
				// It leads where everything else does.
				result = fallback
			}
			if result = strings.ToLower(result); len(results) != 0 {
				listed = results[result]
			} else {
				listed = result != "direct" && result != strings.ToLower(fallback)
			}
		}
		if listed {
			b.Entry(addSwitchy(include, rule, true))
		} else {
			b.Entry(addSwitchy(except, rule, false))
		}
	}
	include.flush(b, false)
	except.flush(b.Except(), false)
	return nil
}

// parseSwitchyOmega reads the conditions of a list of SwitchyOmega, whether they have results, and the result of
// everything else, that of the line "*". A line that is no condition is counted in b as left out.
func parseSwitchyOmega(text string, b *Builder) (rules []switchyRule, withResult bool, fallback string) {
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '[' || line[0] == ';' {
			continue
		}
		if line[0] == '@' {
			directive, feature, _ := strings.Cut(line[1:], " ")
			if feature = strings.ToUpper(strings.TrimSpace(feature)); strings.EqualFold(directive, "with") && (feature == "RESULT" || feature == "RESULTS") {
				withResult = true
			}
			continue
		}
		var rule switchyRule
		if line[0] == '!' {
			rule.exclusive = true
			line = strings.TrimSpace(line[1:])
		} else if withResult {
			i := strings.LastIndex(line, " +")
			if i < 0 {
				b.Entry(errors.New("has no result"))
				continue
			}
			rule.result = strings.TrimSpace(line[i+2:])
			if line = strings.TrimSpace(line[:i]); line == "*" {
				fallback = rule.result
			}
		}
		kind, pattern := "", line
		if i := strings.IndexByte(line, ' '); i > 0 && line[i-1] == ':' {
			kind, pattern = line[:i-1], strings.TrimSpace(line[i+1:])
		} else if i < 0 && strings.HasSuffix(line, ":") {
			kind, pattern = line[:len(line)-1], ""
		}
		rule.kind, rule.pattern = switchyKinds[strings.ToUpper(kind)], pattern
		if rule.kind == switchyFalse {
			// A condition that is switched off.
			continue
		}
		if rule.kind == "" {
			b.Entry(fmt.Errorf("a condition %q is not read", kind))
			continue
		}
		rules = append(rules, rule)
	}
	return rules, withResult, fallback
}

// parseSwitchyLegacy reads the conditions of a list of Proxy Switchy: patterns of URLs under "[Wildcard]" and regular
// expressions of them under "[RegExp]", between "#BEGIN" and "#END".
func parseSwitchyLegacy(text string) (rules []switchyRule) {
	begun, section := false, "WILDCARD"
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == ';' {
			continue
		}
		if !begun {
			begun = strings.EqualFold(line, "#BEGIN")
			continue
		}
		if strings.EqualFold(line, "#END") {
			break
		}
		if line[0] == '[' && line[len(line)-1] == ']' {
			section = strings.ToUpper(line[1 : len(line)-1])
			continue
		}
		var rule switchyRule
		if line[0] == '!' {
			rule.exclusive = true
			line = line[1:]
		}
		switch section {
		case "WILDCARD":
			// As SwitchyOmega reads them: a pattern is one of a part of the URL, unless an "@" says it is the whole.
			if whole, ok := strings.CutPrefix(line, "@"); ok {
				line = whole
			} else {
				if strings.Index(line, "://") <= 0 && !strings.HasPrefix(line, "*") {
					line = "*" + line
				}
				if !strings.HasSuffix(line, "*") {
					line += "*"
				}
			}
			rule.kind, rule.pattern = switchyURLWildcard, line
		case "REGEXP":
			rule.kind, rule.pattern = switchyURLRegex, line
		default:
			continue
		}
		rules = append(rules, rule)
	}
	return rules
}

// addSwitchy adds the hosts of the condition rule to rules. listed tells the side of what the list holds from that of
// its exceptions: there a condition of a part of a host stands for the host, and one of everything is everything.
func addSwitchy(rules *hostRules, rule switchyRule, listed bool) error {
	everything := func() error {
		// What leads everything out of the list is no exception of it: it is what the list is a list against.
		if listed {
			rules.everything = true
		}
		return nil
	}
	alternatives := func(add func(pattern string) error) error {
		var errs []error
		for pattern := range strings.SplitSeq(rule.pattern, "|") {
			switch pattern = strings.TrimSpace(pattern); {
			case pattern == "":
			case strings.Trim(pattern, "*") == "":
				errs = append(errs, everything())
			default:
				errs = append(errs, add(pattern))
			}
		}
		if len(errs) == 0 {
			return errNotHost
		}
		return errors.Join(errs...)
	}
	switch rule.kind {
	case switchyHostWildcard:
		return alternatives(rules.addWildcard)
	case switchyURLWildcard:
		return alternatives(func(pattern string) error { return rules.addURLWildcard(pattern, listed) })
	case switchyHostRegex:
		return rules.set.Domains().AddRegexp(rule.pattern)
	case switchyURLRegex:
		return rules.addURLRegexp(rule.pattern)
	case switchyKeyword:
		return rules.addURLText(rule.pattern, listed)
	case switchyIP:
		prefix, err := route.ParsePrefix(rule.pattern)
		if err != nil {
			return err
		}
		return rules.set.AddPrefix(prefix)
	case switchyTrue:
		return everything()
	}
	return errNotHost
}
