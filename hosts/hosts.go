// Package hosts answers the DNS queries of the TUN and TPROXY entries of the domains it maps to addresses, as a hosts
// file would: the A and AAAA queries of such a domain get its addresses at once, and the PTR query of such an address
// its domain, without asking a server.
//
// A Table maps the domains of the dns settings, which may be patterns of the domains of the rules, and those of a
// hosts file, see Parse; a File is a hosts file read again when it changes, as the one of the system, see SystemPath;
// Sources ask several in turn; and Middleware answers the queries of a dns.Handler by one.
package hosts

import (
	"cmp"
	"net/netip"
	"path"
	"slices"
	"strings"
)

// Source maps domains to addresses, and addresses back to a domain: a *Table, a *File or Sources.
type Source interface {
	// Lookup returns the addresses of domain, in lower case without its trailing dot, and whether the Source maps
	// domain: a domain it maps has an address, of one family at least.
	Lookup(domain string) ([]netip.Addr, bool)
	// Name returns the domain addr maps back to, the answer of its PTR query, and whether there is one.
	Name(addr netip.Addr) (string, bool)
}

// Sources ask each Source in turn: the first that maps a domain, or an address, answers for it.
type Sources []Source

// Lookup returns the addresses of domain of the first Source that maps it.
func (s Sources) Lookup(domain string) ([]netip.Addr, bool) {
	for _, source := range s {
		if addrs, ok := source.Lookup(domain); ok {
			return addrs, true
		}
	}
	return nil, false
}

// Name returns the domain of addr of the first Source that maps it back.
func (s Sources) Name(addr netip.Addr) (string, bool) {
	for _, source := range s {
		if name, ok := source.Name(addr); ok {
			return name, true
		}
	}
	return "", false
}

// Table maps domains to addresses: a domain, its addresses alone, and a pattern with "*", which matches any characters,
// dots included, as the domains of the rules write them, the addresses of every domain it matches that no domain of
// the Table is. Of the patterns that match a domain, the one of the most characters other than "*" answers, and of
// those with as many the first in order. An address maps back to the first domain, in order, that it is an address
// of; a pattern maps none back. A nil *Table maps nothing. A Table is not changed once made, and is safe for
// concurrent use.
type Table struct {
	exact map[string][]netip.Addr
	wild  []wildEntry
	names map[netip.Addr]string
	// order are the domains and the patterns in the order they first came in, for Entries.
	order []string
}

// wildEntry is a pattern of a Table and its addresses.
type wildEntry struct {
	pattern string
	addrs   []netip.Addr
}

// Entry is a domain, or a pattern, of a Table and its addresses.
type Entry struct {
	Domain    string
	Addresses []netip.Addr
}

// New returns the Table of entries, in their order: the domains are taken in lower case without a trailing dot, the
// IPv4 addresses mapped into IPv6 as IPv4 ones, and the addresses of a domain that repeats, or that repeat, once each,
// in the order they first come in; an entry without an address, or with a domain that is empty, is left out.
func New(entries []Entry) *Table {
	t := &Table{exact: map[string][]netip.Addr{}, names: map[netip.Addr]string{}}
	wild := map[string]int{}
	for _, entry := range entries {
		domain := Normalize(entry.Domain)
		if domain == "" || len(entry.Addresses) == 0 {
			continue
		}
		if _, ok := t.exact[domain]; !ok {
			if _, ok := wild[domain]; !ok {
				t.order = append(t.order, domain)
			}
		}
		if strings.Contains(domain, "*") {
			index, ok := wild[domain]
			if !ok {
				index = len(t.wild)
				wild[domain] = index
				t.wild = append(t.wild, wildEntry{pattern: domain})
			}
			t.wild[index].addrs = appendNew(t.wild[index].addrs, entry.Addresses)
			continue
		}
		t.exact[domain] = appendNew(t.exact[domain], entry.Addresses)
		for _, addr := range entry.Addresses {
			if _, ok := t.names[addr.Unmap()]; !ok {
				t.names[addr.Unmap()] = domain
			}
		}
	}
	// Stable: of the patterns with as many characters other than "*", the first in order stays first.
	slices.SortStableFunc(t.wild, func(a, b wildEntry) int { return cmp.Compare(literal(b.pattern), literal(a.pattern)) })
	return t
}

// appendNew appends to addrs those of more it does not hold yet, unmapped, in their order.
func appendNew(addrs, more []netip.Addr) []netip.Addr {
	for _, addr := range more {
		if addr = addr.Unmap(); addr.IsValid() && !slices.Contains(addrs, addr) {
			addrs = append(addrs, addr)
		}
	}
	return addrs
}

// literal is the number of characters of pattern other than "*", which tells how narrow a pattern is.
func literal(pattern string) int { return len(pattern) - strings.Count(pattern, "*") }

// Lookup returns the addresses of domain: those of the domain itself, or else those of the first pattern that matches
// it, see Table.
func (t *Table) Lookup(domain string) ([]netip.Addr, bool) {
	if t == nil || domain == "" {
		return nil, false
	}
	if addrs, ok := t.exact[domain]; ok {
		return addrs, true
	}
	for _, w := range t.wild {
		// No domain has a "/", which is all path.Match tells apart from the characters "*" matches.
		if ok, _ := path.Match(w.pattern, domain); ok {
			return w.addrs, true
		}
	}
	return nil, false
}

// Name returns the first domain addr is an address of.
func (t *Table) Name(addr netip.Addr) (string, bool) {
	if t == nil {
		return "", false
	}
	name, ok := t.names[addr.Unmap()]
	return name, ok
}

// Entries are the domains and the patterns of t with their addresses, in the order they first came in.
func (t *Table) Entries() []Entry {
	if t == nil {
		return nil
	}
	entries := make([]Entry, 0, len(t.order))
	for _, domain := range t.order {
		addrs, ok := t.exact[domain]
		if !ok {
			for _, w := range t.wild {
				if w.pattern == domain {
					addrs = w.addrs
					break
				}
			}
		}
		entries = append(entries, Entry{Domain: domain, Addresses: slices.Clone(addrs)})
	}
	return entries
}

// Len is the number of the domains and the patterns of t.
func (t *Table) Len() int {
	if t == nil {
		return 0
	}
	return len(t.exact) + len(t.wild)
}

// Normalize is name as a Source looks it up: in lower case, without its trailing dot.
func Normalize(name string) string {
	return strings.ToLower(strings.TrimSuffix(name, "."))
}
