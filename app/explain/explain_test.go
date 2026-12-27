package explain

import (
	"encoding/json"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"testing"

	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/settings/config"
	"github.com/wzshiming/netflow/netset"
	"github.com/wzshiming/netflow/rule"
	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tun"
)

func TestExplainTUNShowsTheRoutesOfTheRulesAndWhatJumpWayDecides(test *testing.T) {
	got, err := explainTUN(&boredconfig.Config{TUN: boredconfig.TUN{Addresses: []string{"198.18.0.1/30"}, Rules: []string{"pass->@no_proxy", "reject:quic", "tcp", "udp"}}, NoProxy: boredconfig.NoProxy{List: []string{"11.0.0.0/8"}}}, "")
	if err != nil {
		test.Fatal(err)
	}
	routes := tun.DefaultRoutes([]netip.Prefix{netip.MustParsePrefix("198.18.0.1/30")}).Difference(netset.PrefixesOf(netip.MustParsePrefix("11.0.0.0/8")))
	var want []string
	for _, route := range routes.Prefixes() {
		want = append(want, route.String())
	}
	// The pass rule before the first capture is the routes' to decide; JumpWay decides the rest.
	if !slices.Equal(got.Routes, want) {
		test.Fatalf("explainTUN routes %v, want %v", got.Routes, want)
	}
	// The pass rule before the first capture is the routes' to decide; JumpWay decides the rest, sniffing for QUIC.
	wantProcess := api.ProcessRules{Rules: []api.ProcessRule{
		{Rule: "reject:quic", Action: "reject", Network: "udp", Protocol: "quic", Destinations: []string{}, Sources: []string{}, Sniffs: true},
		{Rule: "tcp", Action: "capture", Network: "tcp", Destinations: []string{}, Sources: []string{}},
		{Rule: "udp", Action: "capture", Network: "udp", Destinations: []string{}, Sources: []string{}},
	}, Sets: []api.ProcessSet{}}
	if !reflect.DeepEqual(got.Process, wantProcess) {
		test.Fatalf("explainTUN process %+v, want %+v", got.Process, wantProcess)
	}
	// Each rule tells what it matches, and the sets it names are listed with their networks, @reserved's included.
	got, err = explainTUN(&boredconfig.Config{TUN: boredconfig.TUN{Rules: []string{"udp->53", "office=tcp->@office,*.example.com<-10.1.0.0/16", "pass->@reserved,@no_proxy,@local", "reject:tls->ads.example", "tcp"}, Sets: []boredconfig.NetworkSet{{Name: "office", Networks: []string{"10.8.0.0/16", "192.0.2.10"}}}}, NoProxy: boredconfig.NoProxy{List: []string{"203.0.113.0/24"}}}, "")
	if err != nil {
		test.Fatal(err)
	}
	office := got.Process.Rules[1]
	if office.Action != "capture" || office.Name != "office" || office.Network != "tcp" || !office.Sniffs ||
		!slices.Equal(office.Destinations, []string{"example.com", "@office"}) && !slices.Equal(office.Destinations, []string{"*.example.com", "@office"}) ||
		!slices.Equal(office.Sources, []string{"10.1.0.0/16"}) {
		test.Errorf("office rule = %+v", office)
	}
	if pass := got.Process.Rules[2]; pass.Action != "pass" || !slices.Equal(pass.Destinations, []string{"@reserved", "@no_proxy", "@local"}) {
		test.Errorf("pass rule = %+v", pass)
	}
	var names []string
	for _, set := range got.Process.Sets {
		names = append(names, set.Name)
	}
	if !slices.Equal(names, []string{"office", "reserved", "no_proxy"}) || !slices.Equal(got.Process.Sets[0].Networks, []string{"10.8.0.0/16", "192.0.2.10/32"}) ||
		len(got.Process.Sets[1].Networks) != len(rule.ReservedPrefixes()) || !slices.Equal(got.Process.Sets[2].Networks, []string{"203.0.113.0/24"}) {
		test.Errorf("sets = %+v", got.Process.Sets)
	}
	if _, err := explainTUN(&boredconfig.Config{TUN: boredconfig.TUN{Rules: []string{"pass->10.0.0.0/8"}}}, ""); err == nil {
		test.Fatal("explainTUN of rules that capture nothing succeeded, want the error Serve would give")
	}
}

func TestExplainTPROXYShowsWhatEveryBackendInstalls(test *testing.T) {
	for _, backend := range tproxy.AllBackends() {
		got, err := explainTPROXY(&boredconfig.Config{TPROXY: boredconfig.TPROXY{Backend: backend}, NoProxy: boredconfig.NoProxy{List: []string{"203.0.113.0/24"}}}, "")
		if err != nil {
			test.Fatalf("%s: %v", backend, err)
		}
		if got.Backend != backend || len(got.Families) != 2 || got.Families[0].Family != "IPv4" || len(got.Families[0].System) == 0 || len(got.Sockets) == 0 {
			test.Fatalf("%s: explainTPROXY = %+v, want both families with what the backend installs", backend, got)
		}
		text := ""
		for _, part := range got.Families[0].System {
			text += part.Text
		}
		// The wide reserved blocks are the packet filter's; no_proxy's /24 is too narrow for it, JumpWay lets it through.
		// WinDivert writes a network as the range of its addresses.
		if !strings.Contains(text, "10.0.0.0") || strings.Contains(text, "203.0.113.0") {
			test.Errorf("%s: the IPv4 system rules want 10.0.0.0/8 and not no_proxy:\n%s", backend, text)
		}
		if pass := got.Rules[2]; pass.Action != "pass" || !slices.Contains(pass.Narrow, "203.0.113.0/24") {
			test.Errorf("%s: the pass rule %+v, want no_proxy among its narrow destinations", backend, pass)
		}
	}
}

// TestExplainTPROXYWithNoSetsSendsAnEmptyList checks that rules naming no set give sets as an empty list, not null, which
// the web UI iterates.
func TestExplainTPROXYWithNoSetsSendsAnEmptyList(test *testing.T) {
	got, err := explainTPROXY(&boredconfig.Config{TPROXY: boredconfig.TPROXY{Backend: boredconfig.BackendPF, Rules: []string{"udp->53", "tcp", "udp"}}}, "")
	if err != nil {
		test.Fatal(err)
	}
	data, err := json.Marshal(got)
	if err != nil {
		test.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		test.Fatal(err)
	}
	if sets := string(fields["sets"]); sets != "[]" {
		test.Errorf("sets = %s, want []", sets)
	}
}

// TestExplainTPROXYTellsBothFamiliesOnce checks that the explanation tells what the two families share once: the sockets, the
// rules the packet filter installs, those a rule does alike for TCP and UDP in one row, the sets with their networks split by
// family, the narrow destinations JumpWay lets through, the process rules once when they are the same, and the parts of the commands every family runs alike.
func TestExplainTPROXYTellsBothFamiliesOnce(test *testing.T) {
	got, err := explainTPROXY(&boredconfig.Config{TPROXY: boredconfig.TPROXY{Backend: boredconfig.BackendPF, Rules: []string{"udp->53", "pass->@reserved,@no_proxy,@local", "tcp->@office", "tcp", "udp"}, Sets: []boredconfig.NetworkSet{{Name: "office", Networks: []string{"93.184.216.34"}}}}, NoProxy: boredconfig.NoProxy{List: []string{"203.0.113.0/24"}}}, "")
	if err != nil {
		test.Fatal(err)
	}
	both := []string{"IPv4", "IPv6"}
	if want := []api.TPROXYSocket{{Network: "tcp", Port: 65001, Families: both}, {Network: "udp", Port: 65002, Families: both}, {Network: "udp", Target: 53, Port: 65003, Families: both}}; !reflect.DeepEqual(got.Sockets, want) {
		test.Errorf("sockets = %+v, want %+v", got.Sockets, want)
	}
	type row struct {
		rule, networks, action string
		port                   int
		families               string
	}
	var rows []row
	for _, r := range got.Rules {
		rows = append(rows, row{r.Rule.Rule, strings.Join(r.Networks, ","), r.Action, r.Port, strings.Join(r.Families, ",")})
	}
	want := []row{
		{"udp->53", "udp", "capture", 65003, "IPv4,IPv6"},
		{"pass->@reserved,@no_proxy,@local", "tcp,udp", "pass", 0, "IPv4,IPv6"},
		{"tcp->@office", "tcp", "capture", 65001, "IPv4"},
		{"tcp", "tcp", "capture", 65001, "IPv4,IPv6"},
		{"udp", "udp", "capture", 65002, "IPv4,IPv6"},
	}
	if !reflect.DeepEqual(rows, want) {
		test.Errorf("rules =\n%v\nwant\n%v", rows, want)
	}
	if len(got.Sets) != 3 || got.Sets[0].Name != "reserved" || len(got.Sets[0].IPv4) == 0 || len(got.Sets[0].IPv6) == 0 ||
		!reflect.DeepEqual(got.Sets[1], api.TPROXYSet{Name: "no_proxy", IPv4: []string{"203.0.113.0/24"}, IPv6: []string{}}) ||
		!reflect.DeepEqual(got.Sets[2], api.TPROXYSet{Name: "office", IPv4: []string{"93.184.216.34/32"}, IPv6: []string{}}) {
		test.Errorf("sets = %+v, want reserved, no_proxy and office split by family", got.Sets)
	}
	// JumpWay lets the narrow destinations of the pass rule through, so it decides from that rule on; the rule of the
	// office is IPv4's alone, so each family has rules of its own.
	if len(got.Process) != 2 || !reflect.DeepEqual(got.Process[0].Families, []string{"IPv4"}) || len(got.Process[0].Rules.Rules) != 5 || len(got.Process[1].Rules.Rules) != 4 {
		test.Errorf("process = %+v, want one entry for each family", got.Process)
	}
	if narrow := got.Rules[1].Narrow; !slices.Contains(narrow, "203.0.113.0/24") || !slices.Contains(narrow, "192.0.2.0/24") || slices.Contains(narrow, "10.0.0.0/8") {
		test.Errorf("the narrow destinations of the pass rule are %v, want no_proxy and the narrow reserved blocks", narrow)
	}
	same, err := explainTPROXY(&boredconfig.Config{TPROXY: boredconfig.TPROXY{Backend: boredconfig.BackendPF, Rules: []string{"pass->10.0.0.0/8", "tcp"}}}, "")
	if err != nil {
		test.Fatal(err)
	}
	if len(same.Process) != 1 || !reflect.DeepEqual(same.Process[0].Families, both) {
		test.Errorf("process = %+v, want one entry for both families", same.Process)
	}
	if len(got.Families) != 2 || !got.Families[0].System[0].Shared || !got.Families[1].System[0].Shared || got.Families[0].System[1].Shared {
		test.Errorf("families = %+v, want the pf anchors shared and the rest of each family its own", got.Families)
	}
}

// TestExplainTPROXYRejectsDisabledFamilyInThePacketFilter has the packet filter itself reject the public addresses of
// a family ip disables, with the defaults of tproxy and auto: the reject is not handed to JumpWay, as one of a whole
// family after the narrow reserved blocks the rules let through would be.
func TestExplainTPROXYRejectsDisabledFamilyInThePacketFilter(t *testing.T) {
	for _, test := range []struct {
		ip     config.IP
		set    string
		family string
	}{
		{config.IP{DisableIPv6: true}, config.PublicIPv6Set, "IPv6"},
		{config.IP{DisableIPv4: true}, config.PublicIPv4Set, "IPv4"},
	} {
		for _, mode := range []string{config.CaptureTPROXY, config.CaptureAuto} {
			settings := boredconfig.TPROXY{Rules: config.TPROXYDefaultRules(mode, test.ip, nil), Sets: publicSets()}
			e, err := explainTPROXY(&boredconfig.Config{TUN: boredconfig.TUN{Enabled: true}, TPROXY: settings, NoProxy: boredconfig.NoProxy{List: []string{"192.0.2.7", "2001:db8::7"}}}, "")
			if err != nil {
				t.Fatalf("%s %+v: %v", mode, test.ip, err)
			}
			found := false
			for _, r := range e.Rules {
				if r.Rule.Rule != "reject->@"+test.set {
					continue
				}
				found = true
				if r.Action != "reject" || !slices.Contains(r.Families, test.family) {
					t.Errorf("%s %+v: the packet filter installs %+v, want a reject of %s", mode, test.ip, r, test.family)
				}
			}
			if !found {
				t.Errorf("%s %+v: no rule reject->@%s among %+v", mode, test.ip, test.set, e.Rules)
			}
		}
	}
}

// publicSets are the public networks of each family, as the translation defines them.
func publicSets() []boredconfig.NetworkSet {
	var sets []boredconfig.NetworkSet
	for name, networks := range config.PublicSets() {
		sets = append(sets, boredconfig.NetworkSet{Name: name, Networks: prefixTexts(networks)})
	}
	return sets
}
