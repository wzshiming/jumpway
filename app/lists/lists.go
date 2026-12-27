// Package lists holds what the app knows of the lists the routes match by: the formats their sources may have. It reads
// none: the runtime does.
package lists

import "slices"

// The formats, by which a source names how it is read.
const (
	// FormatAuto tells the format of a content by the content itself, which an empty format means.
	FormatAuto = "auto"
	// FormatText is the format of one entry per line.
	FormatText = "text"
	// FormatABP is the format of the filter lists of Adblock Plus and of the blockers that read them.
	FormatABP = "abp"
	// FormatAutoProxy is the format of the rule lists of AutoProxy, as gfwlist is.
	FormatAutoProxy = "autoproxy"
	// FormatClash is the format of the rule providers of Clash and of mihomo.
	FormatClash = "clash"
	// FormatSingBox is the format of the source of the rule sets of sing-box, in JSON.
	FormatSingBox = "singbox"
	// FormatGeoSite is the format of geosite.dat of V2Ray and Xray.
	FormatGeoSite = "geosite"
	// FormatGeoIP is the format of geoip.dat of V2Ray and Xray.
	FormatGeoIP = "geoip"
)

// Format is a format of lists, which a list names by Name.
type Format struct {
	// Name is the name of the format, made of lower-case letters, digits, "-" and "_".
	Name string
	// Options are the names of the options the format takes, which are its own to define: a list that gives it another
	// is refused, and the interfaces offer these.
	Options []string
}

// formats are those the runtime reads, sorted by name.
var formats = []Format{
	{Name: FormatABP},
	{Name: FormatAuto},
	{Name: FormatAutoProxy},
	{Name: FormatClash, Options: []string{"behavior"}},
	{Name: FormatGeoIP, Options: []string{"code"}},
	{Name: FormatGeoSite, Options: []string{"code", "attribute"}},
	{Name: FormatSingBox},
	{Name: FormatText},
}

// Formats are the names of the formats, sorted.
func Formats() []string {
	names := make([]string, len(formats))
	for i, format := range formats {
		names[i] = format.Name
	}
	return names
}

// FormatOf returns the format name, FormatAuto for an empty one, which takes the options of all.
func FormatOf(name string) (Format, bool) {
	if name == "" {
		name = FormatAuto
	}
	i := slices.IndexFunc(formats, func(format Format) bool { return format.Name == name })
	if i < 0 {
		return Format{}, false
	}
	format := formats[i]
	if name == FormatAuto {
		for _, other := range formats {
			format.Options = append(format.Options, other.Options...)
		}
		slices.Sort(format.Options)
		format.Options = slices.Compact(format.Options)
	}
	return format, true
}
