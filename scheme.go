package jumpway

import (
	"net/url"
	"strings"
)

// isSOCKS5 reports whether the hop URL address speaks SOCKS5, whatever layers it runs over.
func isSOCKS5(address string) bool {
	hop, err := url.Parse(address)
	if err != nil {
		return false
	}
	switch proxyScheme(hop) {
	case "socks5", "socks5h":
		return true
	}
	return false
}

// proxyScheme is the outermost layer of a hop's scheme, the proxy protocol it speaks, as socks5 is of socks5+tls.
func proxyScheme(hop *url.URL) string {
	scheme, _, _ := strings.Cut(strings.ToLower(hop.Scheme), "+")
	return scheme
}
