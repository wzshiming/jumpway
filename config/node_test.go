package config

import (
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"gopkg.in/yaml.v3"
)

func hop(urls ...string) bridgeconfig.Node { return bridgeconfig.Node{LB: urls} }

// A hop names nodes among its URLs; what it names goes through their URLs, each once, in place.
func TestResolveNodes(t *testing.T) {
	var conf Config
	err := yaml.Unmarshal([]byte(`
nodes:
- {name: hk, entries: ["socks5://hk.example:1080"]}
- {name: jp, entries: ["ssh://user@jp.example:22"]}
- {name: overseas, entries: [hk, jp]}
- {name: all, entries: [overseas, hk, "socks5://sg.example:1080"]}
rules:
- name: a
  listen: {port: 1087, way: [{lb: [jp]}]}
  forward:
    way: [{lb: [overseas, "http://gate.example:8080", hk]}]
    routes:
    - match: {domain: example.com}
      way: [{lb: [all]}]
`), &conf)
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(&conf); err != nil {
		t.Fatal(err)
	}
	if got, want := conf.NodeUsers(), map[string][]string{"jp": {"a"}, "overseas": {"a"}, "hk": {"a"}, "all": {"a"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("NodeUsers() = %v, want %v", got, want)
	}
	stored := conf.Rules[0].Forward.Way[0].LB[0]
	conf.ResolveNodes()
	rule := conf.Rules[0]
	for name, test := range map[string]struct{ got, want []bridgeconfig.Node }{
		"listen":  {rule.Listen.Way, []bridgeconfig.Node{hop("ssh://user@jp.example:22")}},
		"forward": {rule.Forward.Way, []bridgeconfig.Node{hop("socks5://hk.example:1080", "ssh://user@jp.example:22", "http://gate.example:8080")}},
		"route":   {rule.Forward.Routes[0].Way, []bridgeconfig.Node{hop("socks5://hk.example:1080", "ssh://user@jp.example:22", "socks5://sg.example:1080")}},
	} {
		if !reflect.DeepEqual(test.got, test.want) {
			t.Errorf("%s way = %v, want %v", name, test.got, test.want)
		}
	}
	if stored != "overseas" {
		t.Errorf("the way resolved in place of a copy: %q", stored)
	}
}

func TestValidateNodes(t *testing.T) {
	way := func(entries ...string) []Rule {
		return []Rule{{Name: "a", Listen: Listen{Port: 1087}, Forward: Forward{Way: []bridgeconfig.Node{hop(entries...)}}}}
	}
	for name, test := range map[string]struct {
		nodes []Node
		rules []Rule
		want  string
	}{
		"unknown node":  {nil, way("hk"), `rules[0].forward.way[0]: proxy URL "hk" has no scheme (e.g. socks5://host:1080) and names no node of nodes`},
		"empty name":    {[]Node{{Entries: []string{"socks5://a:1"}}}, nil, "nodes[0].name is empty"},
		"name with ':'": {[]Node{{Name: "a:b", Entries: []string{"socks5://a:1"}}}, nil, `nodes[0].name "a:b" must not contain ":", "/" or "|"`},
		"name with ' '": {[]Node{{Name: "a b", Entries: []string{"socks5://a:1"}}}, nil, `nodes[0].name "a b" must not contain whitespace`},
		"duplicate":     {[]Node{{Name: "a", Entries: []string{"socks5://a:1"}}, {Name: "a", Entries: []string{"socks5://b:1"}}}, nil, `nodes[1].name: duplicate node name "a"`},
		"no entries":    {[]Node{{Name: "a"}}, nil, "nodes[0].entries: a node has a proxy URL or names another node"},
		"bad url":       {[]Node{{Name: "a", Entries: []string{"%:x"}}}, nil, `nodes[0].entries[0]: invalid proxy URL "%:x"`},
		"unknown entry": {[]Node{{Name: "g", Entries: []string{"x"}}}, nil, `nodes[0].entries[0]: proxy URL "x" has no scheme (e.g. socks5://host:1080) and names no node of nodes`},
		"twice":         {[]Node{{Name: "a", Entries: []string{"socks5://a:1"}}, {Name: "g", Entries: []string{"a", "a"}}}, nil, `nodes[1].entries[1] "a" is listed twice`},
		"loop":          {[]Node{{Name: "g", Entries: []string{"h"}}, {Name: "h", Entries: []string{"socks5://a:1", "g"}}}, nil, "nodes[0].entries lead back round a loop of nodes: g → h → g"},
		"self":          {[]Node{{Name: "g", Entries: []string{"g"}}}, nil, "nodes[0].entries lead back round a loop of nodes: g → g"},
	} {
		conf := Config{Nodes: test.nodes, Rules: test.rules}
		err := Validate(&conf)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: Validate() = %v, want %q", name, err, test.want)
		}
	}
}

// A renamed node is named by its new name in every hop that named it; a URL that happens to read as the old name is
// left alone, and the other nodes are taken as given.
func TestNodesChangeApply(t *testing.T) {
	conf := Config{
		Nodes: []Node{{Name: "hk", Entries: []string{"socks5://hk.example:1080"}}},
		Rules: []Rule{{Name: "a", Forward: Forward{
			Way:    []bridgeconfig.Node{hop("hk", "socks5://other:1")},
			Routes: []Route{{Way: []bridgeconfig.Node{hop("hk")}}},
		}}},
	}
	NodesChange{
		Nodes:     []Node{{Name: "hongkong", Entries: []string{"socks5://hk.example:1080"}}, {Name: "g", Entries: []string{"hongkong"}}},
		SSHConfig: SSHConfig{Enabled: true},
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

// fakeHome points the SSH config at a home of the test's own.
func fakeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	previous := sshHome
	sshHome = func() (string, error) { return home, nil }
	t.Cleanup(func() { sshHome = previous })
	return home
}

func writeFile(t *testing.T, file, content string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Each Host without a pattern is a node, configured as ssh would: the first value of each keyword of the blocks that
// match it, Host * and Include among them.
func TestSSHConfigLoad(t *testing.T) {
	home := fakeHome(t)
	ssh := filepath.Join(home, ".ssh")
	writeFile(t, filepath.Join(ssh, "id_ed25519"), "key")
	writeFile(t, filepath.Join(ssh, "work_key"), "key")
	writeFile(t, filepath.Join(ssh, "config"), `
# The work servers.
Include conf.d/*

Host jump bastion
    HostName bastion.example.com
    User alice
    Port 2222
    IdentityFile ~/.ssh/work_key
    IdentityFile ~/.ssh/missing_key

Host web-*  !web-old
    User deploy

Host web-1
    HostName=10.0.0.5

Match host db
    User nobody

Host "quoted"
    User   "bob"

Host *
    User fallback
    Port 22
`)
	if err := os.MkdirAll(filepath.Join(ssh, "conf.d"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(ssh, "conf.d", "lab"), "Host lab\n  HostName lab.example\n")

	if nodes, err := (SSHConfig{}).Load(); err != nil || nodes != nil {
		t.Fatalf("disabled: Load() = %v, %v, want none", nodes, err)
	}
	nodes, err := SSHConfig{Enabled: true}.Load()
	if err != nil {
		t.Fatal(err)
	}
	defaultKey := "identity_file=" + filepath.Join(ssh, "id_ed25519")
	want := []Node{
		{Name: "lab", Entries: []string{"ssh://fallback@lab.example:22?" + defaultKey}},
		{Name: "jump", Entries: []string{"ssh://alice@bastion.example.com:2222?identity_file=" + filepath.Join(ssh, "work_key")}},
		{Name: "bastion", Entries: []string{"ssh://alice@bastion.example.com:2222?identity_file=" + filepath.Join(ssh, "work_key")}},
		{Name: "web-1", Entries: []string{"ssh://deploy@10.0.0.5:22?" + defaultKey}},
		{Name: "quoted", Entries: []string{"ssh://bob@quoted:22?" + defaultKey}},
	}
	if !reflect.DeepEqual(nodes, want) {
		t.Fatalf("Load() =\n%v\nwant\n%v", nodes, want)
	}

	// A node of nodes takes the place of the one of the same name, and the hops and other nodes name the others.
	conf := Config{
		SSHConfig: SSHConfig{Enabled: true},
		Nodes:     []Node{{Name: "lab", Entries: []string{"socks5://lab:1080"}}, {Name: "both", Entries: []string{"jump", "lab"}}},
		Rules:     []Rule{{Name: "a", Listen: Listen{Port: 1087}, Forward: Forward{Way: []bridgeconfig.Node{hop("both"), hop("web-1")}}}},
	}
	if err := Validate(&conf); err != nil {
		t.Fatal(err)
	}
	if got := len(conf.SSHNodes()); got != 4 {
		t.Errorf("SSHNodes() has %d, want 4 without lab", got)
	}
	conf.ResolveNodes()
	if got := conf.Rules[0].Forward.Way; got[0].LB[1] != "socks5://lab:1080" || got[1].LB[0] != want[3].Entries[0] {
		t.Errorf("way = %v", got)
	}

	// A file named that is not there is an error; the default one is no nodes.
	if _, err := (SSHConfig{Enabled: true, File: "nope"}).Load(); err == nil {
		t.Error("Load() of a missing file named succeeded")
	}
	if err := os.Remove(filepath.Join(ssh, "config")); err != nil {
		t.Fatal(err)
	}
	if nodes, err := (SSHConfig{Enabled: true}).Load(); err != nil || nodes != nil {
		t.Errorf("Load() without ~/.ssh/config = %v, %v, want none", nodes, err)
	}
}

// A key path reads in the URL as it is, and what would end or change it is escaped, so that the hop reads it back.
func TestSSHQueryValue(t *testing.T) {
	for _, file := range []string{"/Users/zsm/.ssh/id_rsa", `C:\Users\me\.ssh\id_ed25519`, "/home/a b/k&e#y+%=?.pem", "/home/张三/.ssh/id_rsa"} {
		parsed, err := url.Parse("ssh://h:22?identity_file=" + queryValue(file) + "&identity_file=" + queryValue(file))
		if err != nil {
			t.Fatalf("%q: %v", file, err)
		}
		if got := parsed.Query()["identity_file"]; !reflect.DeepEqual(got, []string{file, file}) {
			t.Errorf("%q reads back as %q", file, got)
		}
	}
	if got := queryValue("/Users/zsm/.ssh/id_rsa"); got != "/Users/zsm/.ssh/id_rsa" {
		t.Errorf("queryValue() = %q, want the path as it is", got)
	}
}
