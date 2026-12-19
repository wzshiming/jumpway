package lists

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/wzshiming/jumpway/route"
)

// decodeWith decodes content in the format name with options, failing the test on an error.
func decodeWith(t *testing.T, name string, options Options, content string) (*Builder, route.Condition) {
	t.Helper()
	decode, err := newDecoder(name, options)
	if err != nil {
		t.Fatal(err)
	}
	var b Builder
	if err := decode(strings.NewReader(content), &b); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return &b, b.build()
}

// holds checks what list holds, by target, a domain or an address.
func holds(t *testing.T, list route.Condition, want map[string]bool) {
	t.Helper()
	for target, held := range want {
		if got := has(list, target); got != held {
			t.Errorf("the list holds %q = %v, want %v", target, got, held)
		}
	}
}

func TestDecodeClash(t *testing.T) {
	_, list := decodeWith(t, FormatClash, Options{"behavior": {"domain"}}, `payload:
  - 'exact.example'
  - '+.both.example'
  - '.under.example'
  - '*.one.example'
`)
	holds(t, list, map[string]bool{
		"exact.example": true, "x.exact.example": false,
		"both.example": true, "a.b.both.example": true,
		"under.example": false, "x.under.example": true,
		"a.one.example": true, "a.b.one.example": false, "one.example": false,
	})

	_, list = decodeWith(t, FormatClash, Options{"behavior": {"ipcidr"}}, "payload:\n  - 192.0.2.0/24\n  - '2001:db8::/32'\n")
	holds(t, list, map[string]bool{"192.0.2.7": true, "2001:db8::1": true, "198.51.100.1": false})

	b, list := decodeWith(t, FormatClash, Options{"behavior": {"classical"}}, `
# a provider in text
DOMAIN,exact.example
DOMAIN-SUFFIX,suffix.example
DOMAIN-KEYWORD,track
DOMAIN-WILDCARD,img?.wild.example
DOMAIN-REGEX,^ad[0-9]+\.example$
IP-CIDR,192.0.2.0/24,no-resolve
IP-CIDR6,2001:db8::/32
DST-PORT,8000-8999
PROCESS-NAME,curl
PROCESS-PATH,C:\Program Files\App\app.exe
GEOIP,cn
GEOIP,LAN,no-resolve
IP-ASN,13335
RULE-SET,other
`)
	if want := (tally{read: 13, ignored: 1}); b.tally != want {
		t.Fatalf("classical counted %+v, want %+v", b.tally, want)
	}
	holds(t, list, map[string]bool{
		"exact.example": true, "suffix.example": true, "a.suffix.example": true,
		"my-tracker.test": true, "img1.wild.example": true, "img12.wild.example": false,
		"ad7.example": true, "192.0.2.1": true, "2001:db8::5": true, "other.example": false,
	})
	if !hasPort(list, 8080) || hasPort(list, 443) {
		t.Fatal("the classical DST-PORT is not of the list")
	}
	if !hasProcess(list, "curl", "/usr/bin/curl") || !hasProcess(list, "app.exe", `C:\Program Files\App\app.exe`) ||
		hasProcess(list, "wget", "/usr/bin/wget") {
		t.Fatal("the classical PROCESS-NAME and PROCESS-PATH are not of the list alone")
	}

	// Without a behavior, each entry is read as what it looks like.
	_, list = decodeWith(t, FormatClash, nil, "payload:\n  - '+.auto.example'\n  - 203.0.113.0/24\n  - DOMAIN,rule.example\n")
	holds(t, list, map[string]bool{"x.auto.example": true, "203.0.113.9": true, "rule.example": true})

	if _, err := newDecoder(FormatClash, Options{"behavior": {"geosite"}}); err == nil {
		t.Fatal("a behavior Clash has not was taken")
	}
	var b2 Builder
	if err := decodeClash(strings.NewReader("MRS\x01\x00binary"), &b2, ""); err == nil {
		t.Fatal("a binary .mrs provider was read")
	}
}

func TestDecodeSingBox(t *testing.T) {
	b, list := decodeWith(t, FormatSingBox, nil, `{
  "version": 2,
  "rules": [
    {"domain": ["exact.example"], "domain_suffix": ["suffix.example", ".under.example"]},
    {"domain_keyword": "track", "domain_regex": "^ad[0-9]+\\.example$", "ip_cidr": ["192.0.2.0/24"]},
    {"domain_suffix": "ported.example", "port": [8443]},
    {"type": "logical", "mode": "and", "rules": [{"domain_suffix": "corp.example"}, {"domain": "public.corp.example", "invert": true}]},
    {"type": "logical", "mode": "and", "rules": [{"domain": "both.example"}, {"port_range": ["1000:2000"]}]},
    {"process_name": ["curl"], "process_path": "/opt/app/bin/app"},
    {"package_name": ["com.example.app"]}
  ]
}`)
	// A rule is as many entries as its values; one of what a list does not read, as of an app of Android, is ignored.
	if want := (tally{read: 14, ignored: 1}); b.tally != want {
		t.Fatalf("counted %+v, want %+v", b.tally, want)
	}
	holds(t, list, map[string]bool{
		"exact.example": true, "x.exact.example": false,
		"suffix.example": true, "a.suffix.example": true,
		"under.example": false, "a.under.example": true,
		"my-tracker.test": true, "ad1.example": true, "192.0.2.4": true,
		// On 443: the rule of port 8443 matches not, nor that of both.example on 1000-2000.
		"ported.example": false, "both.example": false, "other.example": false,
		"a.corp.example": true, "public.corp.example": false,
	})
	if !hasProcess(list, "curl", "/usr/bin/curl") || !hasProcess(list, "app", "/opt/app/bin/app") || hasProcess(list, "wget", "") {
		t.Fatal("the rule of process_name and process_path is not of the list alone")
	}
	at := func(target string, port uint16) bool {
		r := route.NewRequest("tcp", target)
		r.Port, r.Sniffed = port, true
		return list.Match(t.Context(), nil, &r) == route.Yes
	}
	if !at("ported.example:0", 8443) || !at("both.example:0", 1500) || at("both.example:0", 2500) {
		t.Fatal("the rules of a domain and a port do not hold that domain on that port alone")
	}
	if _, err := newDecoder(FormatSingBox, nil); err != nil {
		t.Fatal(err)
	}
	var b2 Builder
	if err := decodeSingBox(strings.NewReader("SRS\x01binary"), &b2); err == nil {
		t.Fatal("a binary .srs rule set was read")
	}
}

// protoField encodes one field of a protocol buffer: a varint for a uint64, else length-delimited bytes.
func protoField(field int, value any) []byte {
	varint := func(v uint64) []byte {
		var out []byte
		for v >= 0x80 {
			out = append(out, byte(v)|0x80)
			v >>= 7
		}
		return append(out, byte(v))
	}
	switch v := value.(type) {
	case uint64:
		return append(varint(uint64(field)<<3|wireVarint), varint(v)...)
	case string:
		return protoField(field, []byte(v))
	case []byte:
		return append(append(varint(uint64(field)<<3|wireBytes), varint(uint64(len(v)))...), v...)
	}
	panic("no field of this type")
}

func protoMessage(fields ...[]byte) []byte {
	var out []byte
	for _, field := range fields {
		out = append(out, field...)
	}
	return out
}

func TestDecodeGeoSite(t *testing.T) {
	domain := func(kind uint64, value string, attributes ...string) []byte {
		fields := [][]byte{protoField(1, kind), protoField(2, value)}
		for _, attribute := range attributes {
			fields = append(fields, protoField(3, protoMessage(protoField(1, attribute), protoField(2, uint64(1)))))
		}
		return protoField(2, protoMessage(fields...))
	}
	dat := protoMessage(
		protoField(1, protoMessage(protoField(1, "CN"),
			domain(2, "root.cn.example"), domain(3, "full.cn.example", "ads"), domain(0, "keyword"), domain(1, `^re[0-9]\.example$`))),
		protoField(1, protoMessage(protoField(1, "OTHER"), domain(2, "other.example"))),
	)
	_, list := decodeWith(t, FormatGeoSite, Options{"code": {"cn"}}, string(dat))
	holds(t, list, map[string]bool{
		"root.cn.example": true, "x.root.cn.example": true, "full.cn.example": true, "x.full.cn.example": false,
		"a-keyword.test": true, "re1.example": true, "other.example": false,
	})
	_, list = decodeWith(t, FormatGeoSite, Options{"code": {"cn"}, "attribute": {"@ads"}}, string(dat))
	holds(t, list, map[string]bool{"full.cn.example": true, "root.cn.example": false})

	decode, err := newDecoder(FormatGeoSite, Options{"code": {"jp"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := decode(strings.NewReader(string(dat)), &Builder{}); err == nil || !strings.Contains(err.Error(), "code jp") {
		t.Fatalf("a code the file has not = %v, want it told", err)
	}
	if err := decode(strings.NewReader("\x0a\xff"), &Builder{}); err == nil {
		t.Fatal("what is cut short was read")
	}
	if _, err := newDecoder(FormatGeoSite, nil); err == nil {
		t.Fatal("geosite without a code was taken")
	}
}

func TestDecodeGeoIP(t *testing.T) {
	cidr := func(prefix string) []byte {
		p := netip.MustParsePrefix(prefix)
		return protoField(2, protoMessage(protoField(1, p.Addr().AsSlice()), protoField(2, uint64(p.Bits()))))
	}
	dat := protoMessage(
		protoField(1, protoMessage(protoField(1, "CN"), cidr("192.0.2.0/24"), cidr("2001:db8::/32"))),
		protoField(1, protoMessage(protoField(1, "NOT-PRIVATE"), cidr("10.0.0.0/8"), protoField(3, uint64(1)))),
	)
	_, list := decodeWith(t, FormatGeoIP, Options{"code": {"cn"}}, string(dat))
	holds(t, list, map[string]bool{"192.0.2.9": true, "2001:db8::1": true, "198.51.100.1": false})
	_, list = decodeWith(t, FormatGeoIP, Options{"code": {"not-private"}}, string(dat))
	holds(t, list, map[string]bool{"10.1.2.3": false, "198.51.100.1": true, "2001:db8::1": true})
}
