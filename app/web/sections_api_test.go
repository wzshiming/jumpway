package web

import (
	"cmp"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wzshiming/bored/client"

	"github.com/wzshiming/jumpway/app/captureshare"
	"github.com/wzshiming/jumpway/app/web/services/configs"
	"github.com/wzshiming/jumpway/settings"
	"github.com/wzshiming/jumpway/settings/config"
)

func TestWebUI(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/web-ui", "", http.StatusOK)
	var address config.Address
	if err := json.Unmarshal(response.Body.Bytes(), &address); err != nil {
		t.Fatal(err)
	}
	if address.Host != "127.0.0.1" || address.Port != 1088 {
		t.Fatalf("web_ui = %#v, want the default web UI address", address)
	}
	response = requestAPI(t, handler, http.MethodPut, "/apis/configs/web-ui", `{"host":"127.0.0.1","port":70000}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), "web_ui.port") {
		t.Fatalf("body = %q, want invalid web_ui.port error", response.Body.String())
	}
	if fake.reloads != 0 {
		t.Fatalf("reloads = %d, want 0", fake.reloads)
	}
	assertConfigYAML(t, store, testConfigYAML)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/web-ui", `{"host":"localhost","port":1098}`, http.StatusOK)
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if conf.WebUI.Host != "localhost" || conf.WebUI.Port != 1098 || len(conf.Rules) != 1 || conf.Rules[0].Name != "a" || conf.Rules[0].Listen.Port != 1087 {
		t.Fatalf("saved config = %#v, want updated web UI address and unchanged rule", conf)
	}
	response = requestAPI(t, handler, http.MethodGet, "/apis/configs/web-ui", "", http.StatusOK)
	if err := json.Unmarshal(response.Body.Bytes(), &address); err != nil {
		t.Fatal(err)
	}
	if address != conf.WebUI {
		t.Fatalf("web_ui = %#v, want saved %#v", address, conf.WebUI)
	}
}

func TestNoProxy(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	const seeded = testConfigYAML + `no_proxy:
  list: [old.example]
  from_env: [NO_PROXY]
  from_file: [./no_proxy.txt]
`
	if err := store.SaveRaw([]byte(seeded)); err != nil {
		t.Fatal(err)
	}
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/no-proxy", "", http.StatusOK)
	var noProxy config.NoProxy
	if err := json.Unmarshal(response.Body.Bytes(), &noProxy); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(noProxy.List, []string{"old.example"}) || !slices.Equal(noProxy.FromEnv, []string{"NO_PROXY"}) || !slices.Equal(noProxy.FromFile, []string{"./no_proxy.txt"}) {
		t.Fatalf("no-proxy = %#v, want seeded bypass lists", noProxy)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/no-proxy", `{"list":["a","b"],"from_env":[],"from_file":[]}`, http.StatusOK)
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(conf.NoProxy.List, []string{"a", "b"}) || len(conf.NoProxy.FromEnv) != 0 || len(conf.NoProxy.FromFile) != 0 {
		t.Fatalf("saved no-proxy = %#v, want replaced bypass lists", conf.NoProxy)
	}
	if len(conf.Rules) != 1 || conf.Rules[0].Name != "a" || conf.Rules[0].Listen.Port != 1087 || conf.WebUI.Port != 1088 {
		t.Fatalf("saved config = %#v, want unchanged rules and web UI", conf)
	}
}

func TestTopLevelSections(t *testing.T) {
	for _, testCase := range []struct {
		name, key, seed, get, put, invalid, invalidError string
		saved                                            func(settings.Settings) any
	}{
		{
			// The DNS of an earlier config reads as a DNS of its own, the default.
			key: "dns", seed: "server: 1.1.1.1:53", get: `{"groups":[{"name":"default","default":true,"servers":["tcp://1.1.1.1:53"]}]}`,
			put:     `{"groups":[{"name":"remote","default":true,"servers":["tls://dns.google","8.8.8.8:53"],"direct":true,"idle":30}]}`,
			invalid: `{"groups":[{"name":"a","rule":"a","direct":true}]}`, invalidError: "dns.groups[0].rule and dns.groups[0].direct cannot both be set",
			saved: func(conf settings.Settings) any { return conf.DNS },
		},
		{
			// One address alone in the file reads as a list of it.
			name: "dns hosts", key: "dns", seed: "groups: [{name: lan, hosts: {nas.lan: 192.168.1.2}}]", get: `{"groups":[{"name":"lan","servers":null,"hosts":{"nas.lan":["192.168.1.2"]}}]}`,
			put:     `{"groups":[{"name":"lan","servers":["1.1.1.1"],"hosts":{"*.dev.example":["127.0.0.1"],"nas.lan":["192.168.1.2","fd00::2"]},"system_hosts":true}]}`,
			invalid: `{"groups":[{"name":"lan","hosts":{"nas.lan":["192.168.1"]}}]}`, invalidError: `dns.groups[0].hosts["nas.lan"][0] "192.168.1" must be an IP address`,
			saved: func(conf settings.Settings) any { return conf.DNS },
		},
		{
			key: "ip", seed: "disable_ipv6: true", get: `{"disable_ipv6":true}`, put: `{"disable_ipv4":true}`,
			invalid: `{"disable_ipv4":true,"disable_ipv6":true}`, invalidError: "ip.disable_ipv4 and ip.disable_ipv6 cannot both be set",
			saved: func(conf settings.Settings) any { return conf.IP },
		},
		{
			key: "udp", seed: "nat: symmetric", get: `{"nat":"symmetric"}`, put: `{"mode":"direct","idle":30}`,
			invalid: `{"mode":"auto"}`, invalidError: `udp.mode "auto" is unknown`,
			saved: func(conf settings.Settings) any { return conf.UDP },
		},
		{
			key: "capture", seed: "mode: tun\n  rule: a", get: `{"mode":"tun","rule":"a"}`, put: `{"mode":"auto","rule":"a"}`,
			invalid: `{"mode":"redirect"}`, invalidError: `capture.mode "redirect" is not one of tun, tproxy, auto`,
			saved: func(conf settings.Settings) any { return conf.Capture },
		},
	} {
		t.Run(cmp.Or(testCase.name, testCase.key), func(t *testing.T) {
			handler, fake, store, _ := setupConfigAPI(t)
			if err := store.SaveRaw([]byte(testConfigYAML + testCase.key + ":\n  " + testCase.seed + "\n")); err != nil {
				t.Fatal(err)
			}
			path := "/apis/configs/" + testCase.key
			response := requestAPI(t, handler, http.MethodGet, path, "", http.StatusOK)
			if got := strings.TrimSpace(response.Body.String()); got != testCase.get {
				t.Fatalf("GET = %s, want the seeded %s", got, testCase.get)
			}
			requestAPI(t, handler, http.MethodPut, path, testCase.put, http.StatusOK)
			if fake.reloads != 1 {
				t.Fatalf("reloads = %d, want 1", fake.reloads)
			}
			conf, err := store.Load()
			if err != nil {
				t.Fatal(err)
			}
			if saved, err := json.Marshal(testCase.saved(*conf)); err != nil || string(saved) != testCase.put {
				t.Fatalf("saved %s = %s, %v; want the replaced settings %s", testCase.key, saved, err, testCase.put)
			}
			if len(conf.Rules) != 1 || conf.Rules[0].Name != "a" || conf.WebUI.Port != 1088 {
				t.Fatalf("saved config = %#v, want unchanged rules and web UI", conf)
			}
			response = requestAPI(t, handler, http.MethodPut, path, testCase.invalid, http.StatusBadRequest)
			if !strings.Contains(response.Body.String(), testCase.invalidError) || fake.reloads != 1 {
				t.Fatalf("invalid %s = %q with %d reloads, want the validation error and no reload", testCase.key, response.Body.String(), fake.reloads)
			}
			requestAPI(t, handler, http.MethodPut, path, `{}`, http.StatusOK)
			raw, err := store.LoadRaw()
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), testCase.key+":") {
				t.Fatalf("config.yaml after clearing %s = %q, want no %s key", testCase.key, raw, testCase.key)
			}
		})
	}
}

// TestDefaultSettings checks that the defaults read and save in their section of the config, which keeps the rest, that
// a download rule that is not a proxy rule and an update interval under an hour are refused, and that empty defaults
// leave no section behind.
func TestDefaultSettings(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/default-settings", "", http.StatusOK)
	if got := strings.TrimSpace(response.Body.String()); got != `{}` {
		t.Fatalf("GET = %s, want no defaults", got)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/default-settings", `{"download_rule":"a","update_interval":"12h"}`, http.StatusOK)
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if conf.Defaults != (config.Defaults{DownloadRule: "a", UpdateInterval: "12h"}) || len(conf.Rules) != 1 || conf.Rules[0].Name != "a" || conf.WebUI.Port != 1088 {
		t.Fatalf("saved config = %#v, want the defaults and unchanged rules and web UI", conf)
	}
	response = requestAPI(t, handler, http.MethodGet, "/apis/configs/default-settings", "", http.StatusOK)
	var defaults config.Defaults
	if err := json.Unmarshal(response.Body.Bytes(), &defaults); err != nil || defaults != conf.Defaults {
		t.Fatalf("GET = %s, %v; want the saved defaults", response.Body.String(), err)
	}
	for body, message := range map[string]string{
		`{"download_rule":"gone"}`:   `defaults.download_rule "gone" is not a rule`,
		`{"update_interval":"30m"}`:  "defaults.update_interval 30m0s is shorter than 1h0m0s",
		`{"update_interval":"week"}`: `defaults.update_interval "week" is not a duration`,
	} {
		response = requestAPI(t, handler, http.MethodPut, "/apis/configs/default-settings", body, http.StatusBadRequest)
		if !strings.Contains(response.Body.String(), message) || fake.reloads != 1 {
			t.Fatalf("PUT %s = %q with %d reloads, want %q and no reload", body, response.Body.String(), fake.reloads, message)
		}
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/default-settings", `{}`, http.StatusOK)
	raw, err := store.LoadRaw()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "defaults") || strings.Contains(string(raw), "download_rule") {
		t.Fatalf("config.yaml after clearing the defaults = %q, want no defaults section", raw)
	}
}

func TestDefaults(t *testing.T) {
	handler, fake, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/defaults", "", http.StatusOK)
	want := `{"udp":{"idle":60},"ip":{},"tun":{"name":"jumpway","addresses":["198.18.0.1/30"],"mtu":1500},"tproxy":{"backend":"iptables"},"fake_ip":{"ranges":["198.19.0.0/16","fd00:6a77:7761:1::/64"]}}`
	if got := strings.TrimSpace(response.Body.String()); got != want {
		t.Fatalf("defaults = %s, want %s", got, want)
	}
	if fake.reloads != 0 {
		t.Fatalf("reloads = %d, want 0", fake.reloads)
	}
}

func TestTUNAndTPROXY(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	if err := store.SaveRaw([]byte(testConfigYAML + "tun:\n  mtu: 1400\ntproxy:\n  backend: pf\n")); err != nil {
		t.Fatal(err)
	}
	var tunSettings config.TUN
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/tun", "", http.StatusOK)
	if err := json.Unmarshal(response.Body.Bytes(), &tunSettings); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tunSettings, config.TUN{MTU: 1400}) {
		t.Fatalf("tun = %#v, want the seeded mtu", tunSettings)
	}
	var tproxySettings config.TPROXY
	response = requestAPI(t, handler, http.MethodGet, "/apis/configs/tproxy", "", http.StatusOK)
	if err := json.Unmarshal(response.Body.Bytes(), &tproxySettings); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tproxySettings, config.TPROXY{Backend: "pf"}) {
		t.Fatalf("tproxy = %#v, want the seeded backend", tproxySettings)
	}

	requestAPI(t, handler, http.MethodPut, "/apis/configs/tun", `{"name":"utun9","addresses":["10.99.0.1/24"],"rules":["pass->@office","tcp"],"sets":{"office":["10.0.0.0/8"]}}`, http.StatusOK)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/tproxy", `{"rules":["tcp->192.168.1.1","tcp"],"sets":{"office":["10.0.0.0/8"]}}`, http.StatusOK)
	if fake.reloads != 2 {
		t.Fatalf("reloads = %d, want 2", fake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if want := (config.TUN{Name: "utun9", Addresses: []string{"10.99.0.1/24"}, Rules: []string{"pass->@office", "tcp"}, Sets: map[string][]string{"office": {"10.0.0.0/8"}}}); !reflect.DeepEqual(conf.TUN, want) {
		t.Fatalf("saved tun = %#v, want %#v", conf.TUN, want)
	}
	if want := (config.TPROXY{Rules: []string{"tcp->192.168.1.1", "tcp"}, Sets: map[string][]string{"office": {"10.0.0.0/8"}}}); !reflect.DeepEqual(conf.TPROXY, want) {
		t.Fatalf("saved tproxy = %#v, want %#v", conf.TPROXY, want)
	}
	if len(conf.Rules) != 1 || conf.Rules[0].Name != "a" || conf.WebUI.Port != 1088 {
		t.Fatalf("saved config = %#v, want unchanged rules and web UI", conf)
	}

	response = requestAPI(t, handler, http.MethodPut, "/apis/configs/tun", `{"mtu":100}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `tun.mtu 100 is out of range (1280-65535)`) {
		t.Fatalf("invalid tun = %q, want the validation error", response.Body.String())
	}
	response = requestAPI(t, handler, http.MethodPut, "/apis/configs/tproxy", `{"rules":["tcp->@lan"]}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `tproxy.rules[0] "tcp->@lan" names the set "lan", which sets has not`) || fake.reloads != 2 {
		t.Fatalf("invalid tproxy = %q with %d reloads, want the validation error and no reload", response.Body.String(), fake.reloads)
	}

	requestAPI(t, handler, http.MethodPut, "/apis/configs/tun", `{}`, http.StatusOK)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/tproxy", `{}`, http.StatusOK)
	raw, err := store.LoadRaw()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "tun") || strings.Contains(string(raw), "tproxy") {
		t.Fatalf("config.yaml after clearing = %q, want no tun nor tproxy key", raw)
	}
}

// TestFakeIP has the fake IP a setting of its own: that of an earlier config, under dns, shows as it and stays so once
// the DNS is saved, and it is checked against the addresses of the TUN.
func TestFakeIP(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	if err := store.SaveRaw([]byte(testConfigYAML + "dns:\n  fake_ip: {enabled: true}\n")); err != nil {
		t.Fatal(err)
	}
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/fake-ip", "", http.StatusOK)
	if got := strings.TrimSpace(response.Body.String()); got != `{"enabled":true}` {
		t.Fatalf("fake-ip = %s, want the fake IP of the earlier dns", got)
	}
	response = requestAPI(t, handler, http.MethodGet, "/apis/configs/dns", "", http.StatusOK)
	if got := strings.TrimSpace(response.Body.String()); got != `{}` {
		t.Fatalf("dns = %s, want no fake IP", got)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/dns", `{"groups":[{"name":"main","default":true,"servers":["1.1.1.1"]}]}`, http.StatusOK)
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !conf.FakeIP.Enabled {
		t.Fatalf("saved fake_ip %+v, want it kept by a save of the DNS", conf.FakeIP)
	}

	requestAPI(t, handler, http.MethodPut, "/apis/configs/fake-ip", `{"ranges":["10.10.0.0/16"],"filter":["*.corp"]}`, http.StatusOK)
	if conf, err = store.Load(); err != nil {
		t.Fatal(err)
	}
	if want := (config.FakeIP{Ranges: []string{"10.10.0.0/16"}, Filter: []string{"*.corp"}}); !reflect.DeepEqual(conf.FakeIP, want) {
		t.Fatalf("saved fake_ip %+v, want %+v", conf.FakeIP, want)
	}
	response = requestAPI(t, handler, http.MethodPut, "/apis/configs/fake-ip", `{"enabled":true,"ranges":["198.18.0.0/15"]}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `fake_ip.ranges 198.18.0.0/15 overlaps the subnet of the TUN address 198.18.0.1/30`) || fake.reloads != 2 {
		t.Fatalf("a fake range over the TUN = %s with %d reloads, want it refused and no reload", response.Body.String(), fake.reloads)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/fake-ip", `{}`, http.StatusOK)
	raw, err := store.LoadRaw()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "fake_ip") {
		t.Fatalf("config.yaml after clearing = %q, want no fake_ip key", raw)
	}
}

func TestIPLocation(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/ip-location", "", http.StatusOK)
	if body := strings.TrimSpace(response.Body.String()); body != "{}" {
		t.Fatalf("default ip-location = %s, want {}", body)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/ip-location",
		`{"country_source":"sapics-dbip-country","asn_source":"iptoasn-ip2asn-asn","update_interval":"12h"}`, http.StatusOK)
	if fake.reloads != 1 {
		t.Fatalf("reloads = %d, want 1", fake.reloads)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	want := config.IPLocation{CountrySource: "sapics-dbip-country", ASNSource: "iptoasn-ip2asn-asn", UpdateInterval: "12h"}
	if conf.IPLocation != want || len(conf.Rules) != 1 {
		t.Fatalf("saved config = %#v", conf)
	}
	response = requestAPI(t, handler, http.MethodPut, "/apis/configs/ip-location", `{"update_interval":"1m"}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), "shorter than") {
		t.Fatalf("body = %q", response.Body.String())
	}
}

func TestTUNAndTPROXYExplainTheDraftWithoutSavingIt(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	if err := store.SaveRaw([]byte(testConfigYAML)); err != nil {
		t.Fatal(err)
	}
	before, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	response := requestAPI(t, handler, http.MethodPost, "/apis/configs/tun/explain", `{"rules":["pass->@office","tcp"],"sets":{"office":["10.0.0.0/8"]}}`, http.StatusOK)
	if got, want := strings.TrimSpace(response.Body.String()), `{"routes":["0.0.0.0/0"],"process":{"rules":[{"rule":"udp-\u003e53","action":"capture","network":"udp","ports":["53"]}],"sets":[]}}`; got != want {
		t.Fatalf("tun explanation = %s, want %s", got, want)
	}
	response = requestAPI(t, handler, http.MethodPost, "/apis/configs/tproxy/explain", `{"backend":"pf","rules":["tcp"]}`, http.StatusOK)
	if got, want := strings.TrimSpace(response.Body.String()), `{"backend":"pf","sockets":[{"network":"tcp","port":65001,"families":["IPv4"]}],"rules":[{"rule":{"rule":"tcp","action":"capture","network":"tcp"},"networks":["tcp"],"action":"capture","port":65001,"families":["IPv4"]}],"sets":[],"process":[{"families":["IPv4"],"rules":{"rules":[],"sets":[]}}],"families":[{"family":"IPv4","system":[{"command":"pfctl","text":"rdr"}]}]}`; got != want {
		t.Fatalf("tproxy explanation = %s, want %s", got, want)
	}
	want := []any{
		config.TUN{Rules: []string{"pass->@office", "tcp"}, Sets: map[string][]string{"office": {"10.0.0.0/8"}}},
		config.TPROXY{Backend: "pf", Rules: []string{"tcp"}},
	}
	if !reflect.DeepEqual(fake.explained, want) {
		t.Fatalf("explained %#v, want %#v", fake.explained, want)
	}
	// Invalid settings are refused before the runtime is asked, and nothing is saved or reloaded.
	response = requestAPI(t, handler, http.MethodPost, "/apis/configs/tun/explain", `{"rules":["tcp","tcp->443"]}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `tun.rules: rule 2 "tcp->443" is never reached`) {
		t.Fatalf("invalid tun explain = %s", response.Body.String())
	}
	requestAPI(t, handler, http.MethodPost, "/apis/configs/tproxy/explain", `{"backend":"nft"}`, http.StatusBadRequest)
	after, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.explained) != 2 || fake.reloads != 0 || !reflect.DeepEqual(before, after) {
		t.Fatalf("explained %d, reloads %d, config %#v, want nothing more asked, reloaded or saved", len(fake.explained), fake.reloads, after)
	}
}

// TestExplainRefusesWhatSaveRefuses checks that a draft is explained in the stored config, as saving it would check it: with
// the compatibility options it turns on and the IP families it uses.
func TestExplainRefusesWhatSaveRefuses(t *testing.T) {
	for _, test := range []struct {
		name, setup, section, body string
		want                       int
	}{
		{name: "tun_names_a_compatibility_set", setup: "compatibility: {tailscale: true}\n", section: "tun", body: `{"rules":["pass->@tailscale","tcp","udp"]}`, want: http.StatusOK},
		{name: "tproxy_names_a_compatibility_set", setup: "compatibility: {tailscale: true}\n", section: "tproxy", body: `{"backend":"pf","rules":["pass->@tailscale","tcp","udp"]}`, want: http.StatusOK},
		{name: "tun_address_of_a_disabled_family", setup: "ip: {disable_ipv4: true}\n", section: "tun", body: `{"addresses":["198.18.0.1/30"]}`, want: http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler, _, store, _ := setupConfigAPI(t)
			if err := store.SaveRaw([]byte(testConfigYAML + test.setup)); err != nil {
				t.Fatal(err)
			}
			explained := requestAPI(t, handler, http.MethodPost, "/apis/configs/"+test.section+"/explain", test.body, test.want)
			saved := requestAPI(t, handler, http.MethodPut, "/apis/configs/"+test.section, test.body, test.want)
			if test.want != http.StatusOK && explained.Body.String() != saved.Body.String() {
				t.Fatalf("explain refused with %q, save with %q, want the same error", explained.Body.String(), saved.Body.String())
			}
		})
	}
}

func TestCompatibility(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	list := func() []configs.CompatibilityOption {
		t.Helper()
		response := requestAPI(t, handler, http.MethodGet, "/apis/configs/compatibility", "", http.StatusOK)
		var options []configs.CompatibilityOption
		if err := json.Unmarshal(response.Body.Bytes(), &options); err != nil {
			t.Fatal(err)
		}
		return options
	}
	want := configs.CompatibilityOption{
		Name: "tailscale", TUNRules: []string{"pass:udp<-41641", "pass->@tailscale"}, TPROXYRules: []string{"pass:udp<-41641"},
		Sets: map[string][]string{"tailscale": {"100.64.0.0/10", "fd7a:115c:a1e0::/48"}},
	}
	if got := list(); !reflect.DeepEqual(got, []configs.CompatibilityOption{want}) {
		t.Fatalf("compatibility = %#v, want tailscale off by default", got)
	}

	// An unknown plugin is refused, and nothing is saved.
	response := requestAPI(t, handler, http.MethodPut, "/apis/configs/compatibility", `{"zerotier":true}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `compatibility: "zerotier" is unknown`) || fake.reloads != 0 {
		t.Fatalf("body = %q and reloads = %d, want the unknown option refused without a reload", response.Body.String(), fake.reloads)
	}
	assertConfigYAML(t, store, testConfigYAML)

	requestAPI(t, handler, http.MethodPut, "/apis/configs/compatibility", `{"tailscale":true}`, http.StatusOK)
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(conf.Compatibility, map[string]bool{"tailscale": true}) || fake.reloads != 1 {
		t.Fatalf("saved compatibility = %v and reloads = %d, want tailscale on and a reload", conf.Compatibility, fake.reloads)
	}
	want.Enabled = true
	if got := list(); !reflect.DeepEqual(got, []configs.CompatibilityOption{want}) {
		t.Fatalf("compatibility = %#v, want tailscale on", got)
	}

	// Back to its default, the config no longer names it.
	requestAPI(t, handler, http.MethodPut, "/apis/configs/compatibility", `{"tailscale":false}`, http.StatusOK)
	if conf, err = store.Load(); err != nil {
		t.Fatal(err)
	}
	if conf.Compatibility != nil {
		t.Fatalf("saved compatibility = %v, want none named", conf.Compatibility)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/compatibility", `null`, http.StatusBadRequest)
}

// The hosts file of the system is read whether dns.system_hosts is on or not; one that cannot be read is told of in
// the answer, which succeeds.
func TestSystemHostsAPI(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/system-hosts", "", http.StatusOK)
	var systemHosts struct {
		Path    string            `json:"path"`
		Entries []json.RawMessage `json:"entries"`
		Total   *int              `json:"total"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &systemHosts); err != nil {
		t.Fatal(err)
	}
	if systemHosts.Path != configs.SystemHostsPath() || systemHosts.Entries == nil || systemHosts.Total == nil {
		t.Fatalf("system hosts = %s, want the path %s, the entries and their total", response.Body.String(), configs.SystemHostsPath())
	}
}

// The state of the hosts files of the DNS is the runtime's, and so is reading them again.
func TestHostsFilesAPI(t *testing.T) {
	handler, fake, _, _ := setupConfigAPI(t)
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/dns/hosts-files/status", "", http.StatusOK)
	if got := strings.TrimSpace(response.Body.String()); got != "[]" {
		t.Fatalf("status without hosts files = %s, want []", got)
	}
	fake.hostsFiles = []client.List{{Name: "main", Entries: 2, Sources: []client.Source{{Entries: 2, Skipped: 1, Format: "hosts"}}}}
	response = requestAPI(t, handler, http.MethodGet, "/apis/configs/dns/hosts-files/status", "", http.StatusOK)
	var got []client.List
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil || !reflect.DeepEqual(got, fake.hostsFiles) {
		t.Fatalf("status = %s, %v, want %+v", response.Body.String(), err, fake.hostsFiles)
	}
	requestAPI(t, handler, http.MethodPost, "/apis/configs/dns/main/hosts-files/refresh", "", http.StatusOK)
	if !slices.Equal(fake.refreshedHosts, []string{"main"}) {
		t.Fatalf("refreshed = %v, want main", fake.refreshedHosts)
	}
	response = requestAPI(t, handler, http.MethodPost, "/apis/configs/dns/other/hosts-files/refresh", "", http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `DNS "other" has no hosts files`) {
		t.Fatalf("body = %q", response.Body.String())
	}
}

// A PUT of the DNS that renames a group takes the rules that name it along, when it tells so; one that does not leaves
// a rule naming no DNS, which is refused.
func TestDNSRenamesGroupsForTheRules(t *testing.T) {
	handler, _, store, _ := setupConfigAPI(t)
	seeded := strings.Replace(testConfigYAML, "    forward:\n", "    forward:\n      dns: remote\n", 1) +
		"dns:\n  groups:\n    - {name: main, default: true, servers: [1.1.1.1]}\n    - {name: remote, servers: [tls://dns.google]}\n"
	if err := store.SaveRaw([]byte(seeded)); err != nil {
		t.Fatal(err)
	}
	response := requestAPI(t, handler, http.MethodGet, "/apis/configs/dns", "", http.StatusOK)
	if want := `{"groups":[{"name":"main","default":true,"servers":["1.1.1.1"]},{"name":"remote","servers":["tls://dns.google"]}]}`; strings.TrimSpace(response.Body.String()) != want {
		t.Fatalf("dns = %s, want %s", response.Body.String(), want)
	}
	renamed := `{"groups":[{"name":"main","default":true,"servers":["1.1.1.1"]},{"name":"google","servers":["tls://dns.google"]}]`
	response = requestAPI(t, handler, http.MethodPut, "/apis/configs/dns", renamed+`}`, http.StatusBadRequest)
	if want := `rules[0].forward.dns "remote" is not the name of a DNS of dns.groups`; !strings.Contains(response.Body.String(), want) {
		t.Fatalf("body = %q, want %q", response.Body.String(), want)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/tun", `{"dns":"remote"}`, http.StatusOK)
	requestAPI(t, handler, http.MethodPut, "/apis/configs/dns", renamed+`,"renamed":{"remote":"google"}}`, http.StatusOK)
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	// The TUN, which names the group as a rule does, follows it too.
	if conf.Rules[0].Forward.DNS != "google" || len(conf.DNS.Groups) != 2 || conf.DNS.Groups[1].Name != "google" || conf.TUN.DNS != "google" {
		t.Fatalf("saved rule dns %q, groups %+v and tun.dns %q, want all google", conf.Rules[0].Forward.DNS, conf.DNS.Groups, conf.TUN.DNS)
	}
	response = requestAPI(t, handler, http.MethodPut, "/apis/configs/tproxy", `{"dns":"remote"}`, http.StatusBadRequest)
	if want := `tproxy.dns "remote" is not the name of a DNS of dns.groups`; !strings.Contains(response.Body.String(), want) {
		t.Fatalf("body = %q, want %q", response.Body.String(), want)
	}
}

// TestSystemProxySection checks that the system proxy settings read and save in their section of the config, that
// unknown protocols are refused, and that empty settings leave no section behind.
func TestSystemProxySection(t *testing.T) {
	handler, fake, store, _ := setupConfigAPI(t)
	if err := store.SaveRaw([]byte(testConfigYAML + "system_proxy:\n  protocols: [socks]\n")); err != nil {
		t.Fatal(err)
	}
	const path = "/apis/configs/system-proxy"
	response := requestAPI(t, handler, http.MethodGet, path, "", http.StatusOK)
	if got := strings.TrimSpace(response.Body.String()); got != `{"protocols":["socks"]}` {
		t.Fatalf("GET = %s, want the seeded settings", got)
	}
	const put = `{"protocols":["http","socks","ftp"],"bypass":true,"pac":"http://{address}/proxy.pac","auto_detect":true,"exclusive":true,"copy_commands":[{"name":"curl","command":"curl -x http://{address}"}]}`
	requestAPI(t, handler, http.MethodPut, path, put, http.StatusOK)
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if saved, err := json.Marshal(conf.SystemProxy); err != nil || string(saved) != put || fake.reloads != 1 {
		t.Fatalf("saved system_proxy = %s, %v with %d reloads; want %s", saved, err, fake.reloads, put)
	}
	response = requestAPI(t, handler, http.MethodPut, path, `{"protocols":["gopher"]}`, http.StatusBadRequest)
	if !strings.Contains(response.Body.String(), `system_proxy.protocols[0] "gopher" is unknown`) || fake.reloads != 1 {
		t.Fatalf("invalid system_proxy = %q with %d reloads", response.Body.String(), fake.reloads)
	}
	requestAPI(t, handler, http.MethodPut, path, `{}`, http.StatusOK)
	raw, err := store.LoadRaw()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "system_proxy:") {
		t.Fatalf("config.yaml after clearing = %q, want no system_proxy key", raw)
	}
}

func TestSystemProxyCopyCommands(t *testing.T) {
	handler, _, _, _ := setupConfigAPI(t)
	const path = "/apis/configs/system-proxy/copy-commands"
	response := requestAPI(t, handler, http.MethodPost, path,
		`{"rule":"web","system_proxy":{"pac":"http://{address}/p.pac","copy_commands":[{"name":"curl","command":"curl -x {address} --noproxy {no_proxy} {pac}"}]}}`,
		http.StatusOK)
	const want = `{"rule":"web","address":"127.0.0.1:1087","commands":[{"name":"curl","command":"curl -x 127.0.0.1:1087 --noproxy localhost http://127.0.0.1:1087/p.pac"}]}`
	if got := strings.TrimSpace(response.Body.String()); got != want {
		t.Fatalf("POST = %s, want %s", got, want)
	}
}

// TestCaptureShareAPI reads the share of the traffic back from the config, previews another as the rules it writes out,
// and saves it as the mode and the rules of the TUN and TPROXY sections.
func TestCaptureShareAPI(t *testing.T) {
	handler, _, store, _ := setupConfigAPI(t)
	var share struct {
		Assign   *captureshare.Assign `json:"assign"`
		Mode     string               `json:"mode"`
		Defaults bool                 `json:"defaults"`
		TUN      []captureshare.RuleRole
		TPROXY   []captureshare.RuleRole
	}
	read := func(response string) {
		t.Helper()
		share.Assign = nil
		if err := json.Unmarshal([]byte(response), &share); err != nil {
			t.Fatal(err)
		}
	}
	read(requestAPI(t, handler, http.MethodGet, "/apis/configs/capture/share", "", http.StatusOK).Body.String())
	if share.Assign == nil || *share.Assign != captureshare.CapturePresets[config.CaptureTUN] || share.Mode != "tun" || !share.Defaults || len(share.TUN) == 0 || len(share.TPROXY) != 0 {
		t.Fatalf("share of an empty config = %+v", share)
	}
	split := `{"tcp4":"tun","tcp6":"tproxy","udp4":"tun","udp6":"tproxy","dns":"tproxy"}`
	read(requestAPI(t, handler, http.MethodPost, "/apis/configs/capture/share/preview", split, http.StatusOK).Body.String())
	if share.Mode != "auto" || share.Defaults || len(share.TUN) == 0 || share.TUN[0].Rule != "pass->::/0" {
		t.Fatalf("preview = %+v", share)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/capture/share", split, http.StatusOK)
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if conf.Capture.Mode != config.CaptureAuto || len(conf.TUN.Rules) == 0 || conf.TUN.Rules[0] != "pass->::/0" || len(conf.TPROXY.Rules) == 0 {
		t.Fatalf("saved capture %+v, tun rules %q, tproxy rules %q", conf.Capture, conf.TUN.Rules, conf.TPROXY.Rules)
	}
	read(requestAPI(t, handler, http.MethodGet, "/apis/configs/capture/share", "", http.StatusOK).Body.String())
	if share.Assign == nil || share.Assign.TCP6 != "tproxy" || share.Defaults {
		t.Fatalf("share read back = %+v", share)
	}
	// Back to a preset: the defaults, no rules of their own.
	requestAPI(t, handler, http.MethodPut, "/apis/configs/capture/share", `{"tcp4":"tun","tcp6":"tun","udp4":"tun","udp6":"tun"}`, http.StatusOK)
	if conf, err = store.Load(); err != nil || conf.Capture.Mode != "" || conf.TUN.Rules != nil {
		t.Fatalf("saved capture %+v, tun rules %q, %v", conf.Capture, conf.TUN.Rules, err)
	}
	requestAPI(t, handler, http.MethodPut, "/apis/configs/capture/share", `{"tcp4":"other"}`, http.StatusBadRequest)
}
