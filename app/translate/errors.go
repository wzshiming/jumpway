package translate

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	boredconfig "github.com/wzshiming/bored/config"
)

// fields are the fields of the configuration of bored that have others in the settings.
var fields = map[string]string{
	"admin.metrics.listen":       "metrics",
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
	// terms are the words of a refusal that the settings have others for, see boredconfig.Term.
	terms = map[string]string{
		"server": "node", "servers": "nodes", "ways": "rules", "hops": "way", "dns.resolvers": "dns.groups", "off": "set",
		"download is": "download_rule, download_direct and update_interval are",
	}
	// words are those of a failure that the runtime tells as a text, as of the routes of a trace.
	words = strings.NewReplacer(
		"one of ways", "one of rules", "of the ways they name", "of the rules they name", "one of servers", "one of nodes",
		"it takes no hops", "it takes no way", "names no server", "names no node",
	)
)

// Refused is why bored refused the generated configuration, in the names and paths of the settings.
func (n *Names) Refused(err error) string {
	if n == nil || n.conf == nil {
		return err.Error()
	}
	text := n.said(err, n.items(), false).Error()
	// A name of a list that is refused is told without its item; of two lists of one name it is the later.
	for i := len(n.conf.Lists) - 1; i >= 0; i-- {
		if rest, ok := strings.CutPrefix(text, fmt.Sprintf("lists: the name %q", n.conf.Lists[i].Name)); ok {
			text = fmt.Sprintf("%s.name: the name %q%s", item("lists", i), n.conf.Lists[i].Name, rest)
			break
		}
	}
	return n.Error(text)
}

// items are what the settings call the items of the generated configuration, and the fields that are others.
func (n *Names) items() map[string]string {
	items := maps.Clone(fields)
	for i, rule := range n.conf.Rules {
		to, name := item("rules", i), n.entryOf[rule.Name]
		items[item("proxies", name)], items[item("forwards", name)] = to, to
		items[item("ways", name)] = to + ".forward"
		if way, ok := n.listenWays[rule.Name]; ok {
			items[item("ways", way)] = to + ".listen"
		}
	}
	for i, node := range n.conf.Nodes {
		items[item("servers", node.Name)] = item("nodes", i)
	}
	for i, group := range n.conf.DNS.Groups {
		items[item("dns.resolvers", n.resolverOf[group.Name])] = item("dns.groups", i)
	}
	for i, list := range n.conf.Lists {
		items[item("lists", list.Name)] = item("lists", i)
	}
	for name := range n.conf.TUN.Sets {
		items[item("tun.sets", name)] = "tun.sets." + name
	}
	for name := range n.conf.TPROXY.Sets {
		items[item("tproxy.sets", name)] = "tproxy.sets." + name
	}
	return items
}

// said is err with what it names called as the settings do; nested tells that it is within another, whose fields are then
// those below an item.
func (n *Names) said(err error, items map[string]string, nested bool) error {
	refusal, ok := err.(*boredconfig.Error)
	if !ok {
		return err
	}
	args := slices.Clone(refusal.Args)
	for i, arg := range args {
		switch arg := arg.(type) {
		case boredconfig.Term:
			args[i] = n.term(string(arg), refusal.Args, items, nested)
		case error:
			args[i] = n.said(arg, items, true)
		}
	}
	return fmt.Errorf(refusal.Format, args...)
}

// term is what the settings call term, one of a refusal with args.
func (n *Names) term(term string, args []any, items map[string]string, nested bool) string {
	if to, ok := terms[term]; ok {
		return to
	}
	// The runtime tells which entry of a node it refuses by its text alone.
	for i, node := range n.conf.Nodes {
		if term != item("servers", node.Name)+".urls" {
			continue
		}
		for j, entry := range node.Entries {
			if slices.Contains(args, any(entry)) {
				return item(item("nodes", i)+".entries", j)
			}
		}
	}
	// A download within another is that of the item the other names.
	if nested && strings.HasPrefix(term, "download.") {
		return strings.TrimPrefix(itemFields.Replace("."+term), ".")
	}
	key := ""
	for from := range items {
		rest, ok := strings.CutPrefix(term, from)
		if ok && len(from) > len(key) && (rest == "" || rest[0] == '.' || rest[0] == '[') {
			key = from
		}
	}
	if key == "" {
		return term
	}
	rest := term[len(key):]
	if rest != "" && (strings.HasPrefix(key, "proxies[") || strings.HasPrefix(key, "forwards[")) {
		end := strings.IndexAny(rest[1:]+".", ".[") + 1
		field := rest[1:end]
		rest = "." + cmp.Or(entryFields[field], field) + rest[end:]
		if strings.HasPrefix(rest, ".listen.protocols[") && strings.HasSuffix(rest, "]") {
			// A protocol told by itself is one of an unknown or a repeated type.
			rest += ".type"
		}
		return items[key] + rest
	}
	return items[key] + itemFields.Replace(rest)
}

// Error replaces in a failure that the runtime tells as a text the names and files of the generated configuration by
// those of the settings.
func (n *Names) Error(text string) string {
	if n == nil || n.conf == nil {
		return text
	}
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
	for i, line := range lines {
		if rest, ok := strings.CutPrefix(line, "geoip: "); ok {
			lines[i] = "ip_location: " + rest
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
