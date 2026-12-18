package configs

import (
	"github.com/wzshiming/jumpway/hosts"
)

// MaxSystemHostsEntries is the most entries GetSystemHosts returns: a hosts file that blocks domains may map many more.
const MaxSystemHostsEntries = 1000

// SystemHosts is the hosts file of the system, by which dns.system_hosts has the TUN and TPROXY entries answer the
// DNS queries they capture, as JumpWay reads it.
type SystemHosts struct {
	// Path is the path of the file.
	Path string `json:"path"`
	// Entries are its domains with their addresses, in the order of the file, the first MaxSystemHostsEntries of them.
	Entries []HostsEntry `json:"entries"`
	// Total is the number of its domains, of which Entries may hold fewer.
	Total int `json:"total"`
	// Error is why the file cannot be read, which then maps no domain.
	Error string `json:"error,omitempty"`
}

// HostsEntry is a domain of a hosts file and its addresses.
type HostsEntry struct {
	Domain    string   `json:"domain"`
	Addresses []string `json:"addresses"`
}

// systemHostsPath is the path of the hosts file of the system, see hosts.SystemPath; tests replace it.
var systemHostsPath = hosts.SystemPath

// GetSystemHosts reads the hosts file of the system as dns.system_hosts answers by it, whether it is on or not
// #route:"GET /system-hosts"#
func (s *ConfigsService) GetSystemHosts() (systemHosts *SystemHosts, err error) {
	path := systemHostsPath()
	systemHosts = &SystemHosts{Path: path, Entries: []HostsEntry{}}
	table, err := hosts.ReadFile(path)
	if err != nil {
		systemHosts.Error = err.Error()
		return systemHosts, nil
	}
	entries := table.Entries()
	systemHosts.Total = len(entries)
	for _, entry := range entries[:min(len(entries), MaxSystemHostsEntries)] {
		addresses := make([]string, 0, len(entry.Addresses))
		for _, addr := range entry.Addresses {
			addresses = append(addresses, addr.String())
		}
		systemHosts.Entries = append(systemHosts.Entries, HostsEntry{Domain: entry.Domain, Addresses: addresses})
	}
	return systemHosts, nil
}
