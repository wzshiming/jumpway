package lists

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// FormatAuto tells the format of a content by the content itself, which an empty format means: each format that can
// tell its contents, see Format.Detect, and takes the options given, says how sure it is of the content, and the
// surest reads it, with those options.
const FormatAuto = "auto"

func init() {
	RegisterFormat(Format{Name: FormatAuto, New: newAuto})
}

// The scores of Format.Detect: how sure a format is that a content is of it.
const (
	// DetectSure is that of a content that says it is of the format, as by its header or its magic bytes.
	DetectSure = 100
	// DetectLikely is that of a content whose structure is that of the format.
	DetectLikely = 80
	// DetectFallback is that of a format that reads any text, for a content no other is sure of.
	DetectFallback = 1
)

// autoOptions are the options of FormatAuto: those of every other format.
func autoOptions() []string {
	var all []string
	for _, name := range Formats() {
		if name == FormatAuto {
			continue
		}
		if format, ok := FormatOf(name); ok {
			all = append(all, format.Options...)
		}
	}
	slices.Sort(all)
	return slices.Compact(all)
}

// newAuto is Format.New of FormatAuto. The options given choose the formats that can be told: those that take them
// all, and take their values; and a content none of those can tell is of the one of them, if one alone takes them.
func newAuto(options Options) (Decoder, error) {
	if err := options.Only(autoOptions()...); err != nil {
		return nil, err
	}
	var candidates []Format
	var refused error
	for _, name := range Formats() {
		if name == FormatAuto {
			continue
		}
		format, _ := FormatOf(name)
		if options.Only(format.Options...) != nil {
			continue
		}
		if len(options) != 0 {
			if _, err := format.New(options); err != nil {
				refused = cmp.Or(refused, fmt.Errorf("format %s: %w", name, err))
				continue
			}
		}
		candidates = append(candidates, format)
	}
	if len(candidates) == 0 {
		if refused != nil {
			return nil, refused
		}
		return nil, errors.New("no format takes all of these options")
	}
	return func(r io.Reader, b *Builder) error {
		content, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		format, ok := detect(content, candidates)
		if !ok {
			if len(options) == 0 || len(candidates) != 1 {
				return errors.New("is of no format the lists read")
			}
			format = candidates[0]
		}
		decode, err := newDecoder(format.Name, options)
		if err != nil {
			return err
		}
		b.format = format.Name
		return decode(bytes.NewReader(content), b)
	}, nil
}

// detect returns the format of formats content is surest of, see Format.Detect.
func detect(content []byte, formats []Format) (Format, bool) {
	var best Format
	score := 0
	for _, format := range formats {
		if format.Detect == nil {
			continue
		}
		if s := format.Detect(content); s > score {
			best, score = format, s
		}
	}
	return best, score > 0
}

// detectLines is the most lines of a content Detect looks at.
const detectLines = 500

// lineShare returns the share of the lines of content, of the first detectLines that are no comment, that is reports
// true of, 0 for a content of none.
func lineShare(content []byte, is func(line string) bool) float64 {
	if !isText(content) {
		return 0
	}
	matched, seen := 0, 0
	for line := range strings.Lines(string(content)) {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if line == "" || line[0] == '#' || line[0] == '!' || strings.HasPrefix(line, "//") {
			continue
		}
		if is(line) {
			matched++
		}
		if seen++; seen == detectLines {
			break
		}
	}
	if seen == 0 {
		return 0
	}
	return float64(matched) / float64(seen)
}

// shareScore is the score of a format whose share of the lines of a content is share: likely when most are.
func shareScore(share float64) int {
	if share < 0.5 {
		return 0
	}
	return int(float64(DetectLikely) * share)
}

// detectText is Format.Detect of FormatText: any text, as no other format is.
func detectText(content []byte) int {
	if isText(content) {
		return DetectFallback
	}
	return 0
}

// detectFilters is Format.Detect of FormatABP, or of FormatAutoProxy if autoproxy: by their headers, a list of
// AutoProxy in base64, and the lines that read as filters.
func detectFilters(autoproxy bool) func([]byte) int {
	return func(content []byte) int {
		text := strings.TrimSpace(strings.TrimPrefix(string(content), "\ufeff"))
		if autoproxy {
			if decoded := unwrapBase64(text); decoded != text {
				text = strings.TrimSpace(decoded)
				if strings.HasPrefix(text, "[AutoProxy") {
					return DetectSure
				}
				return DetectLikely
			}
			if strings.HasPrefix(text, "[AutoProxy") {
				return DetectSure
			}
			// The lists of AutoProxy are read as those of Adblock Plus are, which they took them from.
			return 0
		}
		if strings.HasPrefix(text, "[Adblock") || strings.HasPrefix(text, "[uBlock") || strings.HasPrefix(text, "[AdGuard") {
			return DetectSure
		}
		return shareScore(lineShare(content, func(line string) bool {
			return strings.HasPrefix(line, "||") || strings.HasPrefix(line, "@@") || strings.HasPrefix(line, "|http") ||
				cosmeticFilter.MatchString(line) || strings.HasSuffix(line, "^") || strings.Contains(line, "^$")
		}))
	}
}

// clashKinds are the kinds of the rules of Clash a classical provider is told by.
var clashKinds = []string{
	"DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "DOMAIN-WILDCARD", "DOMAIN-REGEX", "IP-CIDR", "IP-CIDR6", "IP-SUFFIX",
	"IP-ASN", "GEOIP", "GEOSITE", "DST-PORT", "SRC-PORT", "SRC-IP-CIDR", "NETWORK", "PROCESS-NAME", "PROCESS-PATH",
	"PROCESS-NAME-REGEX", "PROCESS-PATH-REGEX", "RULE-SET", "AND", "OR", "NOT",
}

// detectClash is Format.Detect of FormatClash: a .mrs by its magic, the YAML of a payload, and the lines of rules.
func detectClash(content []byte) int {
	if bytes.HasPrefix(content, zstdMagic) {
		return DetectSure
	}
	if !isText(content) {
		return 0
	}
	for line := range strings.Lines(string(content)) {
		if strings.HasPrefix(strings.TrimPrefix(line, "\ufeff"), "payload:") {
			return DetectSure
		}
	}
	return shareScore(lineShare(content, func(line string) bool {
		kind, _, ok := strings.Cut(strings.TrimPrefix(line, "- "), ",")
		return ok && slices.Contains(clashKinds, strings.ToUpper(strings.TrimSpace(kind)))
	}))
}

// detectSingBox is Format.Detect of FormatSingBox: an object of JSON with rules, or a binary rule set by its magic,
// which it then tells it does not read.
func detectSingBox(content []byte) int {
	if bytes.HasPrefix(content, []byte("SRS")) {
		return DetectSure
	}
	text := bytes.TrimSpace(content)
	if bytes.HasPrefix(text, []byte("{")) && bytes.Contains(text, []byte(`"rules"`)) {
		return DetectSure
	}
	return 0
}

// detectDat returns Format.Detect of FormatGeoSite if site, and of FormatGeoIP otherwise: a protocol buffer whose
// first list holds a Domain, whose first field is its type or its value, or a CIDR, whose first is its address.
func detectDat(site bool) func([]byte) int {
	return func(content []byte) int {
		var first byte
		var found bool
		_ = protoEach(content, func(field int, entry []byte) error {
			if field != 1 || found {
				return nil
			}
			return protoEach(entry, func(field int, item []byte) error {
				if field == 2 && !found && len(item) != 0 {
					first, found = item[0], true
				}
				return nil
			})
		})
		switch {
		case !found:
			return 0
		case site && (first == 0x08 || first == 0x12), !site && first == 0x0a:
			return DetectSure
		}
		return 0
	}
}

// detectors are the Detect of the formats of the package, by name.
var detectors = map[string]func([]byte) int{
	FormatText:      detectText,
	FormatABP:       detectFilters(false),
	FormatAutoProxy: detectFilters(true),
	FormatClash:     detectClash,
	FormatSingBox:   detectSingBox,
	FormatGeoSite:   detectDat(true),
	FormatGeoIP:     detectDat(false),
}
