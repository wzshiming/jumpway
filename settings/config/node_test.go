package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	bridgeconfig "github.com/wzshiming/bridge/config"
)

func hop(urls ...string) bridgeconfig.Node { return bridgeconfig.Node{LB: urls} }

func TestValidateNodes(t *testing.T) {
	for name, test := range map[string]struct {
		nodes []Node
		want  string
	}{
		"empty name":    {[]Node{{Entries: []string{"socks5://a:1"}}}, "nodes[0].name is empty"},
		"name with ':'": {[]Node{{Name: "a:b", Entries: []string{"socks5://a:1"}}}, `nodes[0].name "a:b" must not contain ":", "/" or "|"`},
		"name with ' '": {[]Node{{Name: "a b", Entries: []string{"socks5://a:1"}}}, `nodes[0].name "a b" must not contain whitespace`},
		"duplicate":     {[]Node{{Name: "a", Entries: []string{"socks5://a:1"}}, {Name: "a", Entries: []string{"socks5://b:1"}}}, `nodes[1].name: duplicate node name "a"`},
		"no entries":    {[]Node{{Name: "a"}}, "nodes[0].entries: a node has a proxy URL or names another node"},
		"twice":         {[]Node{{Name: "a", Entries: []string{"socks5://a:1"}}, {Name: "g", Entries: []string{"a", "a"}}}, `nodes[1].entries[1] "a" is listed twice`},
	} {
		conf := Config{Nodes: test.nodes}
		err := Validate(&conf)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: Validate() = %v, want %q", name, err, test.want)
		}
	}
}

// A node of nodes takes the place of the host of the SSH config of the same name, and the hops and other nodes name the
// others, in the order of the file.
func TestSSHNodes(t *testing.T) {
	file := filepath.Join(t.TempDir(), "ssh_config")
	if err := os.WriteFile(file, []byte("Host web lab jump\n  HostName %h.example\n  User alice\n  IdentityFile none\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	conf := Config{
		SSHConfig: SSHConfig{Enabled: true, File: file},
		Nodes:     []Node{{Name: "lab", Entries: []string{"socks5://lab:1080"}}, {Name: "both", Entries: []string{"jump", "lab"}}},
		Rules:     []Rule{{Name: "a", Listen: Listen{Port: 1087}, Forward: Forward{Way: []bridgeconfig.Node{hop("both"), hop("web")}}}},
	}
	if err := Validate(&conf); err != nil {
		t.Fatal(err)
	}
	want := []Node{{Name: "web", Entries: []string{"ssh://alice@web.example:22"}}, {Name: "jump", Entries: []string{"ssh://alice@jump.example:22"}}}
	if got := conf.SSHNodes(); !reflect.DeepEqual(got, want) {
		t.Errorf("SSHNodes() = %v, want %v", got, want)
	}

	conf.SSHConfig.File += ".missing"
	if err := Validate(&conf); err == nil || !strings.Contains(err.Error(), "ssh_config: ") {
		t.Errorf("Validate() with a file that is not there = %v", err)
	}
	conf.SSHConfig.Enabled = false
	if err := conf.LoadSSHNodes(); err != nil || len(conf.SSHNodes()) != 0 {
		t.Errorf("while it is off, SSHNodes() = %v, %v", conf.SSHNodes(), err)
	}
}
