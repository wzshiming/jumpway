package metrics

import (
	"net/url"
	"strings"
)

func redact(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "<invalid url>"
	}
	return parsed.Redacted()
}

// endpoint keeps scheme and host:port only, so targets group by the exit server they went through.
func endpoint(redacted string) string {
	parsed, err := url.Parse(redacted)
	if err != nil || parsed.Host == "" {
		return redacted
	}
	return parsed.Scheme + "://" + parsed.Host
}

// transport is tcp or udp, the transport of network: udp for udp, udp4 and udp6, tcp for the rest.
func transport(network string) string {
	if strings.HasPrefix(network, "udp") {
		return "udp"
	}
	return "tcp"
}
