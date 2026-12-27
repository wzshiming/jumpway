package configs

import (
	"cmp"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/wzshiming/bored"
)

// SystemHostsPath is the path of the hosts file of the system: drivers\etc\hosts under the System32 folder on Windows.
func SystemHostsPath() string {
	if runtime.GOOS != "windows" {
		return "/etc/hosts"
	}
	return filepath.Join(cmp.Or(os.Getenv("SystemRoot"), `C:\Windows`), "System32", "drivers", "etc", "hosts")
}

// readHosts reads the hosts file at path, see parseHosts.
func readHosts(path string) ([]HostsEntry, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return parseHosts(file)
}

// parseHosts reads a hosts file as the runtime does, see bored.ParseHosts.
func parseHosts(r io.Reader) ([]HostsEntry, error) {
	read, err := bored.ParseHosts(r)
	if err != nil {
		return nil, err
	}
	var entries []HostsEntry
	for _, entry := range read {
		addresses := make([]string, len(entry.Addresses))
		for i, address := range entry.Addresses {
			addresses[i] = address.String()
		}
		entries = append(entries, HostsEntry{Domain: entry.Domain, Addresses: addresses})
	}
	return entries, nil
}
