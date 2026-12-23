package settings

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"

	bridgeconfig "github.com/wzshiming/bridge/config"
	"github.com/wzshiming/jumpway/app/lists"
	"github.com/wzshiming/jumpway/settings/config"
	"github.com/wzshiming/jumpway/settings/yamlnode"
	"gopkg.in/yaml.v3"
)

func TestDefaultConfig(t *testing.T) {
	var conf Settings
	if err := yaml.Unmarshal([]byte(defaultConfig), &conf); err != nil {
		t.Fatal(err)
	}
	if want := (config.Address{Host: "127.0.0.1", Port: 1088}); conf.WebUI != want {
		t.Fatalf("embedded web_ui = %#v, want %#v", conf.WebUI, want)
	}
	if len(conf.Rules) != 1 || conf.Rules[0].Name != "default" || len(conf.Rules[0].Forward.Way) != 2 {
		t.Fatalf("embedded default must contain the default rule with two nodes: %#v", conf.Rules)
	}
	if conf.Rules[0].Listen.Host != "127.0.0.1" || conf.Rules[0].Listen.Port != 1087 {
		t.Fatalf("embedded listen = %#v, want 127.0.0.1:1087", conf.Rules[0].Listen)
	}
	if err := Validate(&conf); err != nil {
		t.Fatalf("embedded default is invalid: %v", err)
	}
}

func TestDefaultDir(t *testing.T) {
	homeEnv := "HOME"
	if runtime.GOOS == "windows" {
		homeEnv = "USERPROFILE"
	}
	home := t.TempDir()
	t.Setenv(homeEnv, home)
	dir, err := DefaultDir()
	if want := filepath.Join(home, ".jumpway"); err != nil || dir != want {
		t.Fatalf("DefaultDir() = %q, %v; want %q, nil", dir, err, want)
	}
	t.Setenv(homeEnv, "")
	if _, err := DefaultDir(); err == nil {
		t.Fatal("DefaultDir() succeeded without a home directory")
	}
}

func TestStoreIsolation(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	other := NewStore(t.TempDir())
	if got := store.Dir(); got != dir {
		t.Fatalf("Dir() = %q, want %q", got, dir)
	}
	if got, want := store.Path(), filepath.Join(dir, "config.yaml"); got != want {
		t.Fatalf("Path() = %q, want %q", got, want)
	}
	const content = "web_ui:\n  port: 1088\n"
	if err := store.SaveRaw([]byte(content)); err != nil {
		t.Fatal(err)
	}
	const otherContent = "web_ui:\n  port: 1089\n"
	if err := other.SaveRaw([]byte(otherContent)); err != nil {
		t.Fatal(err)
	}
	for candidate, want := range map[*Store]string{store: content, other: otherContent} {
		data, err := candidate.LoadRaw()
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != want {
			t.Fatalf("LoadRaw() = %q, want %q", data, want)
		}
	}
}

func TestStoreInit(t *testing.T) {
	for _, name := range []string{"missing", "empty", "existing"} {
		t.Run(name, func(t *testing.T) {
			store := NewStore(filepath.Join(t.TempDir(), ".jumpway"))
			want := defaultConfig
			if name != "missing" {
				content := ""
				if name == "existing" {
					content = "# keep this\nweb_ui:\n  port: 1088\n"
					want = content
				}
				if err := store.SaveRaw([]byte(content)); err != nil {
					t.Fatal(err)
				}
			}
			if err := store.Init(); err != nil {
				t.Fatal(err)
			}
			data, err := store.LoadRaw()
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != want {
				t.Fatalf("LoadRaw() after Init() = %q, want %q", data, want)
			}
		})
	}
}

func TestStoreInitMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no Unix permission bits")
	}
	const existing = "# keep this\nweb_ui:\n  port: 1088\n"
	for _, test := range []struct {
		name    string
		content string
		mode    os.FileMode // of the file before Init; 0 for none
		want    os.FileMode
	}{
		{"missing", "", 0, 0o600},
		{"empty", "", 0o644, 0o600},
		{"readable by everyone", existing, 0o644, 0o600},
		{"readable by the group", existing, 0o640, 0o600},
		{"executable by everyone", existing, 0o755, 0o700},
		{"private", existing, 0o600, 0o600},
		{"read-only", existing, 0o400, 0o400},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := NewStore(filepath.Join(t.TempDir(), ".jumpway"))
			if test.mode != 0 {
				if err := os.MkdirAll(store.Dir(), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(store.Path(), []byte(test.content), test.mode); err != nil {
					t.Fatal(err)
				}
				// WriteFile's mode is masked by the umask.
				if err := os.Chmod(store.Path(), test.mode); err != nil {
					t.Fatal(err)
				}
			}
			if err := store.Init(); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(store.Path())
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != test.want {
				t.Fatalf("config mode = %04o, want %04o", info.Mode().Perm(), test.want)
			}
			if test.content != "" {
				data, err := store.LoadRaw()
				if err != nil {
					t.Fatal(err)
				}
				if string(data) != test.content {
					t.Fatalf("LoadRaw() after Init() = %q, want %q", data, test.content)
				}
			}
		})
	}
}

func TestStoreSaveRawAtomic(t *testing.T) {
	t.Run("replace", func(t *testing.T) {
		store := NewStore(t.TempDir())
		for _, content := range []string{"# first\nweb_ui:\n  port: 1088\n", "# latest\nweb_ui:\n  port: 0\n"} {
			if err := store.SaveRaw([]byte(content)); err != nil {
				t.Fatal(err)
			}
			data, err := store.LoadRaw()
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != content {
				t.Fatalf("LoadRaw() = %q, want %q", data, content)
			}
		}
		entries, err := os.ReadDir(store.Dir())
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "config.yaml" {
			t.Fatalf("unexpected config directory entries: %v", entries)
		}
		info, err := os.Stat(store.Path())
		if err != nil {
			t.Fatal(err)
		}
		// Windows has no Unix permission bits: Chmod(0600) only clears the
		// read-only attribute, and a writable file reports as 0666.
		wantMode := os.FileMode(0o600)
		if runtime.GOOS == "windows" {
			wantMode = 0o666
		}
		if info.Mode().Perm() != wantMode {
			t.Fatalf("config mode = %04o, want %04o", info.Mode().Perm(), wantMode)
		}
	})
	t.Run("concurrent", func(t *testing.T) {
		store := NewStore(t.TempDir())
		const saveCount = 16
		contents := make([][]byte, saveCount)
		for index := range contents {
			contents[index] = bytes.Repeat([]byte{byte('a' + index)}, 64*1024)
		}
		if err := store.SaveRaw(contents[0]); err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var saves sync.WaitGroup
		for _, content := range contents {
			saves.Add(1)
			go func() {
				defer saves.Done()
				<-start
				if err := store.SaveRaw(content); err != nil {
					t.Errorf("concurrent SaveRaw() failed: %v", err)
				}
			}()
		}
		close(start)
		for range saveCount {
			data, err := store.LoadRaw()
			if err != nil {
				t.Errorf("concurrent LoadRaw() failed: %v", err)
				continue
			}
			matched := false
			for _, content := range contents {
				if bytes.Equal(data, content) {
					matched = true
					break
				}
			}
			if !matched {
				t.Errorf("concurrent read returned partial or mixed content (%d bytes)", len(data))
			}
		}
		saves.Wait()
		entries, err := os.ReadDir(store.Dir())
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "config.yaml" {
			t.Fatalf("unexpected config directory entries after concurrent saves: %v", entries)
		}
	})
	t.Run("rename_failure", func(t *testing.T) {
		store := NewStore(t.TempDir())
		if err := os.MkdirAll(store.Path(), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := store.SaveRaw([]byte("replacement")); err == nil {
			t.Fatal("SaveRaw() succeeded with a directory as the destination")
		}
		entries, err := os.ReadDir(store.Dir())
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "config.yaml" || !entries[0].IsDir() {
			t.Fatalf("failed save changed the destination or left temporary files: %v", entries)
		}
	})
}

func TestStoreSaveRoundTrip(t *testing.T) {
	store := NewStore(t.TempDir())
	want := &Settings{App: App{
		WebUI: config.Address{Host: "127.0.0.1", Port: 1088},
	}, Config: config.Config{
		Rules: []config.Rule{{Name: "a", Disabled: true, Listen: config.Listen{
			Host:     "::1",
			Port:     1087,
			Way:      []bridgeconfig.Node{{LB: []string{"ssh://user@host:22"}}},
			Username: "user",
			Password: "secret",
		}, Forward: config.Forward{Way: []bridgeconfig.Node{
			{LB: []string{"socks5://a:1080"}},
			{LB: []string{"http://b:8080", "cmd:ssh host nc %h %p"}},
		}}}},
		NoProxy: config.NoProxy{
			List:     []string{"localhost", "127.0.0.0/8"},
			FromEnv:  []string{"NO_PROXY"},
			FromFile: []string{"./no_proxy.txt"},
		},
	}}
	if err := store.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Load() = %#v, want %#v", got, want)
	}
	if !reflect.DeepEqual(got.Rules[0].Forward.Way[0].LB, want.Rules[0].Forward.Way[0].LB) {
		t.Fatalf("single-node LB = %v, want %v", got.Rules[0].Forward.Way[0].LB, want.Rules[0].Forward.Way[0].LB)
	}
	data, err := store.LoadRaw()
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Rules []struct {
			Listen struct {
				Way []map[string][]string `yaml:"way"`
			} `yaml:"listen"`
			Forward struct {
				Way []map[string][]string `yaml:"way"`
			} `yaml:"forward"`
		} `yaml:"rules"`
	}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		t.Fatalf("node did not marshal as a YAML mapping: %v", err)
	}
	if len(raw.Rules) == 0 || len(raw.Rules[0].Forward.Way) == 0 || !reflect.DeepEqual(raw.Rules[0].Forward.Way[0]["lb"], want.Rules[0].Forward.Way[0].LB) {
		t.Fatalf("single-LB node did not marshal as an lb list: %s", data)
	}
	if len(raw.Rules[0].Listen.Way) == 0 || !reflect.DeepEqual(raw.Rules[0].Listen.Way[0]["lb"], want.Rules[0].Listen.Way[0].LB) {
		t.Fatalf("listen node did not marshal as an lb list: %s", data)
	}
}

func TestStoreSaveForwardRoundTrip(t *testing.T) {
	for _, test := range []struct {
		name string
		yaml string
	}{
		{
			name: "port_forward",
			yaml: "rules:\n  - name: db\n    listen: {port: 15432}\n    forward: {host: 10.0.0.5, port: 5432}\n",
		},
		{
			name: "proxy",
			yaml: "rules:\n  - name: proxy\n    listen: {port: 9000}\n    forward: {way: [{lb: [socks5://host:1080]}]}\n",
		},
		{
			name: "zero_listen_and_forward",
			yaml: "rules:\n  - name: direct\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := NewStore(t.TempDir())
			if err := store.SaveRaw([]byte(test.yaml)); err != nil {
				t.Fatal(err)
			}
			conf, err := store.Load()
			if err != nil {
				t.Fatal(err)
			}
			if err := store.Save(conf); err != nil {
				t.Fatal(err)
			}
			got, err := store.Load()
			if err != nil {
				t.Fatal(err)
			}
			data, err := store.LoadRaw()
			if err != nil {
				t.Fatal(err)
			}
			var actual, want struct {
				Rules []map[string]any `yaml:"rules"`
			}
			if err := yaml.Unmarshal(data, &actual); err != nil {
				t.Fatal(err)
			}
			if err := yaml.Unmarshal([]byte(test.yaml), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(actual.Rules, want.Rules) {
				t.Fatalf("saved rules = %#v, want %#v", actual.Rules, want.Rules)
			}
			if !reflect.DeepEqual(got.Rules, conf.Rules) {
				t.Fatalf("loaded rules = %#v, want %#v", got.Rules, conf.Rules)
			}
		})
	}
}

func TestStoreSaveCapture(t *testing.T) {
	store := NewStore(t.TempDir())
	original := "# my proxies\nweb_ui: {host: 127.0.0.1, port: 1088} # the UI\nrules:\n  - name: home # at home\n    listen: {port: 1080}\n"
	if err := store.SaveRaw([]byte(original)); err != nil {
		t.Fatal(err)
	}
	load := func() (*Settings, string) {
		t.Helper()
		conf, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := store.LoadRaw()
		if err != nil {
			t.Fatal(err)
		}
		return conf, string(raw)
	}
	selected := config.Capture{Mode: config.CaptureTUN, Rule: "home"}
	if err := store.SaveCapture(selected); err != nil {
		t.Fatal(err)
	}
	conf, raw := load()
	if conf.Capture != selected || conf.WebUI.Port != 1088 || len(conf.Rules) != 1 || conf.Rules[0].Name != "home" {
		t.Fatalf("config after selecting = %+v", conf)
	}
	for _, comment := range []string{"# my proxies", "# the UI", "# at home"} {
		if !strings.Contains(raw, comment) {
			t.Fatalf("selecting dropped the comment %q: %q", comment, raw)
		}
	}
	// Selecting again replaces the section rather than adding one.
	selected = config.Capture{Mode: config.CaptureTPROXY, Rule: "home"}
	if err := store.SaveCapture(selected); err != nil {
		t.Fatal(err)
	}
	if conf, raw = load(); conf.Capture != selected || strings.Count(raw, "capture:") != 1 {
		t.Fatalf("config after reselecting = %+v, %q", conf.Capture, raw)
	}
	if err := store.SaveCapture(config.Capture{}); err != nil {
		t.Fatal(err)
	}
	if conf, raw = load(); conf.Capture != (config.Capture{}) || strings.Contains(raw, "capture") || !strings.Contains(raw, "# at home") {
		t.Fatalf("config after turning the capture off = %+v, %q", conf.Capture, raw)
	}
	// A selection the config refuses is not written.
	if err := store.SaveCapture(config.Capture{Mode: "redirect", Rule: "home"}); err == nil {
		t.Fatal("saved a capture of an unknown mode")
	}
	if _, after := load(); after != raw {
		t.Fatalf("a refused selection changed the config: %q", after)
	}
	// An empty file takes the section too.
	if err := store.SaveRaw(nil); err != nil {
		t.Fatal(err)
	}
	selected = config.Capture{Mode: config.CaptureTUN, Rule: "home"}
	if err := store.SaveCapture(selected); err != nil {
		t.Fatal(err)
	}
	if conf, _ = load(); conf.Capture != selected {
		t.Fatalf("capture saved into an empty config = %+v", conf.Capture)
	}
}

func TestStoreSaveLanguage(t *testing.T) {
	store := NewStore(t.TempDir())
	original := "# my proxies\nweb_ui: {host: 127.0.0.1, port: 1088} # the UI\nrules:\n  - name: home # at home\n    listen: {port: 1080}\n"
	if err := store.SaveRaw([]byte(original)); err != nil {
		t.Fatal(err)
	}
	load := func() (*Settings, string) {
		t.Helper()
		conf, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := store.LoadRaw()
		if err != nil {
			t.Fatal(err)
		}
		return conf, string(raw)
	}
	if err := store.SaveLanguage("zh"); err != nil {
		t.Fatal(err)
	}
	conf, raw := load()
	if conf.Language != "zh" || conf.WebUI.Port != 1088 || len(conf.Rules) != 1 {
		t.Fatalf("config after choosing Chinese = %+v", conf)
	}
	for _, comment := range []string{"# my proxies", "# the UI", "# at home"} {
		if !strings.Contains(raw, comment) {
			t.Fatalf("choosing a language dropped the comment %q: %q", comment, raw)
		}
	}
	if err := store.SaveLanguage("en"); err != nil {
		t.Fatal(err)
	}
	if conf, raw = load(); conf.Language != "en" || strings.Count(raw, "language:") != 1 {
		t.Fatalf("config after choosing English = %+v, %q", conf.Language, raw)
	}
	// A language JumpWay does not show is not written.
	if err := store.SaveLanguage("fr"); err == nil || !strings.Contains(err.Error(), "language") {
		t.Fatalf("saving an unknown language = %v, want an error naming the language", err)
	}
	if _, after := load(); after != raw {
		t.Fatalf("a refused language changed the config: %q", after)
	}
	// The system's language removes the key.
	if err := store.SaveLanguage(""); err != nil {
		t.Fatal(err)
	}
	if conf, raw = load(); conf.Language != "" || strings.Contains(raw, "language") || !strings.Contains(raw, "# at home") {
		t.Fatalf("config after following the system = %+v, %q", conf.Language, raw)
	}
}

// TestStoreMovesTheEarlierFakeIP has the fake IP of earlier configurations, dns.fake_ip, load as fake_ip, and stay so
// once a section is saved, whether alone, keeping the comments, or with the whole config.
func TestStoreMovesTheEarlierFakeIP(t *testing.T) {
	earlier := "dns: # the DNS\n  fake_ip: {enabled: true, ranges: [10.10.0.0/16]} # fake\n"
	want := func(t *testing.T, conf *Settings) {
		t.Helper()
		if want := (config.FakeIP{Enabled: true, Ranges: []string{"10.10.0.0/16"}}); !reflect.DeepEqual(conf.FakeIP, want) {
			t.Errorf("fake_ip = %+v, want %+v", conf.FakeIP, want)
		}
		if !reflect.DeepEqual(conf.DNS, config.DNS{}) {
			t.Errorf("dns = %+v, want none", conf.DNS)
		}
	}
	for _, test := range []struct {
		name string
		save func(store *Store) error
		// comments tells whether the save keeps the comments of the file.
		comments bool
	}{
		{name: "load", save: func(*Store) error { return nil }, comments: true},
		{name: "a section alone", save: func(store *Store) error { return store.SaveLanguage("zh") }, comments: true},
		{name: "the whole config", save: func(store *Store) error {
			return store.Update(func(conf *Settings) error { conf.DNS = config.DNS{Groups: []config.DNSGroup{{Name: "d"}}}; return nil })
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := NewStore(t.TempDir())
			if err := store.SaveRaw([]byte(earlier)); err != nil {
				t.Fatal(err)
			}
			if err := test.save(store); err != nil {
				t.Fatal(err)
			}
			conf, err := store.Load()
			if err != nil {
				t.Fatal(err)
			}
			conf.DNS.Groups, conf.Language = nil, ""
			want(t, conf)
			raw, err := store.LoadRaw()
			if err != nil {
				t.Fatal(err)
			}
			if test.name == "load" {
				if string(raw) != earlier {
					t.Errorf("loading changed the file: %q", raw)
				}
				return
			}
			var document yaml.Node
			if err := yaml.Unmarshal(raw, &document); err != nil {
				t.Fatal(err)
			}
			if yamlnode.Get(yamlnode.Get(document.Content[0], "dns"), "fake_ip") != nil {
				t.Errorf("the saved file keeps dns.fake_ip: %q", raw)
			}
			if test.comments && !strings.Contains(string(raw), "# fake") {
				t.Errorf("saving a section alone dropped the comment of the fake IP: %q", raw)
			}
		})
	}
}

// TestUnmarshalLeavesTheNode has a config of then load without changing the node it is decoded from.
func TestUnmarshalLeavesTheNode(t *testing.T) {
	var node yaml.Node
	if err := yaml.Unmarshal([]byte("dns: {fake_ip: {enabled: true}}\n"), &node); err != nil {
		t.Fatal(err)
	}
	before, _ := yaml.Marshal(&node)
	var conf Settings
	if err := node.Decode(&conf); err != nil {
		t.Fatal(err)
	}
	if after, _ := yaml.Marshal(&node); string(after) != string(before) {
		t.Errorf("decoding changed the node: %q, was %q", after, before)
	}
	if !conf.FakeIP.Enabled {
		t.Errorf("config = %+v, want the fake IP of dns", conf)
	}
}

func TestStoreSaveListFormat(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	original := `# my lists
lists:
  - name: ads # blocked
    sources:
      - {url: https://lists.example/ads.txt, update_interval: 12h} # a download

      # by hand
      - file: ./mine.txt
        format: auto
      - url: https://lists.example/geo.dat
        format: geosite
        options: {code: cn}
  - name: other
    sources: [{file: ./other.txt}]
  - name: more
    sources:
      - url: https://lists.example/more.txt # last
        update_interval: 12h
    entries: [more.example]
`
	if err := store.SaveRaw([]byte(original)); err != nil {
		t.Fatal(err)
	}
	sourceOf := func(list, index int) config.ListSource {
		t.Helper()
		conf, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		return conf.Lists[list].Sources[index]
	}
	download, file, geo, other, more := sourceOf(0, 0), sourceOf(0, 1), sourceOf(0, 2), sourceOf(1, 0), sourceOf(2, 0)
	for _, refused := range []struct {
		name   string
		list   string
		index  int
		source config.ListSource
	}{
		{"a list that is not", "none", 0, download},
		{"a source that is not", "ads", 3, download},
		{"a source read from elsewhere since", "ads", 0, file},
		{"a source changed since", "ads", 0, config.ListSource{URL: "https://lists.example/other.txt"}},
		{"a source that names its format", "ads", 2, geo},
	} {
		if saved, err := store.SaveListFormat(refused.list, refused.index, refused.source, lists.FormatABP); saved || err != nil {
			t.Errorf("%s: saved %v, %v, want nothing written", refused.name, saved, err)
		}
	}
	if raw, _ := store.LoadRaw(); string(raw) != original {
		t.Fatalf("what was refused changed the config: %q", raw)
	}
	for _, told := range []struct {
		list   string
		index  int
		source config.ListSource
	}{{"ads", 0, download}, {"ads", 1, file}, {"other", 0, other}, {"more", 0, more}} {
		if saved, err := store.SaveListFormat(told.list, told.index, told.source, lists.FormatABP); !saved || err != nil {
			t.Fatalf("%s source %d: saved %v, %v", told.list, told.index, saved, err)
		}
	}
	// Auto is replaced, or one line, or one entry of a mapping on one line, is added: the rest is as it was written.
	want := `# my lists
lists:
  - name: ads # blocked
    sources:
      - {url: https://lists.example/ads.txt, update_interval: 12h, format: abp} # a download

      # by hand
      - file: ./mine.txt
        format: abp
      - url: https://lists.example/geo.dat
        format: geosite
        options: {code: cn}
  - name: other
    sources: [{file: ./other.txt, format: abp}]
  - name: more
    sources:
      - url: https://lists.example/more.txt # last
        update_interval: 12h
        format: abp
    entries: [more.example]
`
	raw, _ := store.LoadRaw()
	if string(raw) != want {
		t.Errorf("config = %s, want %s", raw, want)
	}
	// Told again, the format is the source's own already.
	if saved, _ := store.SaveListFormat("ads", 0, download, lists.FormatText); saved {
		t.Error("the format of a source that names one was replaced")
	}
}

func TestStoreSaveListFormatText(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	sourceOf := func(name string, index int) config.ListSource {
		t.Helper()
		conf, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		list, _ := conf.ListNamed(name)
		return list.Sources[index]
	}
	for _, c := range []struct {
		name, config, want string
	}{
		{
			"characters of more than one byte before the value",
			"lists:\n  - name: ads # 例子\n    sources: [{url: \"https://x.example/例.txt\", format: auto}]\n",
			"lists:\n  - name: ads # 例子\n    sources: [{url: \"https://x.example/例.txt\", format: abp}]\n",
		},
		{
			"characters of more than one byte before the brace",
			"lists:\n  - name: ads # 例\n    sources: [{file: \"./规则.txt\"}]\n",
			"lists:\n  - name: ads # 例\n    sources: [{file: \"./规则.txt\", format: abp}]\n",
		},
		{
			"an escaped backslash before a closing quote",
			"lists:\n  - name: ads\n    sources: [{url: \"https://x.example/a\\\\\", update_interval: 1h}]\n",
			"lists:\n  - name: ads\n    sources: [{url: \"https://x.example/a\\\\\", update_interval: 1h, format: abp}]\n",
		},
		{
			"a brace and a quote in quotes",
			"lists:\n  - name: ads\n    sources: [{url: 'https://x.example/{''}', update_interval: 1h}]\n",
			"lists:\n  - name: ads\n    sources: [{url: 'https://x.example/{''}', update_interval: 1h, format: abp}]\n",
		},
	} {
		if err := store.SaveRaw([]byte(c.config)); err != nil {
			t.Fatal(err)
		}
		if saved, err := store.SaveListFormat("ads", 0, sourceOf("ads", 0), lists.FormatABP); !saved || err != nil {
			t.Errorf("%s: saved %v, %v", c.name, saved, err)
			continue
		}
		if raw, _ := store.LoadRaw(); string(raw) != c.want {
			t.Errorf("%s: config = %q, want %q", c.name, raw, c.want)
		}
	}

	// A file of more than one document is not written again as one, losing the others.
	several := "lists:\n  - name: ads\n    sources:\n      - url: https://x.example/a.txt\n        note: |\n          hello\n---\n# second\nfoo: 1\n"
	if err := store.SaveRaw([]byte(several)); err != nil {
		t.Fatal(err)
	}
	if saved, err := store.SaveListFormat("ads", 0, sourceOf("ads", 0), lists.FormatABP); saved || err != nil {
		t.Errorf("more than one document: saved %v, %v, want nothing written", saved, err)
	}
	if raw, _ := store.LoadRaw(); string(raw) != several {
		t.Errorf("more than one document: config = %q", raw)
	}
}

// The defaults of the downloads change nothing of the sources as the runtime has them: the format told of one is saved.
func TestStoreSaveListFormatWithAnSSHConfig(t *testing.T) {
	dir := t.TempDir()
	hosts := filepath.Join(dir, "ssh_config")
	if err := os.WriteFile(hosts, []byte("Host jump\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(dir)
	text := "ssh_config: {enabled: true, file: '" + hosts + "'}\nlists:\n  - name: ads\n    sources: [{file: ./a.txt}]\n"
	if err := store.SaveRaw([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if saved, err := store.SaveListFormat("ads", 0, config.ListSource{File: "./a.txt"}, lists.FormatABP); !saved || err != nil {
		t.Fatalf("saved %v, %v", saved, err)
	}
	if raw, _ := store.LoadRaw(); string(raw) != strings.Replace(text, "a.txt}", "a.txt, format: abp}", 1) {
		t.Errorf("config = %q", raw)
	}
}

func TestStoreSaveListFormatWithTheDefaultDownloadRule(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	const original = `defaults:
  download_rule: p
  update_interval: 12h
rules:
  - name: p
    listen: {port: 1}
lists:
  - name: ads
    sources:
      - url: https://lists.example/ads.txt
      - url: https://lists.example/direct.txt
        download_direct: true
`
	if err := store.SaveRaw([]byte(original)); err != nil {
		t.Fatal(err)
	}
	conf, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	configured := conf.Lists[0].Sources
	if len(configured) != 2 {
		t.Fatalf("sources = %+v, want two", configured)
	}
	for index, source := range configured {
		if saved, err := store.SaveListFormat("ads", index, source, lists.FormatABP); !saved || err != nil {
			t.Fatalf("source %d: saved %v, %v", index, saved, err)
		}
	}
	want := `defaults:
  download_rule: p
  update_interval: 12h
rules:
  - name: p
    listen: {port: 1}
lists:
  - name: ads
    sources:
      - url: https://lists.example/ads.txt
        format: abp
      - url: https://lists.example/direct.txt
        download_direct: true
        format: abp
`
	if raw, _ := store.LoadRaw(); string(raw) != want {
		t.Errorf("config = %s, want %s", raw, want)
	}
}

// TestLoadAppReadsWhatLoadRefuses has what the app starts with read of a file with an error elsewhere, and be that of the
// default config where it cannot be.
func TestLoadAppReadsWhatLoadRefuses(t *testing.T) {
	byDefault := config.Address{Host: "127.0.0.1", Port: 1088}
	mine := config.Address{Host: "0.0.0.0", Port: 8080}
	for _, test := range []struct {
		name, text string
		want       config.Address
		tray       bool
	}{
		{"a good one", "web_ui: {host: 0.0.0.0, port: 8080}\ntray: false\n", mine, false},
		{"a wrong type", "rules: 1\nweb_ui: {host: 0.0.0.0, port: 8080}\n", mine, true},
		{"no YAML before", "rules: [\nweb_ui:\n  host: 0.0.0.0\n\n# mine\n  port: 8080\ntray: false\n", mine, false},
		{"no YAML after, of Windows", "web_ui:\r\n  host: 0.0.0.0\r\n\r\n  port: 8080\r\nrules:\r\n  a: b: c\r\n", mine, true},
		{"a key twice", "web_ui: {host: 0.0.0.0, port: 8080}\nrules: []\nrules: []\n", mine, true},
		{"none", "rules: [\n", byDefault, true},
		{"none of its own", "rules:\n  web_ui: {port: 1}\n  a: b: c\n", byDefault, true},
		{"no address", "web_ui: [\n", byDefault, true},
		{"no port", "web_ui: {host: 0.0.0.0, port: 80800}\ntray: maybe\n", byDefault, true},
		{"no mapping", "- a\n", byDefault, true},
	} {
		store := NewStore(t.TempDir())
		if err := store.SaveRaw([]byte(test.text)); err != nil {
			t.Fatal(err)
		}
		if app := store.LoadApp(); app.WebUI != test.want || app.ShowTray() != test.tray {
			t.Errorf("%s: %+v, tray %v; want %+v, %v", test.name, app.WebUI, app.ShowTray(), test.want, test.tray)
		}
	}
	if app := NewStore(t.TempDir()).LoadApp(); app.WebUI != byDefault {
		t.Errorf("without a file: %+v", app.WebUI)
	}
}
