package lists

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"github.com/wzshiming/jumpway/route"
	"gopkg.in/yaml.v3"
)

const (
	// FormatClash is the format of the rule providers of Clash and of mihomo, see decodeClash.
	FormatClash = "clash"
	// FormatSingBox is the format of the source of the rule sets of sing-box, in JSON, see decodeSingBox.
	FormatSingBox = "singbox"
	// FormatGeoSite is the format of geosite.dat of V2Ray and Xray, see decodeGeoSite.
	FormatGeoSite = "geosite"
	// FormatGeoIP is the format of geoip.dat of V2Ray and Xray, see decodeGeoIP.
	FormatGeoIP = "geoip"
)

func init() {
	RegisterFormat(Format{Name: FormatClash, Options: []string{"behavior"}, New: newClash, Detect: detectors[FormatClash]})
	RegisterFormat(Format{Name: FormatSingBox, New: func(Options) (Decoder, error) { return decodeSingBox, nil }, Detect: detectors[FormatSingBox]})
	RegisterFormat(Format{Name: FormatGeoSite, Options: []string{"code", "attribute"}, New: newGeoSite, Detect: detectors[FormatGeoSite]})
	RegisterFormat(Format{Name: FormatGeoIP, Options: []string{"code"}, New: newGeoIP, Detect: detectors[FormatGeoIP]})
}

// errNotRead is why an entry of a format that names what a list cannot hold, as a process or a rule of another, is left
// out.
var errNotRead = errors.New("names what a list does not hold")

// addExact adds domain alone.
func addExact(d *route.Domains, domain string) error {
	if strings.Contains(domain, "*") {
		return errNoEntry
	}
	return d.AddPattern(domain)
}

// The behaviors of a rule provider of Clash: what its entries are.
const (
	clashDomain    = "domain"
	clashIPCIDR    = "ipcidr"
	clashClassical = "classical"
)

// newClash is Format.New of FormatClash. Its option behavior tells what the entries are, as the provider does: domain,
// ipcidr or classical; without it, each entry is read as what it looks like.
func newClash(options Options) (Decoder, error) {
	behavior, err := options.One("behavior")
	if err != nil {
		return nil, err
	}
	switch behavior {
	case "", clashDomain, clashIPCIDR, clashClassical:
	default:
		return nil, fmt.Errorf("behavior %q is none of %s, %s and %s", behavior, clashDomain, clashIPCIDR, clashClassical)
	}
	return func(r io.Reader, b *Builder) error { return decodeClash(r, b, behavior) }, nil
}

// decodeClash reads a rule provider of Clash and of mihomo: the YAML of a payload, a list of entries, or a text of one
// entry per line, with comments after a "#". By behavior, an entry is
//
//   - domain: example.com, that domain alone; +.example.com, it and the domains under it; .example.com, the domains
//     under it alone; and a "*" for one label, as *.example.com is the domains one label under it;
//   - ipcidr: an address or a CIDR;
//   - classical: a rule of Clash, of which those of the domain, DOMAIN, DOMAIN-SUFFIX, DOMAIN-KEYWORD,
//     DOMAIN-WILDCARD and DOMAIN-REGEX, of the destination, IP-CIDR and IP-CIDR6, IP-SUFFIX, GEOIP (LAN being the
//     addresses not routed on the Internet), IP-ASN, DST-PORT and NETWORK, of the source, SRC-IP-CIDR, and of the
//     process, PROCESS-NAME and PROCESS-PATH, are read; the others, as the rules of rules, are ignored.
//
// Without a behavior, an entry with a comma is read as classical, one that is an address or a CIDR as ipcidr, and
// another as domain. A binary provider of mihomo, .mrs, of the behavior domain or ipcidr is read as well, see decodeMRS.
func decodeClash(r io.Reader, b *Builder, behavior string) error {
	content, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if bytes.HasPrefix(content, zstdMagic) {
		return decodeMRS(content, b, behavior)
	}
	if !isText(content) {
		return errors.New("is binary, but no .mrs provider: give its source in YAML or text")
	}
	entries, err := clashEntries(content)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		kind := behavior
		if kind == "" {
			switch {
			case strings.Contains(entry, ","):
				kind = clashClassical
			case isPrefix(entry):
				kind = clashIPCIDR
			default:
				kind = clashDomain
			}
		}
		switch kind {
		case clashDomain:
			b.Entry(addClashDomain(b.Set().Domains(), entry))
		case clashIPCIDR:
			b.Entry(addPrefix(b.Set(), entry))
		default:
			b.Entry(addClashRule(b, entry))
		}
	}
	return nil
}

// isText reports whether content is text, which a list in YAML, JSON or lines is.
func isText(content []byte) bool {
	head := content[:min(len(content), 512)]
	return !bytes.ContainsFunc(head, func(r rune) bool { return r == 0 || r == 0xfffd })
}

// clashEntries are the entries of a provider: the payload of its YAML, or its lines.
func clashEntries(content []byte) ([]string, error) {
	var provider struct {
		Payload []string `yaml:"payload"`
	}
	if bytes.Contains(content, []byte("payload:")) {
		if err := yaml.Unmarshal(content, &provider); err != nil {
			return nil, fmt.Errorf("is no YAML of a payload: %w", err)
		}
		entries := provider.Payload[:0]
		for _, entry := range provider.Payload {
			if entry = strings.TrimSpace(entry); entry != "" {
				entries = append(entries, entry)
			}
		}
		return entries, nil
	}
	var entries []string
	for line := range strings.Lines(string(content)) {
		line, _, _ = strings.Cut(line, "#")
		if line = strings.Trim(strings.TrimSpace(line), `'"`); line != "" {
			entries = append(entries, line)
		}
	}
	return entries, nil
}

func isPrefix(entry string) bool {
	_, err := route.ParsePrefix(entry)
	return err == nil
}

func addPrefix(b *route.SetBuilder, entry string) error {
	prefix, err := route.ParsePrefix(entry)
	if err != nil {
		return err
	}
	return b.AddPrefix(prefix)
}

// addClashDomain adds a domain as the behavior domain of Clash writes it.
func addClashDomain(d *route.Domains, entry string) error {
	entry = route.NormalizeDomain(entry)
	if both, ok := strings.CutPrefix(entry, "+."); ok {
		if err := addExact(d, both); err != nil {
			return err
		}
		d.AddUnder(both)
		return nil
	}
	if under, ok := strings.CutPrefix(entry, "."); ok {
		return d.AddPattern("*." + under)
	}
	if strings.Contains(entry, "*") {
		return addLabelWildcard(d, entry)
	}
	return addExact(d, entry)
}

// addLabelWildcard adds the domains of pattern, whose "*" each stands for one label, as Clash has it.
func addLabelWildcard(d *route.Domains, pattern string) error {
	if strings.ContainsAny(pattern, " /") {
		return errNoEntry
	}
	labels := strings.Split(pattern, ".")
	for i, label := range labels {
		if label == "*" {
			labels[i] = `[^.]+`
		} else {
			labels[i] = regexp.QuoteMeta(label)
		}
	}
	return d.AddRegexp(`^` + strings.Join(labels, `\.`) + `$`)
}

// addClashRule adds a rule of Clash, as a provider of the behavior classical writes it: TYPE,value, and options
// after another comma, as no-resolve, which are not read.
func addClashRule(b *Builder, entry string) error {
	kind, rest, ok := strings.Cut(entry, ",")
	if !ok {
		return errNoEntry
	}
	value, _, _ := strings.Cut(rest, ",")
	value = strings.TrimSpace(value)
	domains := b.Set().Domains()
	switch strings.ToUpper(strings.TrimSpace(kind)) {
	case "DOMAIN":
		return addExact(domains, route.NormalizeDomain(value))
	case "DOMAIN-SUFFIX":
		domain := route.NormalizeDomain(strings.TrimPrefix(value, "."))
		if err := addExact(domains, domain); err != nil {
			return err
		}
		domains.AddUnder(domain)
		return nil
	case "DOMAIN-KEYWORD":
		return domains.AddKeyword(value)
	case "DOMAIN-WILDCARD":
		return addWildcard(domains, route.NormalizeDomain(value))
	case "DOMAIN-REGEX":
		return domains.AddRegexp(value)
	case "IP-CIDR", "IP-CIDR6", "IP-SUFFIX":
		return addPrefix(b.Set(), value)
	case "DST-PORT":
		return addKind(b, route.KindPort, strings.Split(value, "/"))
	case "NETWORK":
		return addKind(b, route.KindNetwork, []string{strings.ToLower(value)})
	case "SRC-IP-CIDR":
		return addKind(b, route.KindSource, []string{value})
	case "GEOIP":
		if strings.EqualFold(value, "lan") {
			// What mihomo names the addresses not routed on the Internet.
			value = route.Private
		}
		return addKind(b, route.KindGeoIP, []string{strings.ToLower(value)})
	case "IP-ASN":
		return addKind(b, route.KindASN, []string{value})
	case "PROCESS-NAME", "PROCESS-PATH":
		return addKind(b, route.KindProcess, []string{value})
	}
	return ignore(errNotRead)
}

// addWildcard adds the domains of a wildcard of DOMAIN-WILDCARD: "*" any characters, "?" one.
func addWildcard(d *route.Domains, pattern string) error {
	if !strings.Contains(pattern, "?") {
		return d.AddPattern(pattern)
	}
	expr := regexp.QuoteMeta(pattern)
	expr = strings.NewReplacer(`\*`, `.*`, `\?`, `.`).Replace(expr)
	return d.AddRegexp(`^` + expr + `$`)
}

// addKind adds the connections the kind of condition name matches with values to b.
func addKind(b *Builder, name string, values []string) error {
	condition, err := compileKind(name, values)
	if err != nil {
		return err
	}
	b.AddCondition(condition)
	return nil
}

func compileKind(name string, values []string) (route.Condition, error) {
	kind, ok := route.KindOf(name)
	if !ok {
		return nil, fmt.Errorf("kind %s is not registered", name)
	}
	return kind.Compile(values)
}

// decodeSingBox reads the source of a rule set of sing-box, its JSON: the list holds what each of its rules matches,
// as sing-box matches a headless rule. Of a rule, domain is that domain alone, domain_suffix it and the domains under
// it, or the domains under it alone after a dot, domain_keyword, domain_regex and ip_cidr as their names say, which a
// connection matches by one of; and then by port or port_range, by source_ip_cidr, by network, and by process_name or
// process_path, each of which it must match as well, as the other fields of sing-box but those of the device, which
// are left out.
// invert turns a rule around, and a rule of type logical puts its rules together by its mode, and or or. A binary rule
// set, .srs, is not read: its source is.
func decodeSingBox(r io.Reader, b *Builder) error {
	content, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if bytes.HasPrefix(content, []byte("SRS")) {
		return errors.New("is a binary rule set, .srs: give its source in JSON")
	}
	var set struct {
		Version int              `json:"version"`
		Rules   []singBoxRuleRaw `json:"rules"`
	}
	if err := json.Unmarshal(content, &set); err != nil {
		return fmt.Errorf("is no JSON of a rule set: %w", err)
	}
	for _, raw := range set.Rules {
		condition, simple, err := singBoxRule(raw, b)
		if !b.Entry(err) {
			continue
		}
		// A rule is as many entries as the values it lists.
		b.read += max(singBoxValues(raw), 1) - 1
		if !simple {
			b.AddCondition(condition)
		}
	}
	return nil
}

// singBoxRuleRaw is a rule of a rule set of sing-box, its fields of a list taking one value as well.
type singBoxRuleRaw struct {
	Type          string           `json:"type"`
	Mode          string           `json:"mode"`
	Rules         []singBoxRuleRaw `json:"rules"`
	Invert        bool             `json:"invert"`
	Domain        stringsOrOne     `json:"domain"`
	DomainSuffix  stringsOrOne     `json:"domain_suffix"`
	DomainKeyword stringsOrOne     `json:"domain_keyword"`
	DomainRegex   stringsOrOne     `json:"domain_regex"`
	IPCIDR        stringsOrOne     `json:"ip_cidr"`
	SourceIPCIDR  stringsOrOne     `json:"source_ip_cidr"`
	Port          json.RawMessage  `json:"port"`
	PortRange     stringsOrOne     `json:"port_range"`
	Network       stringsOrOne     `json:"network"`
	ProcessName   stringsOrOne     `json:"process_name"`
	ProcessPath   stringsOrOne     `json:"process_path"`
}

// singBoxValues returns how many values raw lists, in its rules as well.
func singBoxValues(raw singBoxRuleRaw) int {
	n := len(raw.Domain) + len(raw.DomainSuffix) + len(raw.DomainKeyword) + len(raw.DomainRegex) + len(raw.IPCIDR) +
		len(raw.SourceIPCIDR) + len(raw.PortRange) + len(raw.Network) + len(raw.ProcessName) + len(raw.ProcessPath)
	if len(raw.Port) != 0 {
		var ports []json.RawMessage
		if json.Unmarshal(raw.Port, &ports) == nil {
			n += len(ports)
		} else {
			n++
		}
	}
	for _, rule := range raw.Rules {
		n += singBoxValues(rule)
	}
	return n
}

// stringsOrOne is a list of strings, or one.
type stringsOrOne []string

func (s *stringsOrOne) UnmarshalJSON(data []byte) error {
	var one string
	if json.Unmarshal(data, &one) == nil {
		*s = []string{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return err
	}
	*s = many
	return nil
}

// singBoxRule returns the condition of raw, or tells that it is simple, its destinations alone, which it added to the
// set of b then.
func singBoxRule(raw singBoxRuleRaw, b *Builder) (route.Condition, bool, error) {
	if raw.Type == "logical" {
		conditions := make([]route.Condition, 0, len(raw.Rules))
		for _, rule := range raw.Rules {
			condition, _, err := singBoxRule(rule, nil)
			if err != nil {
				return nil, false, err
			}
			conditions = append(conditions, condition)
		}
		var condition route.Condition
		switch raw.Mode {
		case "and":
			condition = route.All(conditions...)
		case "or":
			condition = route.Any(conditions...)
		default:
			return nil, false, fmt.Errorf("mode %q of a logical rule is neither and nor or", raw.Mode)
		}
		if raw.Invert {
			condition = route.Not(condition)
		}
		return condition, false, nil
	}
	var destinations route.SetBuilder
	read := 0
	for _, domain := range raw.Domain {
		read++
		if err := addExact(destinations.Domains(), route.NormalizeDomain(domain)); err != nil {
			return nil, false, err
		}
	}
	for _, suffix := range raw.DomainSuffix {
		read++
		suffix = route.NormalizeDomain(suffix)
		if under, ok := strings.CutPrefix(suffix, "."); ok {
			destinations.Domains().AddUnder(under)
			continue
		}
		if err := addExact(destinations.Domains(), suffix); err != nil {
			return nil, false, err
		}
		destinations.Domains().AddUnder(suffix)
	}
	for _, keyword := range raw.DomainKeyword {
		read++
		if err := destinations.Domains().AddKeyword(keyword); err != nil {
			return nil, false, err
		}
	}
	for _, expr := range raw.DomainRegex {
		read++
		if err := destinations.Domains().AddRegexp(expr); err != nil {
			return nil, false, err
		}
	}
	for _, cidr := range raw.IPCIDR {
		read++
		if err := addPrefix(&destinations, cidr); err != nil {
			return nil, false, err
		}
	}
	var all []route.Condition
	if read != 0 {
		all = append(all, destinations.Build())
	}
	ports := slices.Clone(raw.PortRange)
	for i, value := range ports {
		ports[i] = strings.Replace(value, ":", "-", 1)
	}
	if len(raw.Port) != 0 {
		var numbers []int
		if err := json.Unmarshal(raw.Port, &numbers); err != nil {
			var number int
			if err := json.Unmarshal(raw.Port, &number); err != nil {
				return nil, false, fmt.Errorf("port %s is no port or list of ports", raw.Port)
			}
			numbers = []int{number}
		}
		for _, number := range numbers {
			ports = append(ports, fmt.Sprint(number))
		}
	}
	for _, field := range []struct {
		kind   string
		values []string
	}{
		{route.KindPort, ports}, {route.KindSource, raw.SourceIPCIDR}, {route.KindNetwork, raw.Network},
		{route.KindProcess, append(slices.Clone(raw.ProcessName), raw.ProcessPath...)},
	} {
		if len(field.values) == 0 {
			continue
		}
		condition, err := compileKind(field.kind, field.values)
		if err != nil {
			return nil, false, err
		}
		all = append(all, condition)
	}
	if len(all) == 0 {
		// As a rule of the device, or of what a list does not read.
		return nil, false, ignore(errors.New("matches by nothing a list holds"))
	}
	if len(all) == 1 && read != 0 && !raw.Invert && b != nil {
		// Destinations alone are of the set of the list, which looks them up at once.
		mergeSet(b.Set(), raw)
		return nil, true, nil
	}
	condition := route.All(all...)
	if raw.Invert {
		condition = route.Not(condition)
	}
	return condition, false, nil
}

// mergeSet adds the destinations of a rule, which singBoxRule read without an error, to b.
func mergeSet(b *route.SetBuilder, raw singBoxRuleRaw) {
	for _, domain := range raw.Domain {
		_ = addExact(b.Domains(), route.NormalizeDomain(domain))
	}
	for _, suffix := range raw.DomainSuffix {
		suffix = route.NormalizeDomain(suffix)
		if under, ok := strings.CutPrefix(suffix, "."); ok {
			b.Domains().AddUnder(under)
			continue
		}
		_ = addExact(b.Domains(), suffix)
		b.Domains().AddUnder(suffix)
	}
	for _, keyword := range raw.DomainKeyword {
		_ = b.Domains().AddKeyword(keyword)
	}
	for _, expr := range raw.DomainRegex {
		_ = b.Domains().AddRegexp(expr)
	}
	for _, cidr := range raw.IPCIDR {
		_ = addPrefix(b, cidr)
	}
}

// newGeoSite is Format.New of FormatGeoSite: its option code names the lists of the file to take, one at least, as
// cn or category-ads-all, in any case; attribute, unless empty, takes of them the domains with one of these
// attributes alone, as ads of @ads.
func newGeoSite(options Options) (Decoder, error) {
	codes, err := datCodes(options)
	if err != nil {
		return nil, err
	}
	attributes := options["attribute"]
	for i, attribute := range attributes {
		attributes[i] = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(attribute), "@"))
	}
	return func(r io.Reader, b *Builder) error { return decodeGeoSite(r, b, codes, attributes) }, nil
}

// newGeoIP is Format.New of FormatGeoIP: its option code names the lists of the file to take, as for FormatGeoSite.
func newGeoIP(options Options) (Decoder, error) {
	codes, err := datCodes(options)
	if err != nil {
		return nil, err
	}
	return func(r io.Reader, b *Builder) error { return decodeGeoIP(r, b, codes) }, nil
}

// datCodes are the codes the option code of a dat names, in upper case, as the files have them.
func datCodes(options Options) ([]string, error) {
	var codes []string
	for _, code := range options["code"] {
		if code = strings.ToUpper(strings.TrimSpace(code)); code != "" {
			codes = append(codes, code)
		}
	}
	if len(codes) == 0 {
		return nil, errors.New("option code is required: the lists of the file to take, as cn")
	}
	return codes, nil
}

// decodeGeoSite reads geosite.dat, the protocol buffer of a GeoSiteList, and adds the domains of the GeoSites of codes:
// a domain of type Plain is a keyword, Regex a regular expression, RootDomain the domain and those under it, Full the
// domain alone. A code the file has not fails it.
func decodeGeoSite(r io.Reader, b *Builder, codes, attributes []string) error {
	content, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	found := map[string]bool{}
	err = protoEach(content, func(field int, entry []byte) error {
		if field != 1 {
			return nil
		}
		code, err := protoString(entry, 1)
		if err != nil || !slices.Contains(codes, strings.ToUpper(code)) {
			return err
		}
		found[strings.ToUpper(code)] = true
		return protoEach(entry, func(field int, domain []byte) error {
			if field != 2 {
				return nil
			}
			return addGeoSiteDomain(b, domain, attributes)
		})
	})
	if err != nil {
		return fmt.Errorf("is no geosite.dat: %w", err)
	}
	return missingCodes(codes, found)
}

// addGeoSiteDomain adds a Domain of a GeoSite, {type = 1, value = 2, attribute = 3}, unless attributes names none of
// its attributes.
func addGeoSiteDomain(b *Builder, domain []byte, attributes []string) error {
	var (
		kind  uint64
		value string
		attrs []string
	)
	err := protoFields(domain, func(field, wire int, number uint64, data []byte) error {
		switch {
		case field == 1 && wire == wireVarint:
			kind = number
		case field == 2 && wire == wireBytes:
			value = string(data)
		case field == 3 && wire == wireBytes:
			key, err := protoString(data, 1)
			if err != nil {
				return err
			}
			attrs = append(attrs, strings.ToLower(key))
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(attributes) != 0 && !slices.ContainsFunc(attrs, func(attr string) bool { return slices.Contains(attributes, attr) }) {
		return nil
	}
	domains := b.Set().Domains()
	switch kind {
	case 0:
		b.Entry(domains.AddKeyword(value))
	case 1:
		b.Entry(domains.AddRegexp(value))
	case 2:
		value = route.NormalizeDomain(value)
		if b.Entry(addExact(domains, value)) {
			domains.AddUnder(value)
		}
	case 3:
		b.Entry(addExact(domains, route.NormalizeDomain(value)))
	default:
		b.Entry(errNoEntry)
	}
	return nil
}

// decodeGeoIP reads geoip.dat, the protocol buffer of a GeoIPList, and adds the networks of the GeoIPs of codes; one
// whose reverse_match is set holds every address but its networks. A code the file has not fails it.
func decodeGeoIP(r io.Reader, b *Builder, codes []string) error {
	content, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	found := map[string]bool{}
	err = protoEach(content, func(field int, entry []byte) error {
		if field != 1 {
			return nil
		}
		code, err := protoString(entry, 1)
		if err != nil || !slices.Contains(codes, strings.ToUpper(code)) {
			return err
		}
		found[strings.ToUpper(code)] = true
		into := b
		reverse := false
		if err := protoFields(entry, func(field, wire int, number uint64, _ []byte) error {
			if field == 3 && wire == wireVarint {
				reverse = number != 0
			}
			return nil
		}); err != nil {
			return err
		}
		if reverse {
			into = b.Except()
			_ = b.Set().AddPrefix(netip.MustParsePrefix("0.0.0.0/0"))
			_ = b.Set().AddPrefix(netip.MustParsePrefix("::/0"))
		}
		return protoEach(entry, func(field int, cidr []byte) error {
			if field != 2 {
				return nil
			}
			return addGeoIPCIDR(b, into.Set(), cidr)
		})
	})
	if err != nil {
		return fmt.Errorf("is no geoip.dat: %w", err)
	}
	return missingCodes(codes, found)
}

// addGeoIPCIDR adds a CIDR of a GeoIP, {ip = 1, prefix = 2}, to set, counting it in b.
func addGeoIPCIDR(b *Builder, set *route.SetBuilder, cidr []byte) error {
	var (
		ip   []byte
		bits uint64
	)
	err := protoFields(cidr, func(field, wire int, number uint64, data []byte) error {
		switch {
		case field == 1 && wire == wireBytes:
			ip = data
		case field == 2 && wire == wireVarint:
			bits = number
		}
		return nil
	})
	if err != nil {
		return err
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok || bits > uint64(addr.BitLen()) {
		b.Entry(errNoEntry)
		return nil
	}
	prefix, err := addr.Prefix(int(bits))
	if err == nil {
		err = set.AddPrefix(prefix)
	}
	b.Entry(err)
	return nil
}

// missingCodes tells the first of codes the file has not, as found tells those it has.
func missingCodes(codes []string, found map[string]bool) error {
	for _, code := range codes {
		if !found[code] {
			return fmt.Errorf("has no list of the code %s", strings.ToLower(code))
		}
	}
	return nil
}

// The wire types of a protocol buffer that the dat files use.
const (
	wireVarint = 0
	wire64     = 1
	wireBytes  = 2
	wire32     = 5
)

// protoFields calls fn with each field of the message data: its number, its wire type, and its value, a number for
// the varints and the fixed, the bytes of one length-delimited.
func protoFields(data []byte, fn func(field, wire int, number uint64, bytes []byte) error) error {
	for len(data) > 0 {
		key, n := protoVarint(data)
		if n <= 0 {
			return errors.New("a key is cut short")
		}
		data = data[n:]
		field, wire := int(key>>3), int(key&7)
		var (
			number uint64
			value  []byte
		)
		switch wire {
		case wireVarint:
			number, n = protoVarint(data)
			if n <= 0 {
				return errors.New("a varint is cut short")
			}
			data = data[n:]
		case wire64:
			if len(data) < 8 {
				return errors.New("a fixed64 is cut short")
			}
			data = data[8:]
		case wire32:
			if len(data) < 4 {
				return errors.New("a fixed32 is cut short")
			}
			data = data[4:]
		case wireBytes:
			length, n := protoVarint(data)
			if n <= 0 || length > uint64(len(data)-n) {
				return errors.New("a field is cut short")
			}
			value, data = data[n:n+int(length)], data[n+int(length):]
		default:
			return fmt.Errorf("wire type %d is unknown", wire)
		}
		if field == 0 {
			return errors.New("a field is numbered 0")
		}
		if err := fn(field, wire, number, value); err != nil {
			return err
		}
	}
	return nil
}

// protoEach calls fn with each length-delimited field of the message data.
func protoEach(data []byte, fn func(field int, value []byte) error) error {
	return protoFields(data, func(field, wire int, _ uint64, value []byte) error {
		if wire != wireBytes {
			return nil
		}
		return fn(field, value)
	})
}

// protoString returns the string of the field numbered field of the message data, "" without one.
func protoString(data []byte, field int) (string, error) {
	var value string
	err := protoEach(data, func(number int, bytes []byte) error {
		if number == field {
			value = string(bytes)
		}
		return nil
	})
	return value, err
}

// protoVarint returns the varint at the start of data and its length, 0 or less when there is none.
func protoVarint(data []byte) (uint64, int) {
	var value uint64
	for i := 0; i < len(data) && i < 10; i++ {
		value |= uint64(data[i]&0x7f) << (7 * i)
		if data[i] < 0x80 {
			return value, i + 1
		}
	}
	return 0, 0
}
