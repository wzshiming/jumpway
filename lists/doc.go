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
// The package registers FormatText, one entry per line, and the formats of the rule lists that browser extensions
// keep, which are rules on URLs and are read for the hosts they name: FormatABP, the filter lists of Adblock Plus,
// FormatAutoProxy, those of AutoProxy as gfwlist is, and FormatSwitchy, those of SwitchyOmega and Proxy Switchy.
package lists
