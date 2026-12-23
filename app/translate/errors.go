package translate

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// fields are the fields of the configuration of bored that have others in the settings.
var fields = map[string]string{
	"metrics.listen":             "metrics",
	"tun.forward_way":            "capture.rule",
	"tproxy.forward_way":         "capture.rule",
	"download.forward_way":       "defaults.download_rule",
	"download.interval":          "defaults.update_interval",
	"geoip.country":              "ip_location.country_source",
	"geoip.asn":                  "ip_location.asn_source",
	"geoip.download.forward_way": "ip_location.download_rule",
	"geoip.download.interval":    "ip_location.update_interval",
	"geoip.download.direct":      "ip_location.download_direct",
	"geoip":                      "ip_location",
	"dns.fake_ip":                "fake_ip",
	"ip.ipv4":                    "ip.disable_ipv4",
	"ip.ipv6":                    "ip.disable_ipv6",
}

// The fields of the items, below the name of one.
var (
	itemFields = strings.NewReplacer(
		".download.forward_way", ".download_rule", ".download.interval", ".update_interval", ".download.direct", ".download_direct",
		".hops", ".way", ".forward_way", ".rule", ".urls", ".entries", ".networks", "",
	)
	entryFields = map[string]string{
		"listen_way": "listen.way", "forward_way": "forward.way", "protocols": "listen.protocols",
		"username": "listen.username", "password": "listen.password", "cipher": "listen.cipher",
	}
	// words are what the errors call the sections.
	words = strings.NewReplacer(
		"one of ways", "one of rules", "of the ways they name", "of the rules they name", "one of dns.resolvers", "one of dns.groups",
		"one of servers", "one of nodes", "a loop of ways", "a loop of rules",
		"] leads back round a loop of servers", "].entries lead back round a loop of nodes",
		"ip.disable_ipv4 off", "ip.disable_ipv4 set", "ip.disable_ipv6 off", "ip.disable_ipv6 set",
		"] download is only used with url", "] download_rule, download_direct and update_interval are only used with url",
		"it takes no hops", "it takes no way", "names no server", "names no node", "] defaults.update_interval ", "] update_interval ",
	)
)

// Error replaces in the text of an error the names and paths of the generated configuration by those of the settings.
func (n *Names) Error(text string) string {
	if n == nil || n.conf == nil {
		return text
	}
	// The items by the names an error gives them, and what the settings call them.
	items := map[string]string{}
	for i, rule := range n.conf.Rules {
		to, name := item("rules", i), n.entryOf[rule.Name]
		items[item("proxies", name)], items[item("forwards", name)] = to, to
		items[item("ways", name)] = to + ".forward"
		if way, ok := n.listenWays[rule.Name]; ok {
			items[item("ways", way)] = to + ".listen"
		}
	}
	for i, node := range n.conf.Nodes {
		server, to := item("servers", node.Name), item("nodes", i)
		items[server] = to
		for j, entry := range node.Entries {
			// The runtime tells which entry it refuses by its text alone.
			for _, before := range []string{"", "invalid proxy URL "} {
				told := fmt.Sprintf(": %s%q", before, entry)
				items[server+".urls"+told] = item(to+".entries", j) + told
			}
		}
	}
	for i, group := range n.conf.DNS.Groups {
		items[item("dns.resolvers", n.resolverOf[group.Name])] = item("dns.groups", i)
	}
	for i, list := range n.conf.Lists {
		items[item("lists", list.Name)] = item("lists", i)
		// A name that is refused is told without its item; of two lists of one name it is the later.
		told := fmt.Sprintf(": the name %q", list.Name)
		items["lists"+told] = item("lists", i) + ".name" + told
	}
	for name := range n.conf.TUN.Sets {
		items[item("tun.sets", name)] = "tun.sets." + name
	}
	for name := range n.conf.TPROXY.Sets {
		items[item("tproxy.sets", name)] = "tproxy.sets." + name
	}
	for from, to := range fields {
		items[from] = to
	}
	keys := sortedByLength(items)
	for i, key := range keys {
		keys[i] = regexp.QuoteMeta(key)
	}
	field := regexp.MustCompile(`(?m)(^|[\s(])(` + strings.Join(keys, "|") + `)((?:\.[a-z_]+|\[(?:[0-9]+|"(?:[^"\\]|\\.)*")\])*)([\s:,)]|$)`)
	text = field.ReplaceAllStringFunc(text, func(found string) string {
		parts := field.FindStringSubmatch(found)
		rest := itemFields.Replace(parts[3])
		switch {
		case parts[2] == "geoip" && (parts[4] != ":" || strings.HasSuffix(text[:strings.Index(text, found)], " format")):
			// The word, not the section.
			return found
		case parts[3] != "" && (strings.HasPrefix(parts[2], "proxies[") || strings.HasPrefix(parts[2], "forwards[")):
			end := strings.IndexAny(parts[3][1:]+".", ".[") + 1
			rest = "." + cmp.Or(entryFields[parts[3][1:end]], parts[3][1:end]) + parts[3][end:]
			if strings.HasPrefix(rest, ".listen.protocols[") && strings.HasSuffix(rest, "]") {
				// A protocol told by itself is one of an unknown or a repeated type.
				rest += ".type"
			}
		}
		return parts[1] + items[parts[2]] + rest + parts[4]
	})
	text = words.Replace(text)

	// The names that are others, quoted, and before what an entry failed with.
	var quoted []string
	lines := strings.Split(text, "\n")
	for name, entry := range n.entryOf {
		if name == entry {
			continue
		}
		quoted = append(quoted, strconv.Quote(entry), strconv.Quote(name))
		for i, line := range lines {
			if rest, ok := strings.CutPrefix(line, entry+": "); ok {
				lines[i] = name + ": " + rest
			}
		}
	}
	for name, way := range n.listenWays {
		quoted = append(quoted, strconv.Quote(way), strconv.Quote(name))
	}
	for name, resolver := range n.resolverOf {
		if name != resolver {
			quoted = append(quoted, strconv.Quote(resolver), strconv.Quote(name))
		}
	}
	text = strings.NewReplacer(quoted...).Replace(strings.Join(lines, "\n"))

	var paths []string
	for _, path := range sortedByLength(n.paths) {
		paths = append(paths, path, n.paths[path])
	}
	return strings.NewReplacer(paths...).Replace(text)
}

// sortedByLength are the keys of m, the longest first, so that none is taken for one it starts with.
func sortedByLength(m map[string]string) []string {
	return slices.SortedFunc(maps.Keys(m), func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
}

// item names an item of a section, as an error does.
func item(section string, name any) string { return fmt.Sprintf("%s[%v]", section, name) }
