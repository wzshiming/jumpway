package tunproxy

import (
	"net/netip"

	"github.com/wzshiming/netflow/flags"
)

// BypassPrefixes keeps the entries of a NO_PROXY-style list that are IPs or CIDRs, as routes cannot match hostnames.
func BypassPrefixes(list []string) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, entry := range list {
		if prefix, err := flags.ParsePrefix(entry); err == nil {
			prefixes = append(prefixes, prefix)
		}
	}
	return prefixes
}
