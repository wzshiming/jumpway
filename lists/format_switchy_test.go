package lists

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/wzshiming/jumpway/route"
)

const switchyResults = `[SwitchyOmega Conditions]
; Require: SwitchyOmega >= 2.3.2
@with result

*.proxied.example +proxy
exact.example +proxy
HostWildcard: *.multi.example|second.example +proxy
**.strict.example +proxy
*keyword* +proxy
192.168.* +lan
HostRegex: ^re[0-9]+\.example$ +proxy
UrlWildcard: *://url.example/path/* +proxy
UrlRegex: ^https://urlre\.example/ +proxy
Keyword: word +proxy
K: text.example +proxy
Ip: 203.0.113.0/24 +proxy
*.direct.proxied.example +direct
*.other.example +other
!excl.proxied.example
Disabled: *.off.example +proxy
HostLevels: 1~2 +proxy
Time: 9~17 +proxy
no result here
* +direct
`

func TestSwitchyWithResults(t *testing.T) {
	// Without the option, the list is what leads anywhere but direct, where everything else does.
	list, read, skipped := decode(t, FormatSwitchy, nil, switchyResults)
	if read != 16 || skipped != 3 {
		t.Errorf("read %d conditions and left out %d, want 16 and 3", read, skipped)
	}
	wantHeld(t, list, map[string]bool{
		"proxied.example": true, "a.proxied.example": true,
		"exact.example": true, "a.exact.example": false,
		"multi.example": true, "a.multi.example": true, "second.example": true, "a.second.example": false,
		"strict.example": false, "a.strict.example": true,
		"has-keyword-in.test": true,
		"192.168.1.1":         true, "192.169.0.1": false,
		"re12.example": true, "re.example": false,
		// A condition of a path of a host stands for the host.
		"url.example": true, "urlre.example": true,
		"my-word.test": true, "text.example": true, "a.text.example": true,
		"203.0.113.5":   true,
		"other.example": true,
		"off.example":   false, "unlisted.example": false,
		// What leads to direct, and what is written to lead out of the list, are its exceptions.
		"direct.proxied.example": false, "a.direct.proxied.example": false,
		"excl.proxied.example": false, "a.excl.proxied.example": true,
	})

	// The results the list is made of, by name: the others are exceptions.
	list, _, _ = decode(t, FormatSwitchy, Options{"result": {"Proxy", "lan"}}, switchyResults)
	wantHeld(t, list, map[string]bool{
		"proxied.example": true, "192.168.1.1": true, "other.example": false, "direct.proxied.example": false, "unlisted.example": false,
	})
	// The result of everything else makes a list of everything but what leads elsewhere.
	list, _, _ = decode(t, FormatSwitchy, Options{"result": {"direct"}}, switchyResults)
	wantHeld(t, list, map[string]bool{
		"unlisted.example": true, "198.51.100.1": true,
		"proxied.example": false, "excl.proxied.example": false, "a.proxied.example": false, "other.example": false, "192.168.1.1": false, "203.0.113.5": false,
	})

	for _, options := range []Options{{"result": {" "}}, {"results": {"proxy"}}} {
		if _, err := newDecoder(FormatSwitchy, options); err == nil {
			t.Errorf("the options %v were taken", options)
		}
	}
}

func TestSwitchyConditions(t *testing.T) {
	// Without results, and without the line that names the format.
	list, read, skipped := decode(t, FormatSwitchy, nil, `
; A list of conditions.
*.plain.example
!safe.plain.example
W: 10.*
UR: (
`)
	if read != 3 || skipped != 1 {
		t.Errorf("read %d conditions and left out %d, want 3 and 1", read, skipped)
	}
	wantHeld(t, list, map[string]bool{
		"plain.example": true, "a.plain.example": true, "safe.plain.example": false, "10.1.2.3": true, "11.0.0.1": false,
	})

	// A condition of everything is everything, but for the exceptions.
	list, _, _ = decode(t, FormatSwitchy, nil, "*\n!*.lan.example\n")
	wantHeld(t, list, map[string]bool{"anything.example": true, "192.0.2.1": true, "a.lan.example": false})
}

func TestSwitchyLegacy(t *testing.T) {
	list, read, skipped := decode(t, FormatSwitchy, nil, `; Summary: A rule list of Proxy Switchy.
; Author: someone
*://before.example/*

#BEGIN

[Wildcard]
*://legacy.example/*
*.sub.legacy.example/*
part.example
*://*.wide.example/*
!*://safe.wide.example/*
@http://literal.example/*
*://pathed.example/some/path*

[RegExp]
^https?://([^/]+\.)?regexp\.example/
(

[Unknown]
*://unknown.example/*

#END
*://after.example/*
`)
	if read != 8 || skipped != 1 {
		t.Errorf("read %d conditions and left out %d, want 8 and 1", read, skipped)
	}
	wantHeld(t, list, map[string]bool{
		"legacy.example": true, "a.legacy.example": false,
		"sub.legacy.example": true, "a.sub.legacy.example": true,
		// A pattern is one of a part of the URL.
		"part.example": true, "counterpart.example.test": true,
		"wide.example": true, "a.wide.example": true, "safe.wide.example": false,
		"literal.example": true, "pathed.example": true,
		"regexp.example": true, "a.regexp.example": true, "notregexp.example": false,
		"before.example": false, "after.example": false, "unknown.example": false,
	})
}

// What a list excepts is not of it, whatever holds it: its file or the entries of the config.
func TestExceptions(t *testing.T) {
	var b Builder
	b.Text("192.0.2.0/24")
	b.Text("listed.example")
	if !b.Except().Text("safe.listed.example") || !b.Except().Text("192.0.2.128/25") {
		t.Fatal("the exceptions were not read")
	}
	list := b.build()
	wantHeld(t, list, map[string]bool{
		"listed.example": true, "a.listed.example": true, "safe.listed.example": false,
		"192.0.2.1": true, "192.0.2.129": false, "198.51.100.1": false,
	})
	// An address of the list may be that of an exception until it is sniffed.
	unsniffed := route.NewRequest("tcp", "192.0.2.1:443")
	if got := list.Match(context.Background(), nil, &unsniffed); got != route.Sniff {
		t.Errorf("an address of the list that was not sniffed = %v, want Sniff", got)
	}
	sniffed := route.NewRequest("tcp", "192.0.2.1:443")
	sniffed.Domain, sniffed.Sniffed = "safe.listed.example", true
	if got := list.Match(context.Background(), nil, &sniffed); got != route.No {
		t.Errorf("an address of the list whose domain is an exception = %v, want No", got)
	}
	// What the list does not hold is not asked of the exceptions.
	other := route.NewRequest("tcp", "198.51.100.1:443")
	other.Sniffed = true
	if got := list.Match(context.Background(), nil, &other); got != route.No {
		t.Errorf("an address the list does not hold = %v, want No", got)
	}
	// A list without exceptions is the Set it was.
	var plain Builder
	plain.Text("listed.example")
	plain.Except()
	if _, ok := plain.build().(*route.Set); !ok {
		t.Error("a list whose exceptions are empty is no Set")
	}

	dir := t.TempDir()
	file := filepath.Join(dir, "filters.txt")
	if err := os.WriteFile(file, []byte("||ads.example^\n@@||good.ads.example^\n@@||inline.example^\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := New(nil, nil)
	defer m.Close()
	m.Configure(dir, map[string]Source{"ads": {File: file, Format: FormatABP, Entries: []string{"inline.example", "more.example"}}})
	wantHeld(t, m.Get("ads"), map[string]bool{
		"ads.example": true, "good.ads.example": false, "more.example": true, "inline.example": false,
	})
	if status := statusOf(t, m, "ads"); status.Entries != 5 || status.Error != "" {
		t.Errorf("status = %+v, want 5 entries", status)
	}
}
