package settings

import (
	"reflect"
	"slices"
	"testing"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/settings/config"
)

func dnsOf(groups ...config.DNSGroup) config.DNS { return config.DNS{Groups: groups} }

func hop(urls ...string) bridgeconfig.Node { return bridgeconfig.Node{LB: urls} }

// Renaming a rule renames it as the download rule of the defaults too.
func TestRenameRuleReferencesOfTheDefaultDownloadRule(t *testing.T) {
	conf := &Settings{Config: config.Config{Defaults: config.Defaults{DownloadRule: "old"}}}
	conf.RenameRuleReferences("other", "new")
	if conf.Defaults.DownloadRule != "old" {
		t.Fatalf("defaults.download_rule = %q after renaming another rule, want old", conf.Defaults.DownloadRule)
	}
	conf.RenameRuleReferences("old", "new")
	if conf.Defaults.DownloadRule != "new" {
		t.Fatalf("defaults.download_rule = %q, want new", conf.Defaults.DownloadRule)
	}
}

func TestRenameRuleReferencesOfDNSGroups(t *testing.T) {
	conf := &Settings{Config: config.Config{DNS: dnsOf(config.DNSGroup{Name: "a", Rule: "old", HostsFiles: []config.HostsFile{{URL: "https://example.com/a", DownloadRule: "old"}}}, config.DNSGroup{Name: "b", Rule: "other"}, config.DNSGroup{Name: "c"})}}
	conf.RenameRuleReferences("old", "new")
	got := []string{conf.DNS.Groups[0].Rule, conf.DNS.Groups[1].Rule, conf.DNS.Groups[2].Rule, conf.DNS.Groups[0].HostsFiles[0].DownloadRule}
	if want := []string{"new", "other", "", "new"}; !slices.Equal(got, want) {
		t.Fatalf("rules of the DNS = %q, want %q", got, want)
	}
}

// TestDNSChangeApply has what names a group a change renames follow it, two that swap names among them.
func TestDNSChangeApply(t *testing.T) {
	conf := &Settings{
		Config: config.Config{Rules: []config.Rule{{Name: "1", Forward: config.Forward{DNS: "a"}}, {Name: "2", Forward: config.Forward{DNS: "b"}}, {Name: "3", Forward: config.Forward{DNS: "c"}}, {Name: "4"}}, TUN: config.TUN{DNS: "a"},
			DNS: config.DNS{Groups: []config.DNSGroup{{Name: "a"}, {Name: "b"}, {Name: "c"}}}},
	}
	dns := config.DNS{Groups: []config.DNSGroup{{Name: "b", Default: true}, {Name: "a"}, {Name: "c"}}}
	DNSChange{DNS: dns, Renamed: map[string]string{"a": "b", "b": "a", "": "x", "gone": "c"}}.Apply(conf)
	var got []string
	for _, rule := range conf.Rules {
		got = append(got, rule.Forward.DNS)
	}
	if want := []string{"b", "a", "c", ""}; !slices.Equal(got, want) {
		t.Fatalf("forward.dns of the rules = %q, want %q", got, want)
	}
	if conf.TUN.DNS != "b" || conf.TPROXY.DNS != "" {
		t.Fatalf("tun.dns %q and tproxy.dns %q, want b, as a was renamed, and none", conf.TUN.DNS, conf.TPROXY.DNS)
	}
	if !reflect.DeepEqual(conf.DNS, dns) {
		t.Fatalf("dns = %+v, want %+v", conf.DNS, dns)
	}
}

func TestRenameRuleReferencesOfLists(t *testing.T) {
	conf := &Settings{Config: config.Config{
		Lists: []config.List{
			{Name: "a", Sources: []config.ListSource{{URL: "https://example.com/a", DownloadRule: "old"}, {URL: "https://example.com/c", DownloadRule: "old"}}},
			{Name: "b", Sources: []config.ListSource{{URL: "https://example.com/b", DownloadRule: "other"}}},
		},
	}}
	conf.RenameRuleReferences("old", "new")
	a, b := conf.Lists[0].Sources, conf.Lists[1].Sources
	if got := []string{a[0].DownloadRule, a[1].DownloadRule, b[0].DownloadRule}; !slices.Equal(got, []string{"new", "new", "other"}) {
		t.Fatalf("download rules of the lists = %q, want the one of old renamed", got)
	}
}

// Renaming a rule renames it in the routes that hand connections to it, those after their ways too.
func TestRenameRuleReferencesOfRoutes(t *testing.T) {
	conf := &Settings{Config: config.Config{Rules: []config.Rule{{Name: "auto", Forward: config.Forward{Routes: []config.Route{{Rule: "old"}, {Routes: []config.Route{{Rule: "old"}, {Rule: "other"}}}}}}}}}
	conf.RenameRuleReferences("old", "new")
	routes := conf.Rules[0].Forward.Routes
	if got := []string{routes[0].Rule, routes[1].Routes[0].Rule, routes[1].Routes[1].Rule}; !slices.Equal(got, []string{"new", "new", "other"}) {
		t.Fatalf("rules of the routes = %q, want those of old renamed", got)
	}
}

// A renamed node is named by its new name in every hop that named it; a URL that happens to read as the old name is
// left alone, and the other nodes are taken as given.
func TestNodesChangeApply(t *testing.T) {
	conf := Settings{
		Config: config.Config{Nodes: []config.Node{{Name: "hk", Entries: []string{"socks5://hk.example:1080"}}}, Rules: []config.Rule{{Name: "a", Forward: config.Forward{
			Way:    []bridgeconfig.Node{hop("hk", "socks5://other:1")},
			Routes: []config.Route{{Way: []bridgeconfig.Node{hop("hk")}}},
		}}}},
	}
	NodesChange{
		Nodes:     []config.Node{{Name: "hongkong", Entries: []string{"socks5://hk.example:1080"}}, {Name: "g", Entries: []string{"hongkong"}}},
		SSHConfig: config.SSHConfig{Enabled: true},
		Renamed:   map[string]string{"hk": "hongkong"},
	}.Apply(&conf)
	if got := conf.Rules[0].Forward.Way[0].LB; !reflect.DeepEqual(got, []string{"hongkong", "socks5://other:1"}) {
		t.Errorf("way = %v", got)
	}
	if got := conf.Rules[0].Forward.Routes[0].Way[0].LB; !reflect.DeepEqual(got, []string{"hongkong"}) {
		t.Errorf("route way = %v", got)
	}
	if len(conf.Nodes) != 2 || !conf.SSHConfig.Enabled {
		t.Errorf("nodes = %v, ssh_config = %v", conf.Nodes, conf.SSHConfig)
	}
	NodesChange{}.Apply(&conf)
	if conf.Nodes != nil {
		t.Errorf("nodes = %v, want none", conf.Nodes)
	}
}

// The rules that name a node, through their ways or those of their routes, are told once each.
func TestNodeUsers(t *testing.T) {
	conf := &Settings{Config: config.Config{
		Nodes: []config.Node{{Name: "hk", Entries: []string{"socks5://hk.example:1080"}}, {Name: "all", Entries: []string{"hk"}}},
		Rules: []config.Rule{
			{Name: "a", Listen: config.Listen{Way: []bridgeconfig.Node{hop("hk")}}, Forward: config.Forward{
				Way:    []bridgeconfig.Node{hop("hk", "http://gate.example:8080")},
				Routes: []config.Route{{Way: []bridgeconfig.Node{hop("all")}}},
			}},
			{Name: "b", Forward: config.Forward{Way: []bridgeconfig.Node{hop("all")}}},
		},
	}}
	if got, want := conf.NodeUsers(), map[string][]string{"hk": {"a"}, "all": {"a", "b"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("NodeUsers() = %v, want %v", got, want)
	}
}
