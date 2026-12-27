package translate

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"

	"github.com/wzshiming/jumpway/settings/config"
)

// wayNames are the names of the ways of out.
func wayNames(out *boredconfig.Config) []string {
	var names []string
	for _, way := range out.Ways {
		names = append(names, way.Name)
	}
	return names
}

// TestAddresses has bored take a host written with whitespace around it or in brackets, and a disabled rule whose address
// it does not take beside the others.
func TestAddresses(t *testing.T) {
	conf := settings(t, `
rules:
  - {name: a, listen: {host: " [::1]", port: 1}, forward: {host: "example.com ", port: 80}}
  - {name: b, disabled: true, listen: {host: "a b", port: 2}}
  - {name: c, disabled: true, listen: {port: 3}, forward: {host: "a b", port: 80}}
  - {name: d, disabled: true, listen: {host: "a b", port: 4, way: [{lb: ["ssh://a:22"]}]}}
`)
	out, _, err := Config(conf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := bored.Validate(out); err != nil {
		t.Error(err)
	}
	want := []boredconfig.Forward{{Name: "a", Listen: "[::1]:1", Forward: "example.com:80", ForwardWay: "a"}}
	if !reflect.DeepEqual(out.Forwards, want) || len(out.Proxies) != 0 {
		t.Errorf("the forwards are %+v, the proxies %+v", out.Forwards, out.Proxies)
	}
}

// TestWaysOfDisabledRules has the way of a disabled rule written only when something else goes out by it: bored downloads
// the databases for any way that asks for them.
func TestWaysOfDisabledRules(t *testing.T) {
	const located = `
  - {name: far, disabled: true, forward: {routes: [{match: {geoip: cn}, action: direct}]}}
  - {name: off, disabled: true, forward: {routes: [{match: {port: 1}, routes: [{rule: far}]}]}}`
	for name, test := range map[string]struct {
		text   string
		probes *Probes
		want   []string
	}{
		"nothing":      {text: "", want: []string{"on"}},
		"route":        {text: "\n  - {name: by, forward: {routes: [{match: {port: 2}, routes: [{rule: off}]}]}}", want: []string{"far", "off", "on", "by"}},
		"dns":          {text: "\ndns: {groups: [{name: g, servers: [192.0.2.1], rule: off}]}", want: []string{"far", "off", "on"}},
		"hosts file":   {text: "\ndns: {groups: [{name: g, hosts_files: [{url: 'http://a.example', download_rule: far}]}]}", want: []string{"far", "on"}},
		"list":         {text: "\nlists: [{name: l, sources: [{url: 'http://a.example', download_rule: off}]}]", want: []string{"far", "off", "on"}},
		"default":      {text: "\ndefaults: {download_rule: far}", want: []string{"far", "on"}},
		"ip location":  {text: "\nip_location: {download_rule: off}", want: []string{"far", "off", "on"}},
		"capture, off": {text: "\ncapture: {mode: auto, rule: off}", want: []string{"on"}},
		"tests":        {text: "", probes: &Probes{Username: "u", Password: "p"}, want: []string{"on"}},
		"its test":     {text: "", probes: &Probes{Username: "u", Password: "p", Disabled: map[string]bool{"far": true}}, want: []string{"far", "on"}},
	} {
		t.Run(name, func(t *testing.T) {
			conf := settings(t, "rules:"+located+"\n  - {name: on}"+test.text)
			out, _, err := Config(conf, Options{Probes: test.probes})
			if err != nil {
				t.Fatal(err)
			}
			if got := wayNames(out); !slices.Equal(got, test.want) {
				t.Errorf("the ways are %q, want %q", got, test.want)
			}
			if err := bored.Validate(out); err != nil {
				t.Error(err)
			}
		})
	}
}

// TestUnwrittenWayRefused has the routes of a disabled rule still checked, by the names of the settings.
func TestUnwrittenWayRefused(t *testing.T) {
	conf := settings(t, `
rules:
  - {name: a}
  - {name: tun, disabled: true, forward: {routes: [{match: {geoip: china}}]}}
`)
	_, _, err := Config(conf, Options{})
	if err == nil || !strings.HasPrefix(err.Error(), `rules[1].forward.routes[0].match.geoip: "china"`) {
		t.Errorf("refused as %v", err)
	}
}

// TestRoutesToUnwrittenWay has a trace go along a disabled rule whose way the runtime does not have.
func TestRoutesToUnwrittenWay(t *testing.T) {
	conf := settings(t, `
rules:
  - {name: on}
  - {name: far, disabled: true, forward: {way: [{lb: ["http://a:1"]}], routes: [{match: {port: 1}, action: reject}, {rule: on}]}}
  - {name: off, disabled: true, forward: {routes: [{match: {port: 2}, rule: far}]}}
`)
	converted, err := Routes(conf, []config.Route{{Rule: "off"}, {Rule: "on"}})
	if err != nil {
		t.Fatal(err)
	}
	port := func(port string) boredconfig.Match {
		return boredconfig.Match{Kinds: map[string][]string{"port": {port}}}
	}
	want := []boredconfig.Route{
		{Routes: []boredconfig.Route{{Match: port("2"), Hops: []boredconfig.Hop{{"http://a:1"}}, Routes: []boredconfig.Route{
			{Match: port("1"), Action: "reject"}, {ForwardWay: "on"},
		}}}},
		{ForwardWay: "on"},
	}
	if !reflect.DeepEqual(converted, want) {
		t.Errorf("converted to %+v, want %+v", converted, want)
	}
}
