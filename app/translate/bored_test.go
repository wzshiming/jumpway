package translate

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/bored"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/settings/config"
)

// TestNamesOfBored compares what Names tells of the hops, the routes and the entries with what a runtime does of the
// configuration.
func TestNamesOfBored(t *testing.T) {
	var ports []int
	for range 3 {
		target, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer target.Close()
		go func() {
			for {
				conn, err := target.Accept()
				if err != nil {
					return
				}
				conn.Close()
			}
		}()
		ports = append(ports, target.Addr().(*net.TCPAddr).Port)
	}
	conf := settings(t, fmt.Sprintf(`
rules:
  - name: a
    listen: {port: 0}
    forward:
      way: [{lb: ["http://a0.test:1"]}, {lb: ["http://a1.test:1", "ssh://u:p@a1.test:2?identity_file=key"]}]
      routes:
        - {match: {port: %d}, action: reject}
        - match: {port: 1}
          way: [{lb: ["http://a2.test:1"]}]
          routes: [{match: {port: 2}, rule: tproxy}, {way: [{lb: ["http://a3.test:1"]}, {lb: ["http://a4.test:1"]}]}]
        - {match: {port: [%d, %d]}, rule: tproxy}
        - {way: [{lb: ["http://a5.test:1"]}]}
  - name: tproxy
    listen: {port: 0}
    forward:
      routes:
        - {match: {port: %d}, action: direct}
        - {match: {port: 9}, way: [{lb: ["http://t0.test:1"]}], routes: [{rule: c}]}
        - {match: {port: 10}, way: [{lb: ["http://t1.test:1"]}]}
  - {name: c, listen: {port: 0}, forward: {way: [{lb: ["http://c0.test:1"]}]}}
  - {name: far, listen: {port: 80, way: [{lb: ["http://127.0.0.1:1"]}, {lb: ["http://127.0.0.1:2"]}]}, forward: {host: x.test, port: 1, way: [{lb: ["http://f0.test:1"]}]}}
`, ports[0], ports[1], ports[2], ports[1]))
	dir := t.TempDir()
	apiAt, metricsAt := freeAddresses(t)
	out, names, err := Config(conf, Options{
		ConfigDir: dir, API: apiAt, Metrics: metricsAt, Probes: &Probes{Username: "u", Password: "p"},
	})
	if err != nil {
		t.Fatal(err)
	}
	text, err := Marshal(out, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), text, 0o600); err != nil {
		t.Fatal(err)
	}
	runtime, err := bored.Start(bored.Options{Dir: dir, Log: slog.DiscardHandler})
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Stop()

	var status struct {
		Rules []struct{ Name, Address string }
	}
	addresses := map[Entry]string{}
	for range 100 {
		ask(t, "GET", "http://"+string(out.Admin.API.Listen)+"/apis/status", nil, &status)
		for _, entry := range status.Rules {
			of, ok := names.Entry(entry.Name)
			if !ok {
				t.Fatalf("the entry %q is of nothing", entry.Name)
			}
			addresses[of] = entry.Address
		}
		if addresses[Entry{Rule: "a"}] != "" && addresses[Entry{Kind: KindProbe}] != "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(status.Rules) != 4+3+1 {
		t.Fatalf("the entries are %v", status.Rules)
	}

	for _, port := range ports {
		conn, err := net.Dial("tcp", addresses[Entry{Rule: "a"}])
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(conn, "CONNECT 127.0.0.1:%d HTTP/1.1\r\nHost: x\r\n\r\n", port)
		if _, err := bufio.NewReader(conn).ReadString('\n'); err != nil {
			t.Fatal(err)
		}
		conn.Close()
	}

	response, err := http.Get("http://" + string(out.Admin.Metrics.Listen) + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	metrics, _ := io.ReadAll(response.Body)

	// Each hop of the settings once by every way that leads to it.
	seen := map[string]int{}
	for _, m := range regexp.MustCompile(`(?m)^bored_hop_info\{hop="(\d+)",parent="[^"]*",rule="([^"]*)",url="([^"]*)",way="([^"]*)"\} 1$`).FindAllStringSubmatch(string(metrics), -1) {
		if entry, _ := names.Entry(m[2]); entry.Kind == KindProbe {
			continue
		}
		index, _ := strconv.Atoi(m[1])
		owner, ok := names.Hop(m[2], m[4], index)
		rule, _ := conf.RuleNamed(owner.Rule)
		var hops []config.TreeHop
		if hops = rule.Forward.Tree(); owner.Way == wayListen {
			hops = config.Forward{Way: rule.Listen.Way}.Tree()
		}
		if !ok || !slices.Contains(hops[owner.Index].LB, strings.Replace(names.URL(m[3]), "xxxxx", "p", 1)) {
			t.Errorf("the hop %v is %+v, %v, of %+v", m[1:], owner, ok, hops)
		}
		seen[fmt.Sprint(m[2], " ", m[4])]++
	}
	// Of a, 7 URLs of its own, and twice the 3 of tproxy, of which one is that of c.
	if want := map[string]int{"a forward": 7 + 2*3, "tproxy 2 forward": 3, "c forward": 1, "far listen": 2, "far forward": 1}; !reflect.DeepEqual(seen, want) {
		t.Errorf("the hops are %v, want %v\n%s", seen, want, metrics)
	}

	type route struct{ rule, route, handoffs string }
	var routes []route
	for _, m := range regexp.MustCompile(`(?m)^bored_route_dials_total\{route="([^"]*)",rule="([^"]*)"\} [1-9]`).FindAllStringSubmatch(string(metrics), -1) {
		rule, path, handoffs := names.Route(m[2], m[1])
		routes = append(routes, route{rule, path, fmt.Sprint(m[1], " ", handoffs)})
	}
	if want := []route{{"a", "0", "0 []"}, {"a", "2", "2 [{tproxy []}]"}, {"a", "2", "2.* [{tproxy []}]"}, {"a", "2", "2.0 [{tproxy [0]}]"}}; !reflect.DeepEqual(routes, want) {
		t.Errorf("the routes are %v, want %v", routes, want)
	}

	// Of routes not saved.
	draft := []config.Route{{Match: config.Match{Kinds: map[string]config.Values{"port": {"7"}}}}, {Rule: "tproxy"}}
	converted, err := Routes(conf, draft)
	if err != nil {
		t.Fatal(err)
	}
	var trace struct{ Path []int }
	ask(t, "POST", "http://"+string(out.Admin.API.Listen)+"/apis/routes/trace", map[string]any{"routes": converted, "address": "192.0.2.1:10"}, &trace)
	own, handoffs := names.Handoffs(draft, trace.Path)
	if want := []api.RouteHandoff{{Rule: "tproxy", Path: []int{2}}}; !slices.Equal(own, []int{1}) || !reflect.DeepEqual(handoffs, want) {
		t.Errorf("the trace %v is %v, %v", trace.Path, own, handoffs)
	}
}

// freeAddresses are two loopback addresses nothing listens at. Both are taken before either is given up, as the system may
// give a port that was closed again to the next who asks.
func freeAddresses(t *testing.T) (one, other string) {
	t.Helper()
	var addresses [2]string
	for i := range addresses {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		addresses[i] = listener.Addr().String()
	}
	return addresses[0], addresses[1]
}

// ask decodes into answer what url answers to body.
func ask(t *testing.T, method, url string, body, answer any) {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request, _ := http.NewRequest(method, url, bytes.NewReader(data))
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	text, _ := io.ReadAll(response.Body)
	if err := json.Unmarshal(text, answer); err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("%s answers %s: %s", url, response.Status, text)
	}
}
