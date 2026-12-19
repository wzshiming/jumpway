package lists

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/netip"

	"github.com/wzshiming/jumpway/hosts"
)

// formatHosts is the format the sources of a Manager of NewHosts are read in, see SourceStatus.Format.
const formatHosts = "hosts"

// NewHosts returns a Manager, as New does, whose lists are hosts files for the DNS rather than lists for the routes:
// each source is a hosts file, see hosts.Parse, and names no format. Its lists hold no entries, and are read by
// Manager.Hosts rather than Manager.Get.
func NewHosts(client *http.Client, log func(name string, source int, status SourceStatus)) *Manager {
	m := New(client, log)
	m.hosts = true
	return m
}

// decoder returns what reads the content of s: for a hosts file, nothing but the check that it names no format.
func (m *Manager) decoder(s Source) (Decoder, error) {
	if !m.hosts {
		return newDecoder(s.Format, s.Options)
	}
	if s.Format != "" || len(s.Options) != 0 {
		return nil, errors.New("a hosts file takes no format and no options")
	}
	return func(io.Reader, *Builder) error { return nil }, nil
}

// buildHosts reads content as a hosts file, and counts the domains it maps and the lines it leaves out.
func buildHosts(content []byte) (*hosts.Table, tally, error) {
	table, skipped, err := hosts.ParseCounted(bytes.NewReader(content))
	if err != nil {
		return nil, tally{}, err
	}
	return table, tally{read: table.Len(), skipped: skipped}, nil
}

// Hosts returns the hosts files of the list name of a Manager of NewHosts as they are at each lookup, the first that
// maps a domain answering for it: a list that is downloaded again, or a Configure that changes it, changes what it
// answers. It maps nothing while the list holds no file that was read, or there is no such list.
func (m *Manager) Hosts(name string) hosts.Source {
	return managedHosts{m: m, name: name}
}

// managedHosts is the Source of Manager.Hosts.
type managedHosts struct {
	m    *Manager
	name string
}

// current are the hosts files of the list as they are now.
func (h managedHosts) current() hosts.Sources {
	if h.m == nil {
		return nil
	}
	h.m.mu.Lock()
	l := h.m.lists[h.name]
	h.m.mu.Unlock()
	if l == nil {
		return nil
	}
	if files := l.hosts.Load(); files != nil {
		return *files
	}
	return nil
}

func (h managedHosts) Lookup(domain string) ([]netip.Addr, bool) { return h.current().Lookup(domain) }

func (h managedHosts) Name(addr netip.Addr) (string, bool) { return h.current().Name(addr) }
