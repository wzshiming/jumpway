package config

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/lists"
	"gopkg.in/yaml.v3"
)

// A download goes through the rule it names, else directly when it is direct, else through the default download rule,
// else directly.
func TestDownloadVia(t *testing.T) {
	for _, test := range []struct {
		defaultRule, rule string
		direct            bool
		want              string
	}{
		{"", "", false, ""},
		{"", "", true, ""},
		{"", "own", false, "own"},
		{"default", "", false, "default"},
		{"default", "", true, ""},
		{"default", "own", false, "own"},
		// Validate refuses both set: the rule wins all the same.
		{"default", "own", true, "own"},
	} {
		conf := &Config{Defaults: Defaults{DownloadRule: test.defaultRule}}
		if got := conf.DownloadVia(test.rule, test.direct); got != test.want {
			t.Errorf("DownloadVia(%q, %v) with the default %q = %q, want %q", test.rule, test.direct, test.defaultRule, got, test.want)
		}
	}
}

// TestValidateDownloads covers defaults.download_rule and the download_rule and download_direct of the IP location,
// the sources of the lists and the hosts files of the DNS.
func TestValidateDownloads(t *testing.T) {
	rules := []Rule{{Name: "p", Listen: Listen{Port: 1}}, {Name: "fixed", Listen: Listen{Port: 2}, Forward: Forward{Port: 3}}}
	hostsFiles := func(files ...HostsFile) DNS {
		return dnsOf(DNSGroup{Name: "g", Servers: []string{"1.1.1.1"}, HostsFiles: files})
	}
	runValidateCases(t, []validateCase{
		{
			// The default applies to the URLs alone: the files of this machine are read as they are.
			name: "default_download_rule",
			conf: &Config{
				Rules: rules, Defaults: Defaults{DownloadRule: "p"},
				IPLocation: IPLocation{DownloadDirect: true},
				Lists: []List{{Name: "ads", Sources: []ListSource{
					{URL: "https://example.com/a.txt"}, {URL: "https://example.com/b.txt", DownloadDirect: true}, {File: "./ads.txt"},
				}}},
				DNS: hostsFiles(HostsFile{URL: "https://example.com/hosts"}, HostsFile{URL: "https://example.com/more", DownloadDirect: true}, HostsFile{File: "./hosts"}),
			},
		},
		{
			// Direct without a default downloads directly, as it would anyway.
			name: "download_direct_without_a_default",
			conf: &Config{IPLocation: IPLocation{DownloadDirect: true}, Lists: []List{{Name: "ads", Sources: []ListSource{{URL: "https://example.com/a.txt", DownloadDirect: true}}}}},
		},
		{
			name:      "default_download_rule_unknown",
			conf:      &Config{Rules: rules, Defaults: Defaults{DownloadRule: "gone"}},
			wantError: `defaults.download_rule "gone" is not a rule`,
		},
		{
			name:      "default_download_rule_fixed_target",
			conf:      &Config{Rules: rules, Defaults: Defaults{DownloadRule: "fixed"}},
			wantError: `defaults.download_rule "fixed" forwards to a fixed target, not a proxy rule`,
		},
		{
			name:      "ip_location_download_rule_and_direct",
			conf:      &Config{Rules: rules, IPLocation: IPLocation{DownloadRule: "p", DownloadDirect: true}},
			wantError: "ip_location.download_rule and ip_location.download_direct cannot both be set",
		},
		{
			name:      "ip_location_download_rule_fixed_target",
			conf:      &Config{Rules: rules, IPLocation: IPLocation{DownloadRule: "fixed"}},
			wantError: `ip_location.download_rule "fixed" forwards to a fixed target, not a proxy rule`,
		},
		{
			name:      "list_download_rule_and_direct",
			conf:      &Config{Rules: rules, Lists: []List{{Name: "ads", Sources: []ListSource{{URL: "https://example.com/a.txt", DownloadRule: "p", DownloadDirect: true}}}}},
			wantError: "lists[0].sources[0].download_rule and lists[0].sources[0].download_direct cannot both be set",
		},
		{
			name:      "list_download_direct_without_url",
			conf:      &Config{Rules: rules, Defaults: Defaults{DownloadRule: "p"}, Lists: []List{{Name: "ads", Sources: []ListSource{{File: "./ads.txt", DownloadDirect: true}}}}},
			wantError: "lists[0]: sources[0] download_direct is only used with url",
		},
		{
			name:      "hosts_file_download_rule_and_direct",
			conf:      &Config{Rules: rules, DNS: hostsFiles(HostsFile{URL: "https://example.com/hosts", DownloadRule: "p", DownloadDirect: true})},
			wantError: "dns.groups[0].hosts_files[0].download_rule and dns.groups[0].hosts_files[0].download_direct cannot both be set",
		},
		{
			name:      "hosts_file_download_direct_without_url",
			conf:      &Config{Rules: rules, DNS: hostsFiles(HostsFile{File: "./hosts", DownloadDirect: true})},
			wantError: "dns.groups[0].hosts_files[0] download_direct is only used with url",
		},
	})
}

// The URL sources of the lists and the URL hosts files of the DNS, as package lists has them, download through the
// rule DownloadVia tells, and the IP location databases too; the files are read as they are, and the config is left as
// it is.
func TestDownloadsThroughTheDefaultRule(t *testing.T) {
	dir := t.TempDir()
	conf := &Config{
		Defaults: Defaults{DownloadRule: "default"},
		Lists: []List{{Name: "l", Sources: []ListSource{
			{URL: "https://example.com/default"},
			{URL: "https://example.com/own", DownloadRule: "own"},
			{URL: "https://example.com/direct", DownloadDirect: true},
			{File: "./file"},
		}}},
		DNS: dnsOf(DNSGroup{Name: "g", HostsFiles: []HostsFile{
			{URL: "https://example.com/default"},
			{URL: "https://example.com/own", DownloadRule: "own"},
			{URL: "https://example.com/direct", DownloadDirect: true},
			{File: "./file"},
		}}),
		Rules: []Rule{{Name: "default"}, {Name: "own"}},
	}
	before, err := json.Marshal(conf)
	if err != nil {
		t.Fatal(err)
	}
	vias := func(list lists.List) []string {
		var got []string
		for _, source := range list.Sources {
			got = append(got, source.Via)
		}
		return got
	}
	check := func(want []string) {
		t.Helper()
		if got := vias(conf.ListSources(dir)["l"]); !slices.Equal(got, want) {
			t.Errorf("the lists download through %q, want %q", got, want)
		}
		if got := vias(conf.HostsLists(dir)["g"]); !slices.Equal(got, want) {
			t.Errorf("the hosts files download through %q, want %q", got, want)
		}
	}
	check([]string{"default", "own", "", ""})
	if got := conf.ListSources(dir)["l"].Sources[3]; !reflect.DeepEqual(got, lists.Source{File: filepath.Join(dir, "file")}) {
		t.Errorf("the file source = %+v, want it read as it is", got)
	}
	if after, _ := json.Marshal(conf); string(after) != string(before) {
		t.Errorf("converting changed the config to %s, was %s", after, before)
	}
	for _, test := range []struct {
		location IPLocation
		want     string
	}{
		{IPLocation{}, "default"},
		{IPLocation{DownloadRule: "own"}, "own"},
		{IPLocation{DownloadDirect: true}, ""},
	} {
		conf.IPLocation = test.location
		if rule, ok := conf.IPLocationDownloadRule(); rule.Name != test.want || ok != (test.want != "") {
			t.Errorf("IPLocationDownloadRule of %+v = %q, %v, want %q", test.location, rule.Name, ok, test.want)
		}
	}

	// Without a default, what names no rule downloads directly, as before.
	conf.Defaults.DownloadRule = ""
	check([]string{"", "own", "", ""})
	conf.IPLocation = IPLocation{}
	if rule, ok := conf.IPLocationDownloadRule(); ok {
		t.Errorf("IPLocationDownloadRule without a default = %q, want none", rule.Name)
	}
}

// The defaults are read and written in their section of the config, and download_direct beside each download_rule;
// none is written when unset.
func TestDownloadFieldsReadFromYAMLAndJSON(t *testing.T) {
	const text = `defaults:
    download_rule: p
    update_interval: 12h
ip_location:
    download_direct: true
lists:
    - name: l
      sources:
        - url: https://example.com/l
          download_direct: true
dns:
    groups:
        - name: g
          hosts_files:
            - url: https://example.com/hosts
              download_direct: true
`
	want := Config{
		Defaults:   Defaults{DownloadRule: "p", UpdateInterval: "12h"},
		IPLocation: IPLocation{DownloadDirect: true},
		Lists:      []List{{Name: "l", Sources: []ListSource{{URL: "https://example.com/l", DownloadDirect: true}}}},
		DNS:        dnsOf(DNSGroup{Name: "g", HostsFiles: []HostsFile{{URL: "https://example.com/hosts", DownloadDirect: true}}}),
	}
	var loaded Config
	if err := yaml.Unmarshal([]byte(text), &loaded); err != nil || !reflect.DeepEqual(loaded, want) {
		t.Fatalf("loaded %+v, %v; want %+v", loaded, err, want)
	}
	out, err := yaml.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"\ndefaults:\n    download_rule: p\n    update_interval: 12h\n", "\n    download_direct: true\n", "\n          download_direct: true\n", "\n              download_direct: true\n"} {
		if !strings.Contains(string(out), line) {
			t.Errorf("config yaml = %s, want %q", out, line)
		}
	}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Config
	if err := json.Unmarshal(data, &decoded); err != nil || !reflect.DeepEqual(decoded, want) {
		t.Fatalf("decoded %+v, %v from %s; want %+v", decoded, err, data, want)
	}
	if !strings.Contains(string(data), `"defaults":{"download_rule":"p","update_interval":"12h"}`) || strings.Count(string(data), `"download_direct":true`) != 3 {
		t.Errorf("config json = %s, want the defaults and three download_direct", data)
	}
	for _, empty := range []any{Config{}, IPLocation{}, ListSource{}, HostsFile{}} {
		out, _ := yaml.Marshal(empty)
		data, _ := json.Marshal(empty)
		if strings.Contains(string(out)+string(data), "download_") || strings.Contains(string(out)+string(data), "defaults") {
			t.Errorf("%T written as %s and %s, want no defaults, download_rule or download_direct", empty, out, data)
		}
	}
}

// Renaming a rule renames it as the download rule of the defaults too.
func TestRenameRuleReferencesOfTheDefaultDownloadRule(t *testing.T) {
	conf := &Config{Defaults: Defaults{DownloadRule: "old"}}
	conf.RenameRuleReferences("other", "new")
	if conf.Defaults.DownloadRule != "old" {
		t.Fatalf("defaults.download_rule = %q after renaming another rule, want old", conf.Defaults.DownloadRule)
	}
	conf.RenameRuleReferences("old", "new")
	if conf.Defaults.DownloadRule != "new" {
		t.Fatalf("defaults.download_rule = %q, want new", conf.Defaults.DownloadRule)
	}
}

// The URL sources of the lists and the URL hosts files of the DNS that set no update_interval are downloaded again as
// often as the defaults say, or every day without them; their own interval wins, and the files take none.
func TestDownloadsAsOftenAsTheDefaultInterval(t *testing.T) {
	dir := t.TempDir()
	conf := &Config{
		Defaults: Defaults{UpdateInterval: "12h"},
		Lists: []List{{Name: "l", Sources: []ListSource{
			{URL: "https://example.com/default"},
			{URL: "https://example.com/own", UpdateInterval: "48h"},
			{File: "./file"},
		}}},
		DNS: dnsOf(DNSGroup{Name: "g", HostsFiles: []HostsFile{
			{URL: "https://example.com/default"},
			{URL: "https://example.com/own", UpdateInterval: "48h"},
			{File: "./file"},
		}}),
	}
	intervals := func(list lists.List) []time.Duration {
		var got []time.Duration
		for _, source := range list.Sources {
			got = append(got, source.Interval)
		}
		return got
	}
	check := func(want []time.Duration) {
		t.Helper()
		if got := intervals(conf.ListSources(dir)["l"]); !slices.Equal(got, want) {
			t.Errorf("the lists are downloaded again every %v, want %v", got, want)
		}
		if got := intervals(conf.HostsLists(dir)["g"]); !slices.Equal(got, want) {
			t.Errorf("the hosts files are downloaded again every %v, want %v", got, want)
		}
	}
	check([]time.Duration{12 * time.Hour, 48 * time.Hour, 0})
	if conf.Lists[0].Sources[0].UpdateInterval != "" || conf.DNS.Groups[0].HostsFiles[0].UpdateInterval != "" {
		t.Errorf("converting wrote the default into the config: %+v", conf)
	}

	// Without a default, an interval left empty is the day of package lists, as before.
	conf.Defaults.UpdateInterval = ""
	check([]time.Duration{0, 48 * time.Hour, 0})

	for _, test := range []struct{ interval, want string }{{"", "12h"}, {"48h", "48h"}} {
		conf.Defaults.UpdateInterval = "12h"
		if got := conf.UpdateIntervalOf(test.interval); got != test.want {
			t.Errorf("UpdateIntervalOf(%q) = %q, want %q", test.interval, got, test.want)
		}
	}
}

// TestValidateDefaults covers the update interval of the defaults: a duration of an hour at least.
func TestValidateDefaults(t *testing.T) {
	runValidateCases(t, []validateCase{
		{name: "default_update_interval", conf: &Config{Defaults: Defaults{UpdateInterval: "6h"}}},
		{name: "default_update_interval_hour", conf: &Config{Defaults: Defaults{UpdateInterval: "1h"}}},
		{
			name:      "default_update_interval_not_duration",
			conf:      &Config{Defaults: Defaults{UpdateInterval: "daily"}},
			wantError: `defaults.update_interval "daily" is not a duration such as "24h"`,
		},
		{
			name:      "default_update_interval_too_short",
			conf:      &Config{Defaults: Defaults{UpdateInterval: "30m"}},
			wantError: "defaults.update_interval 30m0s is shorter than 1h0m0s",
		},
	})
}
