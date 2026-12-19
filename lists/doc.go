// Package lists keeps the lists of the config, which the routes match by name: it reads them from the entries of the
// config, from files and from URLs, keeps the downloaded ones under the config directory, so that a start needs no
// network, and downloads them again as they age.
//
// A Manager holds the lists of a config. Get returns a list as it is at the moment, which the routes look up at each
// match: a list that is downloaded again, or a config that changes a list, changes what the routes match without
// anything being rebuilt.
//
// # Formats
//
// How the content of a file or of a download becomes a list is the business of its format, which the list names. A
// format is a Format registered by name, see RegisterFormat, and a new one is one more: it defines the options its
// lists may give it, as the part to take of a file that holds many lists, and decodes the content, text or not, into
// a Builder. Most formats list domains and networks, which the Builder collects into a route.Set; one that holds more,
// as ports or whole rules, adds a route.Condition of its own, and its lists match by it as well. The lists of one URL
// share its download, whatever their options.
//
// The package registers FormatText, one entry per line, whose entries after "!" are exceptions; the formats of the
// rule lists that browser extensions keep, which are rules on URLs and are read for the hosts they name: FormatABP,
// the filter lists of Adblock Plus, and FormatAutoProxy, those of AutoProxy; the rule sets
// of other proxies, FormatClash, the rule providers of Clash and mihomo, and FormatSingBox, the source of a rule set of
// sing-box, whose rules of ports, networks and sources are conditions of their own; and FormatGeoSite and FormatGeoIP,
// the geosite.dat and geoip.dat of V2Ray and Xray, whose option code takes their lists by name. A source that names
// no format, or FormatAuto, is read in the one its content tells, see Format.Detect, which Manager.OnDetect tells, for
// the format to be written in the config as the source's own.
//
// # Hosts
//
// A Manager made by NewHosts holds hosts files rather than lists, for the DNS to answer by: their sources are read,
// downloaded and kept as those of the lists are, and each is a hosts file, see Manager.Hosts.
package lists
