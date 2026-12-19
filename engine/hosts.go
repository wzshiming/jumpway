package engine

import (
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/hosts"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/log"
)

// hostsOf are the hosts of group a query it answers is answered by first: those of its hosts, then its hosts files,
// files, then the hosts file of the system, system, with its system_hosts; nil without any.
func hostsOf(group config.DNSGroup, files hosts.Source, system func() *hosts.File) hosts.Sources {
	var sources hosts.Sources
	if table := hosts.New(group.HostEntries()); table.Len() != 0 {
		sources = append(sources, table)
	}
	if len(group.HostsFiles) != 0 && files != nil {
		sources = append(sources, files)
	}
	if group.SystemHosts {
		sources = append(sources, system())
	}
	return sources
}

// systemHosts returns the hosts file of the system, read once now, so that a file that cannot be read is told of at
// the reload rather than at a query, and whose reads that fail later are logged; the DNS that answer by it share it.
func systemHosts() func() *hosts.File {
	var file *hosts.File
	return func() *hosts.File {
		if file == nil {
			path := hosts.SystemPath()
			// Off the query, which the alert of the error would hold up.
			file = hosts.NewFile(path, func(err error) { go log.Error(err, i18n.OpenFile(), "file", path) })
			if err := file.Refresh(); err != nil {
				log.Error(err, i18n.OpenFile(), "file", path)
			}
		}
		return file
	}
}

// setHosts has the queries each DNS of settings answers answered by the hosts of that DNS from now on, see hostsOf: a
// change of them takes effect in the captures and the rules that run, without restarting them.
func (e *Engine) setHosts(settings config.DNS) {
	system := systemHosts()
	byName := make(map[string]hosts.Sources, len(settings.Groups))
	for _, group := range settings.Groups {
		byName[group.Name] = hostsOf(group, e.hostsFiles.Hosts(group.Name), system)
	}
	e.hosts.Store(&byName)
}

// hostsFor returns the hosts the queries of the DNS called name are answered by first, as they are at each call; nil
// for none, see setHosts.
func (e *Engine) hostsFor(name string) func() hosts.Source {
	return func() hosts.Source {
		if byName := e.hosts.Load(); byName != nil {
			if sources := (*byName)[name]; len(sources) != 0 {
				return sources
			}
		}
		return nil
	}
}
