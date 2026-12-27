package translate

import (
	"fmt"

	boredconfig "github.com/wzshiming/bored/config"
)

// dns writes the DNS groups as resolvers, and the fake addresses, whose empty fields keep the defaults.
func (t *translator) dns() {
	for i, group := range t.conf.DNS.Groups {
		field := fmt.Sprintf("dns.groups[%d]", i)
		resolver := boredconfig.Resolver{
			Name: t.names.ResolverOf(group.Name), Servers: group.Servers, ForwardWay: t.way(field+".rule", group.Rule),
			Direct: group.Direct, Idle: seconds(group.Idle), SystemHosts: group.SystemHosts,
		}
		if group.Default {
			t.out.DNS.Default = resolver.Name
		}
		for domain, addresses := range group.Hosts {
			if resolver.Hosts == nil {
				resolver.Hosts = map[string][]string{}
			}
			resolver.Hosts[domain] = addresses
		}
		for j, file := range group.HostsFiles {
			resolver.HostsFiles = append(resolver.HostsFiles, boredconfig.HostsFile{
				File: t.file(file.File), URL: file.URL,
				Download: t.download(fmt.Sprintf("%s.hosts_files[%d]", field, j), file.UpdateInterval, file.DownloadRule, file.DownloadDirect),
			})
		}
		t.out.DNS.Resolvers = append(t.out.DNS.Resolvers, resolver)
	}
	fake := t.conf.FakeIP
	t.out.DNS.FakeIP.Enabled = fake.Enabled
	if len(fake.Ranges) != 0 {
		t.out.DNS.FakeIP.Ranges = fake.Ranges
	}
	if len(fake.Filter) != 0 {
		t.out.DNS.FakeIP.Filter = fake.Filter
	}
}
