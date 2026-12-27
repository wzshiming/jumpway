package supervisor

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/permuteproxy"

	"github.com/wzshiming/jumpway/log"
)

// privateJob is a job of the privileged service for text, the generated configuration, whose directory it returns.
func privateJob(t *testing.T, text string) (*job, string) {
	t.Helper()
	log.DisableAlerts()
	dir, home := t.TempDir(), t.TempDir()
	path := savedPath(dir)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	j := &job{path: path, private: t.TempDir(), task: task{ID: "a", Elevated: true, Dir: dir, File: beside(path, generatedFile)}}
	j.files = copies{dir: filepath.Join(j.private, "files"), base: dir, home: home, workDir: filepath.Join(home, "work")}
	generate(t, j, text)
	return j, dir
}

func generate(t *testing.T, j *job, text string) {
	t.Helper()
	if err := os.WriteFile(j.File, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// took has j apply its configuration, and returns the one the runtime is given, nil for one refused.
func took(t *testing.T, j *job) (*boredconfig.Config, result) {
	t.Helper()
	var conf *boredconfig.Config
	r, _ := j.apply(func(*boredconfig.Config) (err error) {
		conf, err = boredconfig.Load(filepath.Join(j.private, generatedFile))
		return err
	})
	told, err := readResult(j.path)
	if err != nil || told.Config != r.Config || told.Refused != (conf == nil) {
		t.Errorf("the result is %+v, %v, want %+v", told, err, r)
	}
	return conf, r
}

func put(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func content(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Error(err)
	}
	return string(data)
}

func TestTheFilesOfTheConfigurationAreCopied(t *testing.T) {
	j, dir := privateJob(t, "")
	absolute := filepath.ToSlash(put(t, filepath.Join(t.TempDir(), "a list:1 &.txt"), "||a.example^\n"))
	put(t, filepath.Join(dir, "lists", "b.txt"), "||b.example^\n")
	put(t, filepath.Join(j.files.home, "c.txt"), "||c.example^\n")
	put(t, filepath.Join(dir, "hosts"), "192.0.2.1 a.example\n")
	put(t, filepath.Join(dir, "none"), "d.example\n")
	put(t, filepath.Join(j.files.home, "key"), "a key")
	put(t, filepath.Join(j.files.home, "work", "ca"), "a ca")
	generate(t, j, `
lists:
- name: a
  sources:
  - {file: `+strconv.Quote(absolute)+`, format: abp}
  - {file: ./lists/b.txt, format: abp}
  - {file: ~/c.txt, format: abp}
dns:
  resolvers:
  - name: r
    hosts_files: [{file: ./hosts}]
    servers: [udp://192.0.2.53]
no_proxy:
  from_file: [./none, "https://example.com/none"]
ways:
- name: w
  hops: [[s]]
servers:
- name: s
  urls:
  - "ssh://u:p%3F@192.0.2.1:22?identity%5Ffile=~/key&hostkey_file=~/gone"
  - "https://192.0.2.1:443?tls_ca_file=ca"
`)
	conf, r := took(t, j)
	if conf == nil {
		t.Fatalf("refused: %s", r.Error)
	}
	sources := conf.Lists[0].Sources
	for i, want := range []string{"||a.example^\n", "||b.example^\n", "||c.example^\n"} {
		if got := content(t, sources[i].File); got != want || filepath.Dir(sources[i].File) != j.files.dir {
			t.Errorf("source %d is %s with %q, want %q", i, sources[i].File, got, want)
		}
	}
	if got := content(t, conf.DNS.Resolvers[0].HostsFiles[0].File); got != "192.0.2.1 a.example\n" {
		t.Errorf("the hosts file has %q", got)
	}
	if path, local, err := noProxyFile(conf.NoProxy.FromFile[0]); err != nil || !local || content(t, filepath.FromSlash(path)) != "d.example\n" {
		t.Errorf("no_proxy.from_file = %q", conf.NoProxy.FromFile)
	}
	if conf.NoProxy.FromFile[1] != "https://example.com/none" {
		t.Errorf("no_proxy.from_file = %q", conf.NoProxy.FromFile)
	}
	options := func(i int) map[string]string {
		chain, err := permuteproxy.ParseURI(conf.Servers[0].URLs[i])
		if err != nil {
			t.Fatal(err)
		}
		all := map[string]string{}
		for _, layer := range chain.Layers {
			for name, value := range layer.Options {
				all[name] = value
			}
		}
		return all
	}
	ssh := options(0)
	if content(t, ssh["identity_file"]) != "a key" || content(t, options(1)["tls_ca_file"]) != "a ca" {
		t.Errorf("the servers are %q", conf.Servers[0].URLs)
	}
	// One that is not there is none to refuse the configuration for: the user is told of it by its name.
	gone := filepath.Join(j.files.home, "gone")
	if _, err := os.Stat(ssh["hostkey_file"]); !os.IsNotExist(err) || !strings.Contains(r.Error, gone) || strings.Contains(r.Error, j.private) {
		t.Errorf("hostkey_file = %q, %v; error %q", ssh["hostkey_file"], err, r.Error)
	}

	// What the runtime tells of the copies is told of the files.
	if got, want := restore(r.Files, "open "+sources[0].File+": gone"), "open "+absolute+": gone"; got != want {
		t.Errorf("restored %q, want %q", got, want)
	}
	if got := restore(r.Files, conf.Servers[0].URLs[1]); got != "https://192.0.2.1:443?tls_ca_file=ca" {
		t.Errorf("restored %q", got)
	}

	// A copy that is still right stays, one that is not changes, and one nothing names goes.
	old := time.Now().Add(-time.Hour)
	for _, source := range sources {
		if err := os.Chtimes(source.File, old, old); err != nil {
			t.Fatal(err)
		}
	}
	put(t, filepath.Join(dir, "lists", "b.txt"), "||bb.example^\n")
	generate(t, j, `lists: [{name: a, sources: [{file: `+strconv.Quote(absolute)+`, format: abp}, {file: ./lists/b.txt, format: abp}]}]`)
	if conf, r = took(t, j); conf == nil || r.Error != "" {
		t.Fatalf("told %+v", r)
	}
	if info, err := os.Stat(sources[0].File); err != nil || time.Since(info.ModTime()) < time.Minute {
		t.Errorf("the copy of a file that did not change was written again: %v", err)
	}
	if got := content(t, sources[1].File); got != "||bb.example^\n" {
		t.Errorf("the copy of a file that changed has %q", got)
	}
	if files, _ := os.ReadDir(j.files.dir); len(files) != 2 {
		t.Errorf("%d copies are left, want 2", len(files))
	}
}

// TestChangedFilesAreCopiedAgain has the runtime find a file changed without being told, and keep one that is gone.
func TestChangedFilesAreCopiedAgain(t *testing.T) {
	j, dir := privateJob(t, "lists: [{name: a, sources: [{file: ./list, format: text}, {file: ./gone, format: text}]}]")
	list, gone := put(t, filepath.Join(dir, "list"), "a.example"), put(t, filepath.Join(dir, "gone"), "b.example")
	conf, r := took(t, j)
	if conf == nil {
		t.Fatal(r.Error)
	}
	left := j.files.left
	put(t, list, "a.example\nmore.example")
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	j.files.again()
	for i, want := range []string{"a.example\nmore.example", "b.example"} {
		if got := content(t, conf.Lists[0].Sources[i].File); got != want {
			t.Errorf("copy %d has %q, want %q", i, got, want)
		}
	}
	if want := left - int64(len("\nmore.example")); j.files.left != want {
		t.Errorf("%d bytes left, want %d", j.files.left, want)
	}
}

// init registers a layer as a later permuteproxy may have, with options that name files.
func init() {
	permuteproxy.RegisterLayer("future", permuteproxy.LayerSpec{
		Requires: permuteproxy.Stream, Provides: permuteproxy.Stream, OptionKeys: []string{"new_file", "new_dir"},
		NewAdapter: func(permuteproxy.Options) (*permuteproxy.AdapterFuncs, error) { return nil, os.ErrInvalid },
	})
}

func TestWhatThePrivilegedServiceRefuses(t *testing.T) {
	way := func(hop string) string {
		return "ways: [{name: w, hops: [[" + strconv.Quote(hop) + "]]}]\n"
	}
	const listening = "proxies: [{name: p, listen: '127.0.0.1:0', listen_way: w}]\n"
	for _, test := range []struct{ name, text, want string }{
		{"ssh_config", "ssh_config: {enabled: true}", "ssh_config"},
		{"the file of ssh_config", "ssh_config: {file: /etc/shadow}", "ssh_config"},
		{"no_proxy of the environment", "no_proxy: {from_env: [NO_PROXY]}", "from_env"},
		{"a URL that is none", way("socks5://192.0.2.1:1080 %zz"), "ways[w]"},
		{"a URL without a scheme", way("a/b:1"), "ways[w]"},
		{"listening by ACME", way("https://192.0.2.1:443?tls_acme_cache_dir=/etc") + listening, "tls_acme"},
		{"listening by ACME, escaped", way("https://192.0.2.1:443?tls%5Facme_host=a.example") + listening, "tls_acme"},
		{"listening by ACME of a server", way("s") + listening + "servers: [{name: s, urls: ['https://192.0.2.1:443?tls_acme_host=a.example']}]", "tls_acme"},
		{"an unknown file", way("http+future://192.0.2.1:443?new_file=/etc/shadow"), "new_file"},
		{"an unknown directory", way("http+future://192.0.2.1:443?new%5Fdir=/etc"), "new_dir"},
		{"listening by cmd-nc-unix", way("cmd-nc-unix:///x") + listening, "cmd-nc-unix"},
		{"not a configuration", "proxies: 1", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			j, _ := privateJob(t, test.text)
			conf, r := took(t, j)
			if conf != nil || !r.Refused || !r.Down || !strings.Contains(r.Error, test.want) {
				t.Errorf("told %+v, want it refused for %q", r, test.want)
			}
			if _, err := os.Stat(filepath.Join(j.private, generatedFile)); !os.IsNotExist(err) {
				t.Errorf("the runtime is given a configuration: %v", err)
			}
		})
	}
}

// TestWhatIsNotUsedIsLeftOut has the configuration run without what the runtime would not use, none of which it is given.
func TestWhatIsNotUsedIsLeftOut(t *testing.T) {
	j, dir := privateJob(t, `
no_proxy:
  from_file: ['ftp://a.example/x', ./none, '/a%zz']
proxies:
- {name: "on", listen: '127.0.0.1:0', forward_way: w}
- {name: "off", enabled: false, listen: '127.0.0.1:0', listen_way: w}
ways:
- name: w
  hops: [['vmess://u:secret@h:1?identity_file=/etc/shadow', 'socks5://192.0.2.1:1080'], [s]]
servers:
- name: s
  urls: ['https://192.0.2.1:443?tls_acme_host=a.example&tls_server_name=b.example&tls%5Facme_cache_dir=/etc']
- name: unused
  urls: ['socks5://h:1080?udp_relay=auto&tls_acme_host=a.example', 'https://192.0.2.1:443?new_file=/etc/shadow', 'socks5://h:1080?%zz=1']
- name: same
  urls: ['https://h:1?tls_acme_host=a', 'https://h:1?tls_acme_host=b', 'https://h:2?tls_ca_file=ca', 'https://h:2?tls_ca_file=./ca']
`)
	ca := put(t, filepath.Join(j.files.home, "work", "ca"), "a certificate")
	put(t, filepath.Join(dir, "none"), "d.example\n")
	conf, r := took(t, j)
	if conf == nil || r.Error != "" {
		t.Fatalf("told %+v", r)
	}
	if len(conf.NoProxy.FromFile) != 1 {
		t.Fatalf("no_proxy.from_file = %q, want the copy alone", conf.NoProxy.FromFile)
	}
	if copied, err := url.PathUnescape(conf.NoProxy.FromFile[0]); err != nil || filepath.Dir(filepath.FromSlash(copied)) != j.files.dir {
		t.Errorf("no_proxy.from_file = %q, want the copy alone", conf.NoProxy.FromFile)
	}
	given := content(t, filepath.Join(j.private, generatedFile))
	for _, left := range []string{"vmess", "secret", "shadow", "acme", "/etc", "ftp", "udp_relay", "zz"} {
		if strings.Contains(given, left) {
			t.Errorf("the runtime is given %q:\n%s", left, given)
		}
	}
	if want := "https://192.0.2.1:443?tls_server_name=b.example"; conf.Servers[0].URLs[0] != want {
		t.Errorf("the server is %q, want %q", conf.Servers[0].URLs[0], want)
	}

	// The hop has as many URLs as before, one of which fails as it would have, told by its own name.
	hop := conf.Ways[0].Hops[0]
	if len(hop) != 2 || hop[1] != "socks5://192.0.2.1:1080" {
		t.Fatalf("the hop is %q", hop)
	}
	if got := restore(r.Files, hop[0]); got != "vmess://u:xxxxx@h:1?identity_file=/etc/shadow" {
		t.Errorf("the hop is told of as %q", got)
	}
	_, want := permuteproxy.ParseURI("vmess://u:secret@h:1?identity_file=/etc/shadow")
	if _, err := permuteproxy.ParseURI(hop[0]); err == nil || restore(r.Files, err.Error()) != want.Error() {
		t.Errorf("the hop fails with %v, want %v", err, want)
	}

	// Those that are the same without it, or name the same file, are one.
	same := conf.Servers[2].URLs
	if len(same) != 2 || same[0] != "https://h:1?" {
		t.Fatalf("the hop is %q", same)
	}
	query, found := strings.CutPrefix(same[1], "https://h:2?tls_ca_file=")
	if file, err := url.QueryUnescape(query); !found || err != nil || file != j.files.made[ca] {
		t.Errorf("the hop is %q, want the copy %q", same[1], j.files.made[ca])
	}
	// None of it passes as it is.
	for _, conf := range []*boredconfig.Config{
		{NoProxy: boredconfig.NoProxy{FromFile: []string{"ftp://a.example/x"}}},
		{Servers: []boredconfig.Server{{Name: "s", URLs: boredconfig.Hop{"vmess://h:1"}}}},
		{Servers: []boredconfig.Server{{Name: "s", URLs: boredconfig.Hop{"https://h:1?tls_acme_host=a"}}}},
	} {
		if err := Refuse(conf); err != nil {
			t.Errorf("Refuse(%+v) = %v", conf, err)
		}
		if checkFiles(conf, j.files.dir) == nil {
			t.Errorf("%+v is given to the runtime as it is", conf)
		}
	}
}

// TestListeningByCmdNcUnixIsRefused has the way to listen by refused that removes a file, itself or by a server, and the
// one to dial by not.
func TestListeningByCmdNcUnixIsRefused(t *testing.T) {
	const url = "cmd-nc-unix:///tmp/x"
	if chain, err := permuteproxy.ParseURI(url); err != nil || chain.Endpoint.Network != "cmd-nc-unix" {
		t.Fatalf("%s = %+v, %v", url, chain, err)
	}
	conf := func(listenWay, way string, hop string) *boredconfig.Config {
		return &boredconfig.Config{
			Proxies: []boredconfig.Proxy{{Name: "p", ListenWay: listenWay, ForwardWay: way}},
			Ways:    []boredconfig.Way{{Name: "w", Hops: []boredconfig.Hop{{hop}}}},
			Servers: []boredconfig.Server{{Name: "s", URLs: boredconfig.Hop{url}}},
		}
	}
	for _, hop := range []string{url, "s"} {
		if err := Refuse(conf("w", "", hop)); err == nil || !strings.Contains(err.Error(), "cmd-nc-unix") {
			t.Errorf("listening by %s = %v", hop, err)
		}
		if err := Refuse(conf("", "w", hop)); err != nil {
			t.Errorf("dialling by %s = %v", hop, err)
		}
	}
	off, listening := false, conf("w", "", url)
	listening.Proxies[0].Enabled = &off
	if err := Refuse(listening); err != nil {
		t.Errorf("listening by a proxy that is off = %v", err)
	}
}

// TestTheRefusalOfBored pins what tells a configuration bored refuses from one of which something did not start.
func TestTheRefusalOfBored(t *testing.T) {
	file := put(t, filepath.Join(t.TempDir(), "config.yaml"), "proxies: [{name: p, listen: '127.0.0.1:0', forward_way: none}]")
	if r, err := bored.Start(bored.Options{Dir: t.TempDir(), Config: file}); err == nil || !strings.HasPrefix(err.Error(), refused) {
		if r != nil {
			r.Stop()
		}
		t.Errorf("Start = %v, want it to begin with %q", err, refused)
	}
}

// TestTheFileOptionsOfPermuteproxyAreKnown finds the options of proxy URLs in the sources of what serves them: one that
// names a file is copied, or refused by the end of its name.
func TestTheFileOptionsOfPermuteproxyAreKnown(t *testing.T) {
	var dirs []string
	for _, module := range []string{"github.com/wzshiming/permuteproxy", "github.com/wzshiming/sshproxy"} {
		out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", module).Output()
		if err != nil {
			t.Skipf("no sources of %s: %v", module, err)
		}
		dirs = append(dirs, strings.TrimSpace(string(out)))
	}
	found := map[string]bool{}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
			if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(n ast.Node) bool {
				if text, ok := n.(*ast.BasicLit); ok && text.Kind == token.STRING {
					name, _ := strconv.Unquote(text.Value)
					if strings.Trim(name, "abcdefghijklmnopqrstuvwxyz_") == "" && strings.Contains(name, "_") {
						for _, word := range []string{"file", "dir", "path", "folder", "socket"} {
							if slices.Contains(strings.Split(name, "_"), word) {
								found[name] = true
							}
						}
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, option := range fileOptions {
		if !found[option] {
			t.Errorf("%s is no option any more", option)
		}
	}
	// Those that name one in the home_dir, which is refused.
	for _, option := range []string{"ssh_dir_name", "authorized_file_name", "permissions_file_name", "permissions_file_update_period"} {
		delete(found, option)
	}
	for option := range found {
		if !slices.Contains(fileOptions, option) && !namesFile(option) {
			t.Errorf("%s may name a file, and is not refused", option)
		}
	}
}

func TestSeedTakesOverWhatIsNotThere(t *testing.T) {
	dir, private := t.TempDir(), t.TempDir()
	put(t, filepath.Join(dir, hostKey), "the key")
	put(t, filepath.Join(dir, "cache", "lists", "a"), "a list")
	put(t, filepath.Join(dir, "cache", "other", "b"), "another")
	seed(nil, dir, private)
	if content(t, filepath.Join(private, hostKey)) != "the key" || content(t, filepath.Join(private, "cache", "lists", "a")) != "a list" {
		t.Error("the runtime with administrator privileges begins without the files")
	}
	if _, err := os.Stat(filepath.Join(private, "cache", "other")); !os.IsNotExist(err) {
		t.Errorf("cache/other is taken over: %v", err)
	}
	put(t, filepath.Join(dir, hostKey), "another key")
	put(t, filepath.Join(dir, "cache", "lists", "a"), "another list")
	seed(nil, dir, private)
	if content(t, filepath.Join(private, hostKey)) != "the key" || content(t, filepath.Join(private, "cache", "lists", "a")) != "a list" {
		t.Error("its own files are replaced")
	}
}

func TestAFileThatIsNoneIsNotRead(t *testing.T) {
	dir := t.TempDir()
	if _, err := readFile(nil, dir, 10); err == nil {
		t.Error("a directory is read")
	}
	long := put(t, filepath.Join(dir, "long"), "0123456789a")
	if _, err := readFile(nil, long, 10); err == nil {
		t.Error("a file longer than the bound is read")
	}
	if data, err := readFile(nil, long, 11); err != nil || len(data) != 11 {
		t.Errorf("readFile = %q, %v", data, err)
	}
	if runtime.GOOS == "windows" {
		if _, err := readFile(nil, `\\.\NUL`, 10); err == nil {
			t.Error("a device is read")
		}
	}
}
