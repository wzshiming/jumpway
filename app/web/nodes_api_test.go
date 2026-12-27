package web

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/wzshiming/jumpway/app/web/services/configs"
	"github.com/wzshiming/jumpway/settings/config"
)

// The nodes are read and replaced as a whole, with the rules that name each; a renamed node is followed by the hops
// that name it, and one a hop still names cannot be left out.
func TestNodes(t *testing.T) {
	handler, fake, _, _ := setupConfigAPI(t)
	getNodes := func() configs.Nodes {
		t.Helper()
		response := requestAPI(t, handler, http.MethodGet, "/apis/configs/nodes", "", http.StatusOK)
		var nodes configs.Nodes
		if err := json.Unmarshal(response.Body.Bytes(), &nodes); err != nil {
			t.Fatal(err)
		}
		return nodes
	}
	if nodes := getNodes(); nodes.Nodes == nil || len(nodes.Nodes) != 0 || nodes.SSHNodes == nil || nodes.SSHConfig.Enabled {
		t.Fatalf("nodes of a config without any = %#v", nodes)
	}

	requestAPI(t, handler, http.MethodPut, "/apis/configs/nodes", `{"nodes": [
		{"name": "hk", "entries": ["socks5://hk.example:1080"]},
		{"name": "jp", "entries": ["socks5://jp.example:1080"]},
		{"name": "overseas", "entries": ["hk", "jp"]}
	]}`, http.StatusOK)
	rule := listRulesAPI(t, handler)[0]
	rule.Forward.Way[0].LB = []string{"overseas"}
	body, _ := json.Marshal(rule)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/rules/a", string(body), http.StatusOK)
	if fake.reloads != 2 {
		t.Fatalf("reloads = %d, want 2", fake.reloads)
	}
	nodes := getNodes()
	want := []config.Node{{Name: "hk", Entries: []string{"socks5://hk.example:1080"}}, {Name: "jp", Entries: []string{"socks5://jp.example:1080"}}, {Name: "overseas", Entries: []string{"hk", "jp"}}}
	if !reflect.DeepEqual(nodes.Nodes, want) || !reflect.DeepEqual(nodes.Users, map[string][]string{"overseas": {"a"}}) {
		t.Fatalf("nodes = %#v", nodes)
	}

	// Renamed, the group is named by its new name in the rule.
	requestAPI(t, handler, http.MethodPut, "/apis/configs/nodes", `{"nodes": [
		{"name": "hk", "entries": ["socks5://hk.example:1080"]},
		{"name": "jp", "entries": ["socks5://jp.example:1080"]},
		{"name": "abroad", "entries": ["hk", "jp"]}
	], "renamed": {"overseas": "abroad"}}`, http.StatusOK)
	if got := listRulesAPI(t, handler)[0].Forward.Way[0].LB; !reflect.DeepEqual(got, []string{"abroad"}) {
		t.Fatalf("way = %v, want the group by its new name", got)
	}

	// Left out while the rule names it, it is refused.
	response := requestAPI(t, handler, http.MethodPut, "/apis/configs/nodes", `{"nodes": []}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `rules[0].forward.way[0]: "abroad" is neither a proxy URL`) {
		t.Fatalf("body = %q", response.Body.String())
	}
	response = requestAPI(t, handler, http.MethodPut, "/apis/configs/nodes", `{"nodes": [{"name": "x"}]}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), "nodes[0].entries: a node has a proxy URL or names another node") {
		t.Fatalf("body = %q", response.Body.String())
	}
	if fake.reloads != 3 {
		t.Fatalf("reloads = %d, want 3: a refused write reloaded", fake.reloads)
	}
}
