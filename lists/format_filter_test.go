package lists

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/wzshiming/jumpway/route"
)

// decode returns the list the format reads of content, with how many of its entries were read, ignored and skipped.
func decode(t *testing.T, format string, options Options, content string) (route.Condition, tally) {
	t.Helper()
	decoder, err := newDecoder(format, options)
	if err != nil {
		t.Fatal(err)
	}
	var b Builder
	if err := decoder(strings.NewReader(content), &b); err != nil {
		t.Fatal(err)
	}
	return b.build(), b.tally
}

// wantHeld checks that list holds the targets of held that are true, and no other of them.
func wantHeld(t *testing.T, list route.Condition, held map[string]bool) {
	t.Helper()
	for target, want := range held {
		if got := has(list, target); got != want {
			t.Errorf("the list holds %q = %v, want %v", target, got, want)
		}
	}
}

const autoProxyList = `[AutoProxy 0.2.9]
! Checksum: 0123456789abcdef
! Expires: 6h
||suffix.example
||pathed.example/some/path
|http://exact.example/
|https://prefix.example/some/path
|https://*.wild.example/
.dotted.example
plain.example/with/path
Text.Example
192.0.2.7
|http://198.51.100.7/
.google.*/falundafa
/^https?:\/\/([^\/]+\.)*regex\.(com|net)\/.*/
keyword
q=search
%2Fsearch%3Fq
/not/a/regex
/(?!lookahead)/
|no-scheme.example
||wildq*&id=
/escaped\\\\/
@@||direct.suffix.example
@@|http://www.suffix.example/
@@||narrow.pathed.example/path
@@/^https?:\/\/safe\.regex\.com\//
`

func TestAutoProxy(t *testing.T) {
	held := map[string]bool{
		"suffix.example": true, "a.suffix.example": true, "notsuffix.example": false,
		// A filter of a path stands for its host.
		"pathed.example": true, "a.pathed.example": true,
		"exact.example": true, "www.exact.example": false,
		"prefix.example": true, "www.prefix.example": false,
		"wild.example": false, "a.wild.example": true,
		"dotted.example": true, "a.dotted.example": true,
		"plain.example": true, "a.plain.example": true,
		"text.example": true, "a.text.example": true, "nottext.example": false,
		"192.0.2.7": true, "198.51.100.7": true, "192.0.2.8": false,
		"google.com": true, "www.google.co.jp": true, "notgoogle.com": false,
		"regex.com": true, "a.b.regex.net": true, "regex.org": false,
		"my-keyword.test": true,
		"search":          false, "no-scheme.example": false,
		// The exceptions: a domain, a host alone, a regular expression; one of a path is none of its host.
		"direct.suffix.example": false, "a.direct.suffix.example": false,
		"www.suffix.example": false, "a.www.suffix.example": true,
		"safe.regex.com": false, "unsafe.regex.com": true,
		"narrow.pathed.example": true,
		// A "*" before the query stands for the rest of the host.
		"wildquery.example": true, "a.wildquery.example": true,
	}
	list, counted := decode(t, FormatAutoProxy, nil, autoProxyList)
	if want := (tally{read: 18, ignored: 5, skipped: 1}); counted != want {
		t.Errorf("counted %+v filters, want %+v", counted, want)
	}
	wantHeld(t, list, held)

	// As gfwlist is published: the whole list in base64, in lines.
	encoded := base64.StdEncoding.EncodeToString([]byte(autoProxyList))
	var wrapped strings.Builder
	for len(encoded) > 64 {
		wrapped.WriteString(encoded[:64] + "\n")
		encoded = encoded[64:]
	}
	wrapped.WriteString(encoded + "\n")
	list, counted = decode(t, FormatAutoProxy, nil, wrapped.String())
	if want := (tally{read: 18, ignored: 5, skipped: 1}); counted != want {
		t.Errorf("counted %+v filters of the list in base64, want %+v", counted, want)
	}
	wantHeld(t, list, held)

	if _, err := newDecoder(FormatAutoProxy, Options{"tag": {"x"}}); err == nil {
		t.Error("the format took an option it does not have")
	}
}

const abpList = "\ufeff" + `[Adblock Plus 2.0]
! Title: Test
# A comment, as the lists made for DNS write them.
||ads.example^
||tracker.example^$third-party
||popup.example^$popup,important
||narrow.example^$script,domain=site.example
||pathed.example/banner
||ported.example:8080^
|https://exact.example^
|https://exact-path.example/ads/
bare.example
bare.example/path
adserver.
/ads/banner/*
&ad_type=
site.example##.ad
##.banner
site.example#@#.ad
/^ad[0-9]+\./
/tracking\.js/$script
||wild*.example^
||203.0.113.9^
||anytld.^
.under.example^
://scheme-sep.example^
://prefix-
*end.durasite.example^
|start.
|c.blue.*.example^|
|https://*.strict.example^
/^https?:\/\/[a-z]+\.headered\.example\//$script,header=set-cookie:/^id=/
||query.example*&utm_campaign=$popup
||disabled.example^
||disabled.example^$badfilter
||bad%host.example^
||*.例子.example^
/(?!lookahead)\.example/
@@||good.ads.example^
@@||ads.example^$script
@@|https://safe.tracker.example/
`

func TestABP(t *testing.T) {
	list, counted := decode(t, FormatABP, nil, abpList)
	if want := (tally{read: 18, ignored: 17, skipped: 3}); counted != want {
		t.Errorf("counted %+v filters, want %+v", counted, want)
	}
	wantHeld(t, list, map[string]bool{
		"ads.example": true, "a.ads.example": true,
		"tracker.example": true, "popup.example": true,
		// A filter of some requests of a host, of a path or of a port of it blocks no host.
		"narrow.example": false, "pathed.example": false, "ported.example": false, "exact-path.example": false,
		"exact.example": true, "www.exact.example": false,
		"bare.example": true, "www.bare.example": false,
		"adserver": false, "site.example": false,
		// A regular expression of hosts.
		"ad1.example": true, "ad.example": false,
		"wild1.example": true, "a.wildcard.example": true, "notwild.example": false,
		"203.0.113.9": true, "203.0.113.10": false,
		"anytld.example": true, "a.anytld.test": true, "anytld": false, "manytld.example": false,
		"under.example": false, "a.under.example": true,
		// As the lists made for DNS write them.
		"scheme-sep.example": true, "a.scheme-sep.example": false,
		"prefix-1.example": true, "a.prefix-1.example": false,
		"end.durasite.example": true, "frontend.durasite.example": true, "durasite.example": false,
		"start.example": true, "a.start.example": false,
		"c.blue.x.example": true, "c.blue.example": false,
		"strict.example": false, "a.strict.example": true,
		// A regular expression of some requests, whose options hold one of their own; a host and its query; a filter
		// another turns off with $badfilter.
		"a.headered.example": false, "query.example": false, "disabled.example": false,
		// The exceptions, of which one of some requests is none.
		"good.ads.example": false, "a.good.ads.example": false,
		"safe.tracker.example": false, "a.safe.tracker.example": true,
	})
	// A page served in place of the list holds no filter of a host.
	if _, counted := decode(t, FormatABP, nil, "<html>\n<body>Not found</body>\n</html>\n"); counted.read != 0 {
		t.Errorf("counted %+v filters of a page, want none read", counted)
	}
}

// A regular expression of URLs is tried on the root of the host, and waits for the host of an address to be sniffed.
func TestURLRegexps(t *testing.T) {
	list, _ := decode(t, FormatAutoProxy, nil, `/^https:\/\/secure\.example\//`+"\n"+`/^http:\/\/\[2001:db8::1\]\//`+"\n")
	wantHeld(t, list, map[string]bool{"secure.example": true, "insecure.example": false, "2001:db8::1": true, "2001:db8::2": false})
	unsniffed := route.NewRequest("tcp", "192.0.2.1:443")
	if got := list.Match(context.Background(), nil, &unsniffed); got != route.Sniff {
		t.Errorf("an address that was not sniffed = %v, want Sniff", got)
	}
}
