package lists

import (
	"slices"
	"testing"
)

func TestFormats(t *testing.T) {
	if got, want := Formats(), []string{"abp", "auto", "autoproxy", "clash", "geoip", "geosite", "singbox", "text"}; !slices.Equal(got, want) {
		t.Errorf("Formats() = %v, want %v", got, want)
	}
	for _, name := range Formats() {
		if format, ok := FormatOf(name); !ok || format.Name != name {
			t.Errorf("FormatOf(%q) = %+v, %v", name, format, ok)
		}
	}
	if _, ok := FormatOf("nope"); ok {
		t.Error("FormatOf(nope) found a format")
	}
	// No format is auto, which takes the options of all, and asking for it changes none.
	for range 2 {
		if auto, ok := FormatOf(""); !ok || auto.Name != FormatAuto || !slices.Equal(auto.Options, []string{"attribute", "behavior", "code"}) {
			t.Errorf("FormatOf of no name = %+v, %v", auto, ok)
		}
	}
	if geosite, _ := FormatOf(FormatGeoSite); !slices.Equal(geosite.Options, []string{"code", "attribute"}) {
		t.Errorf("geosite takes %v", geosite.Options)
	}
}
