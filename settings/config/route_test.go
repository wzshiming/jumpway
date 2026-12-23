package config

import (
	"encoding/json"
	"reflect"
	"testing"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"gopkg.in/yaml.v3"
)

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
  - name: ads
    sources:
      - url: https://example.com/ads.txt
        update_interval: 12h
      - file: ./ads.txt
        format: abp
  - name: corp
    entries: [corp.example, 10.0.0.0/8]
    sources: [{file: ./corp.txt}]
  - name: cn
    sources:
      - url: https://example.com/geo.dat
        format: geosite
        options: {code: cn, attribute: [ads, 1]}
`
	hop := func(urls ...string) bridgeconfig.Node { return bridgeconfig.Node{LB: urls} }
	want := []Route{
		{Match: Match{Kinds: map[string]Values{"list": {"ads"}}}, Action: RouteReject},
		{Match: Match{Kinds: map[string]Values{"geoip": {"cn", "private"}, "port": {"80", "8000-8999"}}}, Action: RouteDirect},
		{Match: Match{Kinds: map[string]Values{"domain": {"*.corp.example"}}}},
		{
			Match: Match{Kinds: map[string]Values{"domain": {"*.jp"}, "network": {"tcp"}, "port": {"443"}}},
			Way:   []bridgeconfig.Node{hop("socks5://tokyo.example:1080"), hop("socks5://a.example:1080", "socks5://b.example:1080")},
			Routes: []Route{
				{Match: Match{Kinds: map[string]Values{"protocol": {"quic"}}}, Action: RouteReject},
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
	wantLists := []List{
		{Name: "ads", Sources: []ListSource{{URL: "https://example.com/ads.txt", UpdateInterval: "12h"}, {File: "./ads.txt", Format: "abp"}}},
		{Name: "corp", Entries: []string{"corp.example", "10.0.0.0/8"}, Sources: []ListSource{{File: "./corp.txt"}}},
		{Name: "cn", Sources: []ListSource{{URL: "https://example.com/geo.dat", Format: "geosite", Options: map[string]Values{"code": {"cn"}, "attribute": {"ads", "1"}}}}},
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
	if want := (Route{Match: Match{Kinds: map[string]Values{"port": {"443"}, "domain": {"example.com"}}}, Action: RouteDirect}); !reflect.DeepEqual(single, want) {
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
	routed := func(lists []List, routes ...Route) *Config {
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
			conf: routed([]List{{Name: "ads", Entries: []string{"ads.example"}}},
				Route{Match: Match{Kinds: map[string]Values{"list": {"ads"}}}, Action: RouteReject},
				Route{Match: Match{Kinds: map[string]Values{"geoip": {"CN"}, "asn": {"AS4134"}}}, Action: RouteDirect},
				Route{Match: Match{Kinds: map[string]Values{"protocol": {"quic"}, "network": {"udp"}, "source": {"192.168.0.0/16"}}}, Way: way},
				Route{Match: Match{Kinds: map[string]Values{"ip": {"192.0.2.1"}, "domain": {"*.example.com"}, "port": {"1-1023"}}}},
				Route{Way: way, Routes: []Route{{Match: Match{Kinds: map[string]Values{"list": {"ads"}}}, Action: RouteReject}, {Way: way}}},
			),
		},
		{
			name: "rule_of_a_route",
			conf: &Config{Rules: []Rule{
				{Name: "auto", Forward: Forward{Routes: []Route{{Way: way, Routes: []Route{{Rule: "office"}}}, {Rule: "office"}}}},
				{Name: "office", Forward: Forward{Way: way, Routes: []Route{{Action: RouteDirect}}}},
			}},
		},
		{
			name:      "rule_unknown",
			conf:      routed(nil, Route{Routes: []Route{{Rule: "gone"}}}),
			wantError: `rules[0].forward.routes[0].routes[0].rule "gone" is not a rule`,
		},
		{
			name:      "rule_fixed_target",
			conf:      routed(nil, Route{Rule: "fixed"}),
			wantError: `rules[0].forward.routes[0].rule "fixed" forwards to a fixed target, not a proxy rule`,
		},
		{
			name: "routes_of_fixed_target",
			conf: &Config{Rules: []Rule{{Name: "fixed", Forward: Forward{Port: 22, Routes: []Route{{Action: RouteDirect}}}}}},

			wantError: "rules[0].forward.routes is only used by proxy rules",
		},
		{
			// What the values, the entries and the values of the options say is for the runtime to check.
			name: "value_for_the_runtime_to_check",
			conf: routed(nil, Route{Match: Match{Kinds: map[string]Values{"geoip": {"china"}}}, Action: RouteDirect}),
		},
		{
			name: "list_option_for_the_runtime_to_require",
			conf: &Config{Lists: []List{{Name: "cn", Sources: []ListSource{{File: "geo.dat", Format: "geosite"}}}}},
		},
		{
			name:      "list_download_rule_unknown",
			conf:      &Config{Lists: []List{{Name: "ads", Sources: []ListSource{{URL: "https://example.com/a.txt", DownloadRule: "gone"}}}}},
			wantError: `lists[0].sources[0].download_rule "gone" is not a rule`,
		},
		{
			name: "list_download_rule_fixed_target",
			conf: &Config{
				Rules: []Rule{{Name: "fixed", Listen: Listen{Port: 1}, Forward: Forward{Port: 2}}},
				Lists: []List{{Name: "ads", Sources: []ListSource{{URL: "https://example.com/a.txt", DownloadRule: "fixed"}}}},
			},
			wantError: `lists[0].sources[0].download_rule "fixed" forwards to a fixed target, not a proxy rule`,
		},
		{
			name: "list_entry_for_the_runtime_to_check",
			conf: &Config{Lists: []List{{Name: "ads", Entries: []string{"ads.example", "not a domain"}}}},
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

// TestMatchBooleans checks that not, and and or are read beside the kinds from YAML and JSON, a single match without
// a list, and are written back the same.
func TestMatchBooleans(t *testing.T) {
	kinds := func(kind string, values ...string) Match { return Match{Kinds: map[string]Values{kind: values}} }
	const text = `
match:
  network: tcp
  not: {geoip: [cn, private]}
  and:
  - not: [{port: 22}, {port: 23}]
  or:
  - {list: work}
  - {domain: "*.example.com", port: 443}
action: direct
`
	want := Route{Action: RouteDirect, Match: Match{
		Kinds: map[string]Values{"network": {"tcp"}},
		Not:   Matches{kinds("geoip", "cn", "private")},
		And:   Matches{{Not: Matches{kinds("port", "22"), kinds("port", "23")}}},
		Or:    Matches{kinds("list", "work"), {Kinds: map[string]Values{"domain": {"*.example.com"}, "port": {"443"}}}},
	}}
	var fromYAML Route
	if err := yaml.Unmarshal([]byte(text), &fromYAML); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromYAML, want) {
		t.Fatalf("read from YAML = %+v, want %+v", fromYAML, want)
	}
	written, err := yaml.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var again Route
	if err := yaml.Unmarshal(written, &again); err != nil || !reflect.DeepEqual(again, want) {
		t.Fatalf("written to YAML as\n%s\nand read back = %+v, %v", written, again, err)
	}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	const wantJSON = `{"match":{"and":[{"not":[{"port":["22"]},{"port":["23"]}]}],"network":["tcp"],"not":[{"geoip":["cn","private"]}],"or":[{"list":["work"]},{"domain":["*.example.com"],"port":["443"]}]},"action":"direct"}`
	if string(data) != wantJSON {
		t.Fatalf("written to JSON = %s, want %s", data, wantJSON)
	}
	var fromJSON Route
	if err := json.Unmarshal([]byte(`{"action":"direct","match":{"network":"tcp","not":{"geoip":["cn","private"]},"and":[{"not":[{"port":22},{"port":23}]}],"or":[{"list":"work"},{"domain":"*.example.com","port":443}]}}`), &fromJSON); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromJSON, want) {
		t.Fatalf("read from JSON = %+v, want %+v", fromJSON, want)
	}
	for _, bad := range []string{`{"match": {"not": "cn"}}`, `{"match": {"or": [{"port": true}]}}`, `{"match": {"and": {"not": [1]}}}`} {
		if err := json.Unmarshal([]byte(bad), &fromJSON); err == nil {
			t.Errorf("JSON %s was read as a route", bad)
		}
	}

	if err := Validate(&Config{
		Lists: []List{{Name: "work", Entries: []string{"work.example"}}},
		Rules: []Rule{{Name: "auto", Forward: Forward{Routes: []Route{want}}}},
	}); err != nil {
		t.Fatalf("validating = %v", err)
	}
}
