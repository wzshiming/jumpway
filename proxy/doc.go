// Package proxy is the network plumbing of a rule, free of its config: it dials through a way of proxy hops
// (chain.go, balancer.go, retry.go, logdialer.go), listens at the far side of one (listen.go), serves proxy protocols
// or forwards to a fixed target on a listener (proxy.go, schemes.go, forward.go), and keeps a listener served across
// failures (serve.go).
//
// The client a dial is made for travels in its context (client.go), so that package metrics attributes the traffic
// to it.
package proxy
