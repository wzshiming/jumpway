package config

import (
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/lists"
	"gopkg.in/yaml.v3"
)

// A format with options, as those of the files that hold many lists: the config passes them on without knowing them.
func init() {
	lists.RegisterFormat(lists.Format{Name: "test_tagged", Options: []string{"tag", "attr"}, New: func(options lists.Options) (lists.Decoder, error) {
		if tag, err := options.One("tag"); err != nil || tag == "" {
			return nil, errors.Join(err, errors.New("option tag is required"))
		}
		return func(io.Reader, *lists.Builder) error { return nil }, nil
	}})
}

// TestRoutesReadFromYAMLAndJSON checks that the routes of a forward way, with their ways and the routes after them,
// and the lists are read from both, a single value of a kind standing for a list of one and a number for its text,
// and written back as they were read.
func TestRoutesReadFromYAMLAndJSON(t *testing.T) {
	const text = `
rules:
  - name: auto
    listen: {port: 1087}
    forward:
      way:
        - lb: [socks5://gate.example:1080]
      routes:
        - match: {list: ads}
          action: reject
        - match:
            geoip: [cn, private]
            port: [80, 8000-8999]
          action: direct
        - match: {domain: ["*.corp.example"]}
        - match: {domain: ["*.jp"], network: tcp, port: 443}
          way:
            - lb: [socks5://tokyo.example:1080]
            - lb: [socks5://a.example:1080, socks5://b.example:1080]
          routes:
            - match: {protocol: quic}
              action: reject
            - way:
                - lb: [socks5://osaka.example:1080]
        - way:
            - lb: [socks5://us.example:1080]
lists:
  ads:
    url: https://example.com/ads.txt
    update_interval: 12h
  corp:
    entries: [corp.example, 10.0.0.0/8]
    file: ./corp.txt
  cn:
    url: https://example.com/geo.dat
    format: test_tagged
    options: {tag: cn, attr: [ads, 1]}
`
	hop := func(urls ...string) bridgeconfig.Node { return bridgeconfig.Node{LB: urls} }
	want := []Route{
		{Match: map[string]Values{"list": {"ads"}}, Action: RouteReject},
		{Match: map[string]Values{"geoip": {"cn", "private"}, "port": {"80", "8000-8999"}}, Action: RouteDirect},
		{Match: map[string]Values{"domain": {"*.corp.example"}}},
		{
			Match: map[string]Values{"domain": {"*.jp"}, "network": {"tcp"}, "port": {"443"}},
			Way:   []bridgeconfig.Node{hop("socks5://tokyo.example:1080"), hop("socks5://a.example:1080", "socks5://b.example:1080")},
			Routes: []Route{
				{Match: map[string]Values{"protocol": {"quic"}}, Action: RouteReject},
				{Way: []bridgeconfig.Node{hop("socks5://osaka.example:1080")}},
			},
		},
		{Way: []bridgeconfig.Node{hop("socks5://us.example:1080")}},
	}
	var conf Config
	if err := yaml.Unmarshal([]byte(text), &conf); err != nil {
		t.Fatal(err)
	}
	if got := conf.Rules[0].Forward.Routes; !reflect.DeepEqual(got, want) {
		t.Fatalf("routes read from YAML = %+v, want %+v", got, want)
	}
	if err := Validate(&conf); err != nil {
		t.Fatal(err)
	}
	wantLists := map[string]List{
		"ads":  {URL: "https://example.com/ads.txt", UpdateInterval: "12h"},
		"corp": {Entries: []string{"corp.example", "10.0.0.0/8"}, File: "./corp.txt"},
		"cn":   {URL: "https://example.com/geo.dat", Format: "test_tagged", Options: map[string]Values{"tag": {"cn"}, "attr": {"ads", "1"}}},
	}
	if !reflect.DeepEqual(conf.Lists, wantLists) {
		t.Fatalf("lists read from YAML = %+v, want %+v", conf.Lists, wantLists)
	}

	// The API carries them as JSON, and the store writes them as YAML.
	for name, codec := range map[string]struct {
		marshal   func(any) ([]byte, error)
		unmarshal func([]byte, any) error
	}{"json": {json.Marshal, json.Unmarshal}, "yaml": {yaml.Marshal, yaml.Unmarshal}} {
		data, err := codec.marshal(&conf)
		if err != nil {
			t.Fatal(err)
		}
		var again Config
		if err := codec.unmarshal(data, &again); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, data)
		}
		if !reflect.DeepEqual(again.Rules[0].Forward.Routes, want) || !reflect.DeepEqual(again.Lists, wantLists) {
			t.Fatalf("%s: read back %+v and %+v\n%s", name, again.Rules[0].Forward.Routes, again.Lists, data)
		}
	}
	// The API writes every hop of a way as an object, those of the ways of the routes too: a URL with a "|" stays one.
	piped := Route{Way: []bridgeconfig.Node{hop("cmd:ssh jump | cat")}, Routes: []Route{{Way: []bridgeconfig.Node{hop("socks5://a.example:1080")}}}}
	data, err := json.Marshal(piped)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"routes":[{"way":[{"lb":["socks5://a.example:1080"]}]}],"way":[{"lb":["cmd:ssh jump | cat"]}]}`; string(data) != want {
		t.Fatalf("a route written to JSON = %s, want %s", data, want)
	}
	var single Route
	if err := json.Unmarshal([]byte(`{"match": {"port": 443, "domain": "example.com"}, "action": "direct"}`), &single); err != nil {
		t.Fatal(err)
	}
	if want := (Route{Match: map[string]Values{"port": {"443"}, "domain": {"example.com"}}, Action: RouteDirect}); !reflect.DeepEqual(single, want) {
		t.Fatalf("a route of single values read from JSON = %+v, want %+v", single, want)
	}
	for _, bad := range []string{`{"match": {"port": [[443]]}}`, `{"match": {"domain": {"a": "b"}}}`, `{"match": {"port": true}}`} {
		if err := json.Unmarshal([]byte(bad), &single); err == nil {
			t.Errorf("JSON %s was read as a route", bad)
		}
	}
	for _, bad := range []string{"match: {port: [[443]]}", "match: {domain: {a: b}}"} {
		if err := yaml.Unmarshal([]byte(bad), &single); err == nil {
			t.Errorf("YAML %q was read as a route", bad)
		}
	}
}

// TestForwardTree checks the order the hops of a forward way and of the ways of its routes are listed in, which
// names them, and the hop each is dialed through.
func TestForwardTree(t *testing.T) {
	hop := func(urls ...string) bridgeconfig.Node { return bridgeconfig.Node{LB: urls} }
	forward := Forward{
		Way: []bridgeconfig.Node{hop("exit"), hop("gate")},
		Routes: []Route{
			{Action: RouteReject},
			{},
			{Way: []bridgeconfig.Node{hop("jp-exit"), hop("jp-relay")}, Routes: []Route{
				{Way: []bridgeconfig.Node{hop("osaka")}},
				{Routes: []Route{{Way: []bridgeconfig.Node{hop("kyoto")}}}},
			}},
			{Way: []bridgeconfig.Node{hop("us")}},
		},
	}
	type listed struct {
		url    string
		parent int
	}
	var got []listed
	for _, hop := range forward.Tree() {
		got = append(got, listed{hop.LB[0], hop.Parent})
	}
	want := []listed{{"exit", 1}, {"gate", -1}, {"jp-exit", 3}, {"jp-relay", 0}, {"osaka", 2}, {"kyoto", 2}, {"us", 0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the hops of the tree = %v, want %v", got, want)
	}
	// Without hops of its own, the hops of its routes are dialed from this machine.
	forward.Way = nil
	if got := forward.Tree(); got[0].LB[0] != "jp-exit" || got[1].Parent != -1 || got[4].Parent != -1 {
		t.Fatalf("the hops of a tree without hops before its fork = %+v", got)
	}
	if got := len(forward.Ways()); got != 8 {
		t.Fatalf("Ways lists %d ways, want that of the forward and those of its 7 routes", got)
	}
	visited := 0
	forward.EachRoute(func(Route) { visited++ })
	if visited != 7 {
		t.Fatalf("EachRoute visited %d routes, want 7", visited)
	}
}

func TestValidateRoutes(t *testing.T) {
	routed := func(lists map[string]List, routes ...Route) *Config {
		return &Config{
			Lists: lists,
			Rules: []Rule{
				{Name: "auto", Forward: Forward{Routes: routes}},
				{Name: "fixed", Forward: Forward{Host: "example.com", Port: 22}},
			},
		}
	}
	way := []bridgeconfig.Node{{LB: []string{"socks5://jp.example:1080"}}}
	runValidateCases(t, []validateCase{
		{
			name: "every_target",
			conf: routed(map[string]List{"ads": {Entries: []string{"ads.example"}}},
				Route{Match: map[string]Values{"list": {"ads"}}, Action: RouteReject},
				Route{Match: map[string]Values{"geoip": {"CN"}, "asn": {"AS4134"}}, Action: RouteDirect},
				Route{Match: map[string]Values{"protocol": {"quic"}, "network": {"udp"}, "source": {"192.168.0.0/16"}}, Way: way},
				Route{Match: map[string]Values{"ip": {"192.0.2.1"}, "domain": {"*.example.com"}, "port": {"1-1023"}}},
				Route{Way: way, Routes: []Route{{Match: map[string]Values{"list": {"ads"}}, Action: RouteReject}, {Way: way}}},
			),
		},
		{
			name:      "action_with_way",
			conf:      routed(nil, Route{Action: RouteDirect}, Route{Way: way, Action: RouteDirect}),
			wantError: `rules[0].forward.routes[1].action "direct" ends the path: it takes no way and no routes`,
		},
		{
			name:      "action_with_routes",
			conf:      routed(nil, Route{Action: RouteReject, Routes: []Route{{Action: RouteDirect}}}),
			wantError: `rules[0].forward.routes[0].action "reject" ends the path: it takes no way and no routes`,
		},
		{
			name:      "unknown_action",
			conf:      routed(nil, Route{Action: "drop"}),
			wantError: `rules[0].forward.routes[0].action "drop" is unknown`,
		},
		{
			name:      "way_of_a_route",
			conf:      routed(nil, Route{Way: way}, Route{Way: []bridgeconfig.Node{{}}}),
			wantError: "rules[0].forward.routes[1].way[0] has no proxy URL",
		},
		{
			name:      "routes_of_a_route",
			conf:      routed(nil, Route{Way: way, Routes: []Route{{Way: way}, {Match: map[string]Values{"geoip": {"china"}}}}}),
			wantError: `rules[0].forward.routes[0].routes[1].match.geoip: "china" is no country code of two letters, as cn, nor "private"`,
		},
		{
			name:      "list_of_a_route_of_a_route",
			conf:      routed(nil, Route{Routes: []Route{{Routes: []Route{{Match: map[string]Values{"list": {"cn"}}}}}}}),
			wantError: `rules[0].forward.routes[0].routes[0].routes[0].match.list "cn" is not a list of lists`,
		},
		{
			name: "routes_of_fixed_target",
			conf: &Config{Rules: []Rule{{Name: "fixed", Forward: Forward{Port: 22, Routes: []Route{{Action: RouteDirect}}}}}},

			wantError: "rules[0].forward.routes is only used by proxy rules",
		},
		{
			name:      "unknown_kind",
			conf:      routed(nil, Route{Action: RouteDirect}, Route{Match: map[string]Values{"colour": {"red"}}, Action: RouteDirect}),
			wantError: "rules[0].forward.routes[1].match.colour is not a kind of condition, which are [asn domain geoip ip list network port protocol source]",
		},
		{
			name:      "bad_value",
			conf:      routed(nil, Route{Match: map[string]Values{"geoip": {"china"}}, Action: RouteDirect}),
			wantError: `rules[0].forward.routes[0].match.geoip: "china" is no country code of two letters, as cn, nor "private"`,
		},
		{
			name:      "kind_without_values",
			conf:      routed(nil, Route{Match: map[string]Values{"port": {}}, Action: RouteDirect}),
			wantError: "rules[0].forward.routes[0].match.port has no values",
		},
		{
			name:      "list_not_defined",
			conf:      routed(map[string]List{"ads": {Entries: []string{"ads.example"}}}, Route{Match: map[string]Values{"list": {"ads", "cn"}}, Action: RouteDirect}),
			wantError: `rules[0].forward.routes[0].match.list "cn" is not a list of lists`,
		},
		{
			name:      "list_name",
			conf:      &Config{Lists: map[string]List{"My List": {Entries: []string{"example.com"}}}},
			wantError: `lists: the name "My List" is not made of lower-case letters, digits, "-" and "_", starting with a letter or a digit`,
		},
		{
			name:      "list_without_source",
			conf:      &Config{Lists: map[string]List{"ads": {}}},
			wantError: "lists.ads: has none of entries, file and url",
		},
		{
			name:      "list_file_and_url",
			conf:      &Config{Lists: map[string]List{"ads": {File: "a.txt", URL: "https://example.com/a.txt"}}},
			wantError: "lists.ads: file and url cannot both be set",
		},
		{
			name:      "list_interval",
			conf:      &Config{Lists: map[string]List{"ads": {URL: "https://example.com/a.txt", UpdateInterval: "daily"}}},
			wantError: `lists.ads: update_interval "daily" is not a duration such as "24h"`,
		},
		{
			name:      "list_interval_too_short",
			conf:      &Config{Lists: map[string]List{"ads": {URL: "https://example.com/a.txt", UpdateInterval: "5m"}}},
			wantError: "lists.ads: update_interval 5m0s is shorter than 1h0m0s",
		},
		{
			name:      "list_format",
			conf:      &Config{Lists: map[string]List{"ads": {File: "a.dat", Format: "dat"}}},
			wantError: `lists.ads: format "dat" is not a format, which are abp, autoproxy, test_tagged, text`,
		},
		{
			name:      "list_option_unknown",
			conf:      &Config{Lists: map[string]List{"ads": {File: "a.txt", Options: map[string]Values{"tag": {"cn"}}}}},
			wantError: `lists.ads: format text: option "tag" is unknown: the format takes none`,
		},
		{
			name:      "list_option_of_its_format",
			conf:      &Config{Lists: map[string]List{"cn": {File: "geo.dat", Format: "test_tagged", Options: map[string]Values{"tags": {"cn"}}}}},
			wantError: `lists.cn: format test_tagged: option "tags" is unknown: the format takes tag, attr`,
		},
		{
			name:      "list_option_required",
			conf:      &Config{Lists: map[string]List{"cn": {File: "geo.dat", Format: "test_tagged"}}},
			wantError: "lists.cn: format test_tagged: option tag is required",
		},
		{
			name:      "list_format_without_content",
			conf:      &Config{Lists: map[string]List{"cn": {Entries: []string{"cn.example"}, Format: "test_tagged", Options: map[string]Values{"tag": {"cn"}}}}},
			wantError: "lists.cn: format and options are only used with file or url",
		},
		{
			name:      "list_entry",
			conf:      &Config{Lists: map[string]List{"ads": {Entries: []string{"ads.example", "not a domain"}}}},
			wantError: `lists.ads: entries[1] "not a domain" is no address, CIDR or domain`,
		},
	})
}

// The proxy servers of the ways of the routes are among those of the config.
func TestProxyHostsOfRoutes(t *testing.T) {
	hop := func(url string) []bridgeconfig.Node { return []bridgeconfig.Node{{LB: []string{url}}} }
	conf := &Config{Rules: []Rule{{Name: "auto", Forward: Forward{
		Way: hop("socks5://gate.example:1080"),
		Routes: []Route{
			{Action: RouteDirect},
			{Way: hop("socks5://jp.example:1080"), Routes: []Route{{Way: hop("socks5://osaka.example:1080")}}},
		},
	}}}}
	if got, want := conf.ProxyHosts(), []string{"gate.example", "jp.example", "osaka.example"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ProxyHosts = %q, want %q", got, want)
	}
}

// The formats of package lists are those of the config, each with its own options.
func TestListFormats(t *testing.T) {
	valid := map[string]List{
		"proxied": {URL: "https://example.com/proxied.txt", Format: "autoproxy"},
		"ads":     {URL: "https://example.com/filters.txt", Format: "abp", Entries: []string{"ads.example"}},
		"cn":      {File: "./geo.dat", Format: "test_tagged", Options: map[string]Values{"tag": {"cn"}, "attr": {"ads", "1"}}},
	}
	if err := validateLists("lists", valid); err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		list List
		want string
	}{
		"abp_option":       {List{File: "a.txt", Format: "abp", Options: map[string]Values{"result": {"proxy"}}}, `lists.x: format abp: option "result" is unknown: the format takes none`},
		"autoproxy_option": {List{File: "a.txt", Format: "autoproxy", Options: map[string]Values{"tag": {"cn"}}}, `lists.x: format autoproxy: option "tag" is unknown: the format takes none`},
		"tagged_option":    {List{File: "a.dat", Format: "test_tagged", Options: map[string]Values{"tag": {"cn"}, "result": {"proxy"}}}, `lists.x: format test_tagged: option "result" is unknown: the format takes tag, attr`},
		"tagged_value":     {List{File: "a.dat", Format: "test_tagged", Options: map[string]Values{"tag": {""}}}, "lists.x: format test_tagged: option tag is required"},
	} {
		if err := validateLists("lists", map[string]List{"x": tt.list}); err == nil || err.Error() != tt.want {
			t.Errorf("%s: %v, want %q", name, err, tt.want)
		}
	}
}

func TestListSources(t *testing.T) {
	dir := t.TempDir()
	conf := &Config{Lists: map[string]List{
		"local":    {File: "./lists/corp.txt"},
		"remote":   {URL: "https://example.com/a.txt", UpdateInterval: "2h", Entries: []string{"example.com"}},
		"tagged":   {URL: "https://example.com/geo.dat", Format: "test_tagged", Options: map[string]Values{"tag": {"cn"}, "attr": {"ads", "1"}}},
		"broken":   {},
		"untagged": {URL: "https://example.com/geo.dat", Format: "test_tagged"},
	}}
	sources := conf.ListSources(dir)
	if len(sources) != 3 {
		t.Fatalf("sources = %+v, want the three lists that are valid", sources)
	}
	if got, want := sources["tagged"], (lists.Source{URL: "https://example.com/geo.dat", Format: "test_tagged", Options: lists.Options{"tag": {"cn"}, "attr": {"ads", "1"}}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("source = %+v, want %+v", got, want)
	}
	if got, want := sources["local"].File, filepath.Join(dir, "lists", "corp.txt"); got != want {
		t.Fatalf("file = %q, want %q, under the config directory", got, want)
	}
	if got := sources["remote"]; got.URL != "https://example.com/a.txt" || got.Interval != 2*time.Hour || len(got.Entries) != 1 {
		t.Fatalf("source = %+v", got)
	}
	if got, want := ListCacheDir(dir), filepath.Join(dir, "cache", "lists"); got != want {
		t.Fatalf("ListCacheDir = %q, want %q", got, want)
	}
}
