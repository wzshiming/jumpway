// Package lists holds what the app knows of the lists the routes match by: the formats their sources may have. It reads
// none: the runtime does.
package lists

import (
	"slices"

	"github.com/wzshiming/bored"
)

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

// Formats are the names of the formats the runtime reads, sorted.
func Formats() []string {
	var names []string
	for _, format := range bored.ListFormats() {
		names = append(names, format.Name)
	}
	return names
}

// FormatOf returns the format name, FormatAuto for an empty one, which takes the options of all.
func FormatOf(name string) (Format, bool) {
	if name == "" {
		name = FormatAuto
	}
	formats := bored.ListFormats()
	i := slices.IndexFunc(formats, func(format bored.ListFormat) bool { return format.Name == name })
	if i < 0 {
		return Format{}, false
	}
	return Format(formats[i]), true
}
