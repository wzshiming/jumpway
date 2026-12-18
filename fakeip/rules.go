package fakeip

import (
	"github.com/wzshiming/netflow/rule"
)

// Rules are the rules of rules, a capture's, that decide the flows to fake addresses, whose real address is not known,
// by their domain: a rule of domains matches by them alone, its destination addresses, sets and @local left out; a rule
// of every destination is kept as it is; and a rule of destination addresses alone, which matches no flow to a domain,
// is left out, as the rule that captures the fake addresses themselves, see config.FakeIPRule. The rules are matched
// with the domain as rule.Traffic.Domain, as one sniffed.
func Rules(rules []rule.Rule) []rule.Rule {
	var kept []rule.Rule
	for _, r := range rules {
		switch {
		case r.AnyDestination():
		case len(r.Domains) != 0:
			r.Destinations, r.Sets, r.Local = nil, nil, false
		default:
			continue
		}
		kept = append(kept, r)
	}
	return kept
}

// SniffsProtocol reports whether a rule of m matches by the protocol of the traffic, which the client of a flow to a
// fake address tells by what it sends first, while its domain is known already.
func SniffsProtocol(m *rule.Matcher) bool {
	for _, r := range m.Rules() {
		if r.Protocol != rule.AnyProtocol {
			return true
		}
	}
	return false
}
