// Package config is the configuration of the runtime: its YAML model (config.go, with one file per section: rule.go,
// udp.go, dns.go, capture.go and iplocation.go), its checks (validate.go, with those of rule.go, dns.go and capture.go
// in validate_rule.go, validate_dns.go and validate_capture.go) and the no_proxy list (noproxy.go, its downloads in
// noproxy_fetch.go). It neither knows where the configuration is kept nor writes it: that is up to the program that
// embeds the runtime.
package config
