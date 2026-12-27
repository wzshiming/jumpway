package translate

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/bridge/chain"

	"github.com/wzshiming/jumpway/app/api"
)

func TestMain(m *testing.M) {
	// The tests dial servers of this machine, which NO_PROXY of the environment may name.
	chain.NoProxy, chain.OnlyProxy = nil, nil
	os.Exit(m.Run())
}

const handingRules = `
rules:
  - name: a
    listen: {port: 1087}
    forward:
      way: [{lb: ["http://a0:1"]}, {lb: ["http://a1:1"]}]
      routes:
        - {match: {port: 1}, way: [{lb: ["http://a2:1"]}], routes: [{match: {port: 2}, rule: tun}, {way: [{lb: ["http://a3:1"]}]}]}
        - {match: {port: 3}, rule: tun}
        - {way: [{lb: ["http://a4:1"]}]}
  - name: tun
    listen: {port: 1088, way: [{lb: ["http://l0:1"]}, {lb: ["http://l1:1"]}]}
    forward: {way: [{lb: ["http://t0:1"]}], routes: [{match: {port: 4}, rule: c}, {way: [{lb: ["http://t1:1"]}]}]}
  - {name: c, listen: {port: 1089}, forward: {way: [{lb: ["http://c0:1"]}], routes: [{match: {port: 5}, action: direct}]}}
  - {name: jumpway-probe-x, listen: {port: 1090}}
  - {name: channel, listen: {port: 1091}, forward: {virtual: x}}
dns: {groups: [{name: x/y, servers: [192.0.2.1]}]}
capture: {mode: auto, rule: a}
`

func TestNames(t *testing.T) {
	conf := settings(t, handingRules)
	out, names, err := Config(conf, Options{Probes: &Probes{Username: "u", Password: "p"}})
	if err != nil {
		t.Fatal(err)
	}
	for entry, want := range map[string]Entry{
		"a": {Kind: KindProxy, Rule: "a"}, "tun 2": {Kind: KindProxy, Rule: "tun"}, "channel": {Kind: KindForward, Rule: "channel"},
		"rule jumpway-probe-x": {Kind: KindProxy, Rule: "jumpway-probe-x"},
		"tun":                  {Kind: KindTUN, Rule: "a"}, "tproxy": {Kind: KindTPROXY, Rule: "a"},
	} {
		if got, ok := names.Entry(entry); !ok || got != want {
			t.Errorf("Entry(%q) = %+v, %v, want %+v", entry, got, ok, want)
		}
		if back, ok := names.entryOf[want.Rule]; want.Kind != KindTUN && want.Kind != KindTPROXY && (!ok || back != entry) {
			t.Errorf("entryOf[%q] = %q, %v, want %q", want.Rule, back, ok, entry)
		}
	}
	if _, ok := names.Entry("jumpway-probe-0000"); ok {
		t.Error("a probe of another time is an entry")
	}
	var vias []api.ProbeVia
	for _, proxy := range out.Proxies {
		if entry, ok := names.Entry(proxy.Name); !ok {
			t.Errorf("no entry %q", proxy.Name)
		} else if entry.Kind == KindProbe {
			vias = append(vias, entry.Via)
			if _, ok := names.Hop(proxy.Name, wayForward, 0); ok {
				t.Error("a hop of a probe is one of the settings")
			}
		}
	}
	if want := []api.ProbeVia{{Rule: "a"}, {Rule: "tun"}, {Rule: "c"}, {Rule: "jumpway-probe-x"}, {}}; !slices.Equal(vias, want) {
		t.Errorf("the probes go through %v, want %v", vias, want)
	}

	if rule, ok := names.Way("tun 2.listen"); !ok || rule != "tun" || names.WayOf("tun") != "tun 2" || names.WayOf("channel") != "" {
		t.Errorf("the ways are %q, %q, %q", rule, names.WayOf("tun"), names.WayOf("channel"))
	}
	if group, ok := names.Resolver("x-y"); !ok || group != "x/y" || names.ResolverOf("x/y") != "x-y" {
		t.Errorf("the resolver x-y is of %q", group)
	}

	// Without the captures their names are of nothing.
	out, names, err = Config(conf, Options{WithoutCapture: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := names.Entry("tun"); ok || out.TUN.Enabled || out.TPROXY.Enabled {
		t.Error("the captures are on")
	}
}

func TestHop(t *testing.T) {
	conf := settings(t, handingRules)
	_, names, err := Config(conf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	hopsOf := func(entry, way string) []string {
		var hops []string
		for i := 0; ; i++ {
			owner, ok := names.Hop(entry, way, i)
			if !ok {
				return hops
			}
			rule, _ := conf.RuleNamed(owner.Rule)
			if owner.Way == wayListen {
				hops = append(hops, rule.Listen.Way[owner.Index].LB[0])
			} else {
				hops = append(hops, rule.Forward.Tree()[owner.Index].LB[0])
			}
		}
	}
	for _, entry := range []string{"a", "tun", "tproxy"} {
		want := strings.Fields("http://a0:1 http://a1:1 http://a2:1 http://t0:1 http://c0:1 http://t1:1 http://a3:1 http://t0:1 http://c0:1 http://t1:1 http://a4:1")
		if got := hopsOf(entry, wayForward); !slices.Equal(got, want) {
			t.Errorf("the hops of %s are %v, want %v", entry, got, want)
		}
	}
	if got := hopsOf("tun 2", wayListen); !slices.Equal(got, []string{"http://l0:1", "http://l1:1"}) {
		t.Errorf("the listen hops are %v", got)
	}
	if got := hopsOf("tun", wayListen); got != nil {
		t.Errorf("the listen hops of the capture are %v", got)
	}
}

func TestRoute(t *testing.T) {
	_, names, err := Config(settings(t, handingRules), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]struct {
		route    string
		handoffs []api.RouteHandoff
	}{
		"":        {},
		"*":       {route: "*"},
		"0":       {route: "0"},
		"0.*":     {route: "0.*"},
		"0.1":     {route: "0.1"},
		"1":       {route: "1", handoffs: []api.RouteHandoff{{Rule: "tun", Path: []int{}}}},
		"1.*":     {route: "1", handoffs: []api.RouteHandoff{{Rule: "tun", Path: []int{}}}},
		"0.0.1":   {route: "0.0", handoffs: []api.RouteHandoff{{Rule: "tun", Path: []int{1}}}},
		"0.0.0.0": {route: "0.0", handoffs: []api.RouteHandoff{{Rule: "tun", Path: []int{0}}, {Rule: "c", Path: []int{0}}}},
		"9.1":     {route: "9.1"},
	} {
		rule, route, handoffs := names.Route("tproxy", path)
		if rule != "a" || route != want.route || !reflect.DeepEqual(handoffs, want.handoffs) {
			t.Errorf("Route(%q) = %q, %q, %v, want %+v", path, rule, route, handoffs, want)
		}
	}
	if rule, _, _ := names.Route("nope", "0"); rule != "" {
		t.Errorf("the route of no entry is of %q", rule)
	}
}

func TestRoutesOfADraft(t *testing.T) {
	conf := settings(t, handingRules)
	draft := settings(t, `{rules: [{name: d, listen: {port: 1}, forward: {routes: [{match: {port: 1}, action: reject}, {routes: [{rule: e}]}]}}, {name: e, listen: {port: 2}}]}`)
	routes := draft.Rules[0].Forward.Routes
	routes[1].Routes[0].Rule = "tun"
	converted, err := Routes(conf, routes)
	if err != nil || converted[1].Routes[0].ForwardWay != "tun 2" || converted[0].Action != "reject" {
		t.Errorf("converted to %+v, %v", converted, err)
	}
	routes[1].Routes[0].Rule = "gone"
	if _, err := Routes(conf, routes); err == nil || err.Error() != `routes[1].routes[0].rule "gone" is not a rule with a way` {
		t.Errorf("a route to no rule: %v", err)
	}
}

// refusal and term make a refusal as bored does.
var refusal = boredconfig.Errorf

func term(text string) boredconfig.Term { return boredconfig.Term(text) }

func TestError(t *testing.T) {
	conf := settings(t, `
rules:
  - {name: tun, listen: {port: 1087, way: [{lb: ["http://l0:1"]}]}, forward: {routes: [{match: {geoip: china}}]}}
  - {name: b, listen: {port: 1088}, forward: {host: x, port: 1}}
nodes: [{name: hk, entries: ["http://hk:1"]}]
dns: {groups: [{name: x/y, servers: [192.0.2.1], hosts_files: [{file: ~/hosts}]}]}
lists: [{name: ads, sources: [{file: ./ads.txt}]}]
tun: {sets: {office: [10.0.0.0/8]}}
`)
	out, names, err := Config(conf, Options{ConfigDir: "/etc/jumpway", Home: "/home/me"})
	if err != nil {
		t.Fatal(err)
	}
	if err := bored.Validate(out); err == nil || !strings.HasPrefix(names.Refused(err), "rules[0].forward.routes[0].match.geoip: ") {
		t.Errorf("refused as %v", err)
	}
	for want, err := range map[string]error{
		`rules[0].forward.way[0] has an empty proxy URL`:     refusal("%s has an empty proxy URL", term("ways[tun 2].hops[0]")),
		`rules[0].listen.way[1] is`:                          refusal("%s is", term("ways[tun 2.listen].hops[1]")),
		`rules[0].listen.protocols[0].cipher is`:             refusal("%s is", term("proxies[tun 2].protocols[0].cipher")),
		`metrics 127.0.0.1:1088 is already used by rules[1]`: refusal("%s 127.0.0.1:1088 is already used by %s", term("admin.metrics.listen"), term("forwards[b]")),
		`nodes[0].entries[0] is`:                             refusal("%s is", term("servers[hk].urls[0]")),
		`dns.groups[0].hosts_files[0].download_rule is`:      refusal("%s is", term("dns.resolvers[x-y].hosts_files[0].download.forward_way")),
		`lists[0].sources[0].update_interval is`:             refusal("%s is", term("lists[ads].sources[0].download.interval")),
		`lists[0]: sources[0] update_interval is`:            refusal("%s: %w", term("lists[ads]"), refusal("sources[0] %w", refusal("%s is", term("download.interval")))),
		`tun.sets.office[0] is`:                              refusal("%s is", term("tun.sets[office].networks[0]")),
		`ip_location: unknown`:                               refusal("%s: unknown", term("geoip")),
	} {
		if got := names.Refused(err); got != want {
			t.Errorf("Refused(%q) = %q, want %q", err, got, want)
		}
	}
	for text, want := range map[string]string{
		`geoip: the download failed`:                                      `ip_location: the download failed`,
		`way "tun 2" does not exist`:                                      `way "tun" does not exist`,
		`"x" is neither one of servers`:                                   `"x" is neither one of nodes`,
		`open /etc/jumpway/ads.txt: no such file`:                         `open ./ads.txt: no such file`,
		"tun 2: listen tcp 127.0.0.1:1087: in use\nb: listen tcp: in use": "tun: listen tcp 127.0.0.1:1087: in use\nb: listen tcp: in use",
		`open /home/me/hosts: permission denied`:                          `open ~/hosts: permission denied`,
		`the download of geoip data failed`:                               `the download of geoip data failed`,
	} {
		if strings.HasPrefix(text, "open ") {
			text = filepath.FromSlash(text)
		}
		if got := names.Error(text); got != want {
			t.Errorf("Error(%q) = %q, want %q", text, got, want)
		}
	}
	if got := (&Names{}).Error("ways[a]"); got != "ways[a]" {
		t.Errorf("no names have %q", got)
	}
}

func TestPaths(t *testing.T) {
	tr := &translator{Options: Options{ConfigDir: "/etc/jumpway", Home: "/home/me"}, names: newNames(settings(t, "{}"))}
	for entry, want := range map[string]string{
		"hk":                               "hk",
		"socks5://a:1?x=%7E":               "socks5://a:1?x=%7E",
		"cmd:nc %h %p":                     "cmd:nc %h %p",
		"ssh://a:1?identity_file=/k&u=%2B": "ssh://a:1?identity_file=/k&u=%2B",
		"ssh://u:p%40@a:1?identity%5Ffile=~/a%20b&identity_file=c#x": "ssh://u:p%40@a:1?identity%5Ffile=/home/me/a+b&identity_file=/etc/jumpway/c#x",
	} {
		if got := slashed(tr.url(entry)); got != want {
			t.Errorf("url(%q) = %q, want %q", entry, got, want)
		}
	}
	// The statistics tell a hop by its URL without the password.
	redacted := "ssh://u:xxxxx@a:1?identity%5Ffile=/home/me/a+b&identity_file=/etc/jumpway/c#x"
	if runtime.GOOS == "windows" {
		redacted = "ssh://u:xxxxx@a:1?identity%5Ffile=%5Chome%5Cme%5Ca+b&identity_file=%5Cetc%5Cjumpway%5Cc#x"
	}
	if got := tr.names.URL(redacted); got != "ssh://u:xxxxx@a:1?identity%5Ffile=~/a%20b&identity_file=c#x" {
		t.Errorf("the URL of the settings is %q", got)
	}
	if got := tr.names.URL("http://a:1"); got != "http://a:1" {
		t.Errorf("a URL that did not change is %q", got)
	}
	tr.Home = ""
	if got := tr.file("~/x"); got != "~/x" {
		t.Errorf("without a home, ~/x is %q", got)
	}
}

// TestSSHHosts has the hosts of the SSH config, but for one that a node has the name of, as servers.
func TestSSHHosts(t *testing.T) {
	dir := t.TempDir()
	file, key := filepath.Join(dir, "config"), filepath.Join(dir, "key")
	if err := errors.Join(os.WriteFile(key, nil, 0o600), os.WriteFile(file, []byte("Host jump\n HostName jump.example\n User me\n IdentityFile "+key+"\nHost hk\n HostName other.example\n IdentityFile none\n"), 0o600)); err != nil {
		t.Fatal(err)
	}
	conf := settings(t, `
rules: [{name: a, listen: {port: 1087}, forward: {way: [{lb: [jump, hk]}]}}]
nodes: [{name: hk, entries: ["http://hk.example:1", jump]}]
ssh_config: {enabled: true, file: '`+file+`'}
`)
	out, _, err := Config(conf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := []boredconfig.Server{
		{Name: "hk", URLs: boredconfig.Hop{"http://hk.example:1", "jump"}},
		{Name: "jump", URLs: boredconfig.Hop{"ssh://me@jump.example:22?identity_file=" + key}},
	}
	if !reflect.DeepEqual(out.Servers, want) || out.SSHConfig.Enabled {
		t.Errorf("the servers are %+v, want %+v", out.Servers, want)
	}
	if err := bored.Validate(out); err != nil {
		t.Error(err)
	}
}

// TestTailscaleRuleOnce has a rule of the settings that is TailscaleRule stay the only one, where it is.
func TestTailscaleRuleOnce(t *testing.T) {
	conf := settings(t, `{compatibility: {tailscale: true}, tun: {rules: ["tcp->81", "pass:udp<-41641", udp]}, tproxy: {rules: ["tcp->80", "pass:udp<-41641", udp]}}`)
	out, _, err := Config(conf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(out.TPROXY.Rules, conf.TPROXY.Rules) || !slices.Equal(out.TUN.Rules, conf.TUN.Rules) {
		t.Errorf("the rules are %q and %q", out.TPROXY.Rules, out.TUN.Rules)
	}
}
