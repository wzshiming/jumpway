package translate

import (
	"fmt"
	"slices"
	"strings"

	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/jumpway/settings/config"
)

// lists writes the lists, and the defaults of what is downloaded.
func (t *translator) lists() {
	for i, list := range t.conf.Lists {
		converted := boredconfig.List{Name: list.Name, Entries: list.Entries}
		for j, source := range list.Sources {
			converted.Sources = append(converted.Sources, boredconfig.Source{
				File: t.file(source.File), URL: source.URL, Format: source.Format, Options: valuesOf(source.Options),
				Download: t.download(fmt.Sprintf("lists[%d].sources[%d]", i, j), source.UpdateInterval, source.DownloadRule, source.DownloadDirect),
			})
		}
		t.out.Lists = append(t.out.Lists, converted)
	}
	defaults := t.conf.Defaults
	t.out.Download.ForwardWay = t.way("defaults.download_rule", defaults.DownloadRule)
	if interval := t.duration("defaults.update_interval", defaults.UpdateInterval); interval != 0 {
		t.out.Download.Interval = interval
	}
}

// download is how field is downloaded.
func (t *translator) download(field, interval, rule string, direct bool) boredconfig.Download {
	return boredconfig.Download{
		ForwardWay: t.way(field+".download_rule", rule), Direct: direct, Interval: t.duration(field+".update_interval", interval),
	}
}

func (t *translator) geoip() {
	location, out := t.conf.IPLocation, &t.out.GeoIP
	if location.Disabled {
		out.Enabled = new(false)
	}
	if location.CountrySource != "" {
		out.Country = location.CountrySource
	}
	if location.ASNSource != "" {
		out.ASN = location.ASNSource
	}
	out.ResolveDomains = location.ResolveDomains
	out.Download = t.download("ip_location", location.UpdateInterval, location.DownloadRule, location.DownloadDirect)
}

// NoProxy is the section no_proxy of conf as o translates it, for bored.NoProxyList to read it as the runtime does.
func NoProxy(conf *config.Config, o Options) boredconfig.NoProxy {
	t := &translator{Options: o, conf: conf, names: newNames(conf), out: boredconfig.Default()}
	t.noProxy()
	return t.out.NoProxy
}

// noProxy writes no_proxy, with the entries of the environment among those of the list: the runtime may have another one.
func (t *translator) noProxy() {
	list := slices.Clone(t.conf.NoProxy.List)
	for _, name := range t.conf.NoProxy.FromEnv {
		if t.Getenv == nil {
			break
		}
		for entry := range strings.SplitSeq(t.Getenv(name), ",") {
			if entry = strings.TrimSpace(entry); entry != "" && !slices.Contains(list, entry) {
				list = append(list, entry)
			}
		}
	}
	t.out.NoProxy.List = list
	for _, source := range t.conf.NoProxy.FromFile {
		t.out.NoProxy.FromFile = append(t.out.NoProxy.FromFile, t.noProxySource(source))
	}
}
