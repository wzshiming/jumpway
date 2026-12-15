// Package metrics counts the traffic of the rules: per rule, hop of the way and target, with the process that opened
// each connection (from package sockowner) and the names its addresses resolved from. The Registry wraps the dialers
// of the engine, Snapshot is what the web UI shows, and the collector exposes the same counters to Prometheus.
package metrics
