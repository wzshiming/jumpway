package config

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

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
			name:      "hosts_file_download_rule_and_direct",
			conf:      &Config{Rules: rules, DNS: hostsFiles(HostsFile{URL: "https://example.com/hosts", DownloadRule: "p", DownloadDirect: true})},
			wantError: "dns.groups[0].hosts_files[0].download_rule and dns.groups[0].hosts_files[0].download_direct cannot both be set",
		},
	})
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
