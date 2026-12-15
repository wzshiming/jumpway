package processes

import (
	"net/netip"
	"sort"
	"time"

	"github.com/wzshiming/jumpway/metrics"
)

// maxObserved is how many observed targets are kept; the one seen longest ago goes first.
const maxObserved = 4096

// maxObservedProcesses is how many process names an observed target lists.
const maxObservedProcesses = 8

// ObservedReport lists the peers local processes reached without jumpway, as scans of the system's
// sockets saw them: those of the TCP and UDP sockets the processes report calls direct.
type ObservedReport struct {
	Targets []ObservedTarget `json:"targets"`
	// Evicted counts targets dropped to keep the list bounded.
	Evicted int `json:"evicted"`
}

// ObservedTarget is one peer address and its transport.
type ObservedTarget struct {
	// Network is tcp or udp.
	Network string `json:"network"`
	Address string `json:"address"`
	// Host is the name a DNS reply through the TUN or TPROXY entry last answered with Address's IP.
	Host string `json:"host,omitempty"`
	// Processes names the processes seen connected to it, at most eight.
	Processes []string `json:"processes"`
	// Connections counts the distinct sockets seen connected to it.
	Connections int `json:"connections"`
	// Open counts the sockets connected to it in the latest scan.
	Open      int       `json:"open"`
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
}

type observedKey struct {
	network string
	addr    netip.AddrPort
}

type socketKey struct {
	proto  string
	local  netip.AddrPort
	remote netip.AddrPort
}

type observedEntry struct {
	target ObservedTarget
	// processes is the set of names in target.Processes.
	processes map[string]bool
}

// observed accumulates the direct sockets of successive scans. Scans only run while a page asks
// for them, so it holds what was seen then, and misses sockets opened and closed between scans.
type observed struct {
	since   time.Time
	entries map[observedKey]*observedEntry
	// sockets are the direct sockets of the latest scan, so that one lasting several scans counts once.
	sockets map[socketKey]bool
	evicted int
}

// direct is a direct socket and the name of the process that holds it.
type direct struct {
	socket
	name string
}

// record adds the direct sockets of a scan at now. Rule targets are left out: a socket the TUN or
// TPROXY entry captured reads as direct until the rule's dial completes, as the rule counts it only then.
func (o *observed) record(now, since time.Time, sockets []direct, targets map[metrics.TargetAddress]bool, host func(netip.Addr) string) {
	if !since.Equal(o.since) {
		o.since = since
		o.entries = nil
		o.sockets = nil
		o.evicted = 0
	}
	if o.entries == nil {
		o.entries = make(map[observedKey]*observedEntry)
	}
	ruleTarget := make(map[observedKey]bool, len(targets))
	for target := range targets {
		if addr, err := netip.ParseAddrPort(target.Address); err == nil {
			ruleTarget[observedKey{target.Network, netip.AddrPortFrom(addr.Addr().Unmap(), addr.Port())}] = true
		}
	}
	for _, entry := range o.entries {
		entry.target.Open = 0
	}
	current := make(map[socketKey]bool, len(sockets))
	for _, s := range sockets {
		key := observedKey{s.proto, s.remote}
		if ruleTarget[key] {
			delete(o.entries, key)
			continue
		}
		entry := o.entries[key]
		if entry == nil {
			if len(o.entries) >= maxObserved {
				o.evictOldest()
			}
			entry = &observedEntry{
				target:    ObservedTarget{Network: s.proto, Address: s.remote.String(), Processes: []string{}, FirstSeen: now},
				processes: make(map[string]bool),
			}
			o.entries[key] = entry
		}
		sk := socketKey{s.proto, s.local, s.remote}
		if !current[sk] {
			current[sk] = true
			entry.target.Open++
			if !o.sockets[sk] {
				entry.target.Connections++
			}
		}
		entry.target.LastSeen = now
		if s.name != "" && !entry.processes[s.name] && len(entry.target.Processes) < maxObservedProcesses {
			entry.processes[s.name] = true
			entry.target.Processes = append(entry.target.Processes, s.name)
			sort.Strings(entry.target.Processes)
		}
	}
	for key := range ruleTarget {
		delete(o.entries, key)
	}
	o.sockets = current
	for key, entry := range o.entries {
		entry.target.Host = host(key.addr.Addr())
	}
}

func (o *observed) evictOldest() {
	var oldest observedKey
	var found bool
	for key, entry := range o.entries {
		if !found || entry.target.LastSeen.Before(o.entries[oldest].target.LastSeen) {
			oldest, found = key, true
		}
	}
	if found {
		delete(o.entries, oldest)
		o.evicted++
	}
}

func (o *observed) report() ObservedReport {
	report := ObservedReport{Targets: make([]ObservedTarget, 0, len(o.entries)), Evicted: o.evicted}
	for _, entry := range o.entries {
		target := entry.target
		target.Processes = append([]string{}, target.Processes...)
		report.Targets = append(report.Targets, target)
	}
	sort.Slice(report.Targets, func(i, j int) bool {
		a, b := report.Targets[i], report.Targets[j]
		if !a.LastSeen.Equal(b.LastSeen) {
			return a.LastSeen.After(b.LastSeen)
		}
		if a.Network != b.Network {
			return a.Network < b.Network
		}
		return a.Address < b.Address
	})
	return report
}

// observable reports whether a direct socket is a connection to its peer: an established TCP
// socket, which leaves out a dial still in progress or a connection closing, or a connected UDP socket.
func observable(s socket) bool {
	if !s.remote.IsValid() {
		return false
	}
	return s.proto == "udp" || s.state == "ESTABLISHED"
}
