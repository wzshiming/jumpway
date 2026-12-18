package tunproxy

import (
	"github.com/wzshiming/netflow/handler/dns"
)

// familyMiddleware is the middleware of a dns.Handler that takes the addresses of the families noIPv4 and noIPv6 out
// of its replies, none when neither is set.
func familyMiddleware(noIPv4, noIPv6 bool) []dns.Middleware {
	var filters []dns.Middleware
	if noIPv4 {
		filters = append(filters, dns.FilterA(nil))
	}
	if noIPv6 {
		filters = append(filters, dns.FilterAAAA(nil))
	}
	return filters
}
