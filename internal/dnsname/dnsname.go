// Package dnsname reads the names of DNS questions.
package dnsname

import (
	"net/netip"
	"strconv"
	"strings"
)

// ReverseAddr returns the address a PTR query of domain, a name under in-addr.arpa or ip6.arpa in lower case without
// its trailing dot, asks for, and whether it asks for one.
func ReverseAddr(domain string) (netip.Addr, bool) {
	if rest, ok := strings.CutSuffix(domain, ".in-addr.arpa"); ok {
		labels := strings.Split(rest, ".")
		if len(labels) != 4 {
			return netip.Addr{}, false
		}
		var a [4]byte
		for i, label := range labels {
			n, err := strconv.ParseUint(label, 10, 8)
			if err != nil || len(label) > 1 && label[0] == '0' {
				return netip.Addr{}, false
			}
			a[3-i] = byte(n)
		}
		return netip.AddrFrom4(a), true
	}
	if rest, ok := strings.CutSuffix(domain, ".ip6.arpa"); ok {
		labels := strings.Split(rest, ".")
		if len(labels) != 32 {
			return netip.Addr{}, false
		}
		var a [16]byte
		for i, label := range labels {
			n, err := strconv.ParseUint(label, 16, 4)
			if err != nil || len(label) != 1 {
				return netip.Addr{}, false
			}
			// The first label is the last nibble.
			nibble := 31 - i
			a[nibble/2] |= byte(n) << (4 * (1 - nibble%2))
		}
		return netip.AddrFrom16(a), true
	}
	return netip.Addr{}, false
}
