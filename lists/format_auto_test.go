package lists

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"
)

func TestDetect(t *testing.T) {
	for _, tt := range []struct {
		name, content, want string
	}{
		{"text", "example.com\n10.0.0.0/8\n# a comment\n", FormatText},
		{"abp header", "[Adblock Plus 2.0]\n! Title: x\nexample.com\n", FormatABP},
		{"abp filters", "! comment\n||ads.example^\n||track.example^$third-party\nsite.example##.ad\n", FormatABP},
		{"autoproxy", "[AutoProxy 0.2.9]\n||example.com\n", FormatAutoProxy},
		{"autoproxy in base64", base64.StdEncoding.EncodeToString([]byte("[AutoProxy 0.2.9]\n||example.com\n")), FormatAutoProxy},
		{"clash payload", "payload:\n  - '+.example.com'\n", FormatClash},
		{"clash classical", "DOMAIN-SUFFIX,example.com\nIP-CIDR,10.0.0.0/8,no-resolve\nPROCESS-NAME,curl\n", FormatClash},
		{"clash mrs", encodeMRS(t, mrsDomain, []string{"example.com"}), FormatClash},
		{"sing-box", `{"version": 2, "rules": [{"domain": ["example.com"]}]}`, FormatSingBox},
	} {
		format, ok := detect([]byte(tt.content), allFormats())
		if !ok || format.Name != tt.want {
			t.Errorf("%s: detect = %q, %v, want %q", tt.name, format.Name, ok, tt.want)
		}
	}
	if _, ok := detect([]byte{0, 1, 2, 0xff}, allFormats()); ok {
		t.Error("a binary of no format was told one")
	}
}

func TestAuto(t *testing.T) {
	// An empty format tells the format of the content, and reads it as that.
	b, list := decodeWith(t, "", nil, "[Adblock Plus 2.0]\n||ads.example^\nsite.example##.ad\n")
	if b.format != FormatABP || b.tally != (tally{read: 1, ignored: 1}) || !has(list, "a.ads.example") {
		t.Errorf("read as %q, %+v", b.format, b.tally)
	}
	// The options go to the format told, which takes them, or refuses them.
	_, list = decodeWith(t, FormatAuto, Options{"behavior": {"classical"}}, "DOMAIN,rule.example\n")
	if !has(list, "rule.example") {
		t.Error("the options were not given to the format told")
	}
	decode, err := newDecoder(FormatAuto, Options{"code": {"cn"}})
	if err != nil {
		t.Fatal(err)
	}
	var b2 Builder
	if err := decode(strings.NewReader("DOMAIN,rule.example\n"), &b2); err == nil || !strings.Contains(err.Error(), "of no format") {
		t.Errorf("a content of a format that does not take the options was read: %v", err)
	}
	// Options only one format takes are of that format, though the content does not tell it.
	b, list = decodeWith(t, "", Options{"behavior": {"domain"}}, "+.google.com\n.youtube.com\nexample.org\n")
	if b.format != FormatClash || b.tally.read != 3 || !has(list, "www.google.com") {
		t.Errorf("read as %q, %+v", b.format, b.tally)
	}
	for _, options := range []Options{
		{"nothing": {"x"}},
		{"behavior": {"bogus"}},
		{"behavior": {"domain"}, "code": {"cn"}},
	} {
		if _, err := newDecoder(FormatAuto, options); err == nil {
			t.Errorf("options %v, which no format takes, were taken", options)
		}
	}
	if format, _ := FormatOf(""); !slices.Contains(format.Options, "behavior") || !slices.Contains(format.Options, "code") {
		t.Errorf("auto takes %v, not the options of the other formats", format.Options)
	}
}

// allFormats are the formats registered.
func allFormats() []Format {
	var all []Format
	for _, name := range Formats() {
		format, _ := FormatOf(name)
		all = append(all, format)
	}
	return all
}
