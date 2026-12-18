package engine

import (
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/hosts"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

// hostsOf are the hosts of settings the DNS queries of a capture are answered by first: those of dns.hosts, then the
// hosts file of the system with dns.system_hosts, whose reads that fail are logged; nil without either.
func hostsOf(settings config.DNS) hosts.Sources {
	var sources hosts.Sources
	if table := hosts.New(settings.HostEntries()); table.Len() != 0 {
		sources = append(sources, table)
	}
	if settings.SystemHosts {
		path := hosts.SystemPath()
		// Off the query, which the alert of the error would hold up.
		file := hosts.NewFile(path, func(err error) { go log.Error(err, i18n.OpenFile(), "file", path) })
		// Read now, so that a file that cannot be read is told of at the reload rather than at a query.
		if err := file.Refresh(); err != nil {
			log.Error(err, i18n.OpenFile(), "file", path)
		}
		sources = append(sources, file)
	}
	return sources
}

// setHosts has the DNS queries of the captures answered by the hosts of settings from now on, see hostsOf: a change
// of them takes effect in the capture that runs, without restarting it.
func (e *Engine) setHosts(settings config.DNS) {
	sources := hostsOf(settings)
	e.hosts.Store(&sources)
}

// currentHosts returns the hosts the DNS queries of the captures are answered by, nil for none, see setHosts.
func (e *Engine) currentHosts() hosts.Source {
	if sources := e.hosts.Load(); sources != nil && len(*sources) != 0 {
		return *sources
	}
	return nil
}
