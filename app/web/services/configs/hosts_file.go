package configs

import (
	"bufio"
	"cmp"
	"errors"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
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

// parseHosts reads a hosts file as the runtime does: each line an address and the names it maps to that address, "#"
// starting a comment. A name has the addresses of every line it is on, once each, and the names are in the order they
// first come in. A line whose address does not parse, or has a zone, is left out, and so is a name with "*".
func parseHosts(r io.Reader) ([]HostsEntry, error) {
	var entries []HostsEntry
	index := map[string]int{}
	reader := bufio.NewReader(r)
	for first := true; ; first = false {
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		if first {
			line = strings.TrimPrefix(line, "\ufeff")
		}
		line, _, _ = strings.Cut(line, "#")
		if fields := strings.Fields(line); len(fields) > 1 {
			if addr, err := netip.ParseAddr(fields[0]); err == nil && addr.Zone() == "" {
				address := addr.Unmap().String()
				for _, name := range fields[1:] {
					name = strings.ToLower(strings.TrimSuffix(name, "."))
					if name == "" || strings.Contains(name, "*") {
						continue
					}
					i, ok := index[name]
					if !ok {
						i = len(entries)
						index[name] = i
						entries = append(entries, HostsEntry{Domain: name})
					}
					if !slices.Contains(entries[i].Addresses, address) {
						entries[i].Addresses = append(entries[i].Addresses, address)
					}
				}
			}
		}
		if err != nil {
			return entries, nil
		}
	}
}
