package control

import (
	"net/netip"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/settings/config"
)

// systemProxyGOOS is the system whose bypass list systemBypass writes; the tests replace it.
var systemProxyGOOS = runtime.GOOS

// systemBypass is the bypass list of the system proxy for the no_proxy list, as the system takes it. Windows takes no
// CIDR there, but wildcards, and matches a name with no subdomain: it gets each IPv4 CIDR on an octet as a wildcard,
// such as 192.168.* for 192.168.0.0/16, each domain with its subdomains, as no_proxy matches them, and <local>, for
// the names with no dot; the entries it cannot write are returned as skipped. Elsewhere the list is taken as it is.
func systemBypass(noProxy []string, goos string) (list, skipped []string) {
	if goos != "windows" {
		return append([]string{}, noProxy...), nil
	}
	list = []string{}
	add := func(entries ...string) {
		for _, entry := range entries {
			if !slices.Contains(list, entry) {
				list = append(list, entry)
			}
		}
	}
	for _, entry := range noProxy {
		if prefix, err := config.ParseNetwork(entry); err == nil && strings.Contains(entry, "/") {
			if wildcards, ok := windowsWildcards(prefix); ok {
				add(wildcards...)
			} else {
				skipped = append(skipped, entry)
			}
			continue
		}
		if _, err := netip.ParseAddr(entry); err == nil || entry == "*" {
			add(entry)
			continue
		}
		domain := strings.TrimPrefix(strings.TrimPrefix(entry, "*"), ".")
		if domain == "" {
			skipped = append(skipped, entry)
			continue
		}
		if !strings.HasPrefix(entry, "*") && !strings.HasPrefix(entry, ".") {
			add(domain)
		}
		add("*." + domain)
	}
	add("<local>")
	return list, skipped
}

// maxWildcards is the most wildcards a network not on an octet is written as.
const maxWildcards = 16

// windowsWildcards are prefix as Windows writes it in its bypass list: a single address as itself, an IPv4 network
// on an octet as its octets and *, such as 192.168.*, and one that is not as the wildcards of the networks on the
// next octet it holds, when they are maxWildcards at most, such as 172.16.* to 172.31.* for 172.16.0.0/12. Other
// networks, and those of IPv6, have none.
func windowsWildcards(prefix netip.Prefix) ([]string, bool) {
	addr := prefix.Addr()
	if prefix.IsSingleIP() {
		return []string{addr.String()}, true
	}
	bits := prefix.Bits()
	if !addr.Is4() || bits < 8 {
		return nil, false
	}
	octet := (bits + 7) / 8
	count := 1 << (octet*8 - bits)
	if count > maxWildcards {
		return nil, false
	}
	octets := addr.As4()
	wildcards := make([]string, 0, count)
	for i := 0; i < count; i++ {
		parts := make([]string, 0, octet)
		for j, value := range octets[:octet] {
			if j == octet-1 {
				value += byte(i)
			}
			parts = append(parts, strconv.Itoa(int(value)))
		}
		wildcards = append(wildcards, strings.Join(parts, ".")+".*")
	}
	return wildcards, true
}

// systemBypassOf is systemBypass for this system, logging the entries it skips.
func systemBypassOf(noProxy []string) []string {
	list, skipped := systemBypass(noProxy, systemProxyGOOS)
	if len(skipped) != 0 {
		log.Info("System proxy bypass leaves out the no_proxy entries the system cannot take", "entries", skipped)
	}
	return list
}
