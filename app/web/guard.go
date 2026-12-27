package web

import (
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
)

// guard keeps other web sites away from the web UI, which can change the config and so run the commands of cmd:
// hops on this machine:
//   - a cross-origin browser request that changes something, as a form or fetch of another site would send, is
//     refused (CSRF), see http.CrossOriginProtection;
//   - a request for a host name that is not this machine's is refused, so that a site whose name is made to resolve
//     to this machine (DNS rebinding) is not same-origin with the web UI and can neither read nor change it.
//
// webUIHost is the host of the configured web_ui, also allowed; it is only asked for a name not allowed otherwise.
func guard(h http.Handler, webUIHost func() string) http.Handler {
	hostname, _ := os.Hostname()
	hostname = normalizeHost(hostname)
	h = http.NewCrossOriginProtection().Handler(h)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowedHost(requestHost(r.Host), hostname, webUIHost) {
			http.Error(w, "host "+r.Host+" is not allowed: open the web UI at an IP address, localhost or the host of web_ui", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// allowedHost reports whether host, a request's normalized host name, names this machine: an IP address, which no
// other site can be same-origin with, localhost, the name of this machine, or the host of web_ui.
func allowedHost(host, hostname string, webUIHost func() string) bool {
	switch {
	case host == "":
		// HTTP/1.0 sends no Host; browsers always do.
		return true
	case host == "localhost" || strings.HasSuffix(host, ".localhost"):
		return true
	case hostname != "" && (host == hostname || host == hostname+".local"):
		return true
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	return host == normalizeHost(webUIHost())
}

// requestHost is the normalized host name of a Host header, without its port and the brackets of an IPv6 address.
func requestHost(hostport string) string {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = strings.TrimSuffix(strings.TrimPrefix(hostport, "["), "]")
	}
	return normalizeHost(host)
}

// normalizeHost lowercases a host name, trims the whitespace around it, as the address listened at has it, and drops the dot that ends a fully qualified one.
func normalizeHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
}
