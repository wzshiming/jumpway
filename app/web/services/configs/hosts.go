package configs

import "github.com/wzshiming/bored/client"

// MaxSystemHostsEntries is the most entries GetSystemHosts returns: a hosts file that blocks domains may map many more.
const MaxSystemHostsEntries = 1000

// SystemHosts is the hosts file of the system, by which a DNS with system_hosts answers before its servers, as JumpWay
// reads it.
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

// systemHostsPath is the path of the hosts file of the system, see SystemHostsPath; tests replace it.
var systemHostsPath = SystemHostsPath

// GetSystemHosts reads the hosts file of the system as the system_hosts of a DNS answers by it, whether any is on or not
// #route:"GET /system-hosts"#
func (s *ConfigsService) GetSystemHosts() (systemHosts *SystemHosts, err error) {
	path := systemHostsPath()
	systemHosts = &SystemHosts{Path: path, Entries: []HostsEntry{}}
	entries, err := readHosts(path)
	if err != nil {
		systemHosts.Error = err.Error()
		return systemHosts, nil
	}
	systemHosts.Total = len(entries)
	systemHosts.Entries = append(systemHosts.Entries, entries[:min(len(entries), MaxSystemHostsEntries)]...)
	return systemHosts, nil
}

// ListHostsFileStatus tells the state of the hosts files of each DNS that has any, by the name of the DNS, sorted by it: how many domains each maps, when it was last read, why that failed, and whether its URL is being downloaded
// #route:"GET /dns/hosts-files/status"#
func (s *ConfigsService) ListHostsFileStatus() (statuses []client.List, err error) {
	statuses = s.control.HostsFiles()
	if statuses == nil {
		statuses = []client.List{}
	}
	return statuses, nil
}

// RefreshHostsFiles reads the hosts files of a DNS again, or has their URLs downloaded again without waiting for them; the status tells when it is done
// #route:"POST /dns/{name}/hosts-files/refresh"#
func (s *ConfigsService) RefreshHostsFiles(name string /* #name:"name"# */) (err error) {
	return s.control.RefreshHostsFiles(name)
}
