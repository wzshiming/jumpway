package translate

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/wzshiming/bored"
	"github.com/wzshiming/jumpway/settings/config"
)

// TestNoProxyIsReadUnderTheConfigDirectory reads the section as translated by bored: a file with "~" is under the home
// directory, one with "." or a bare name under the config directory, and a download from what was kept of it.
func TestNoProxyIsReadUnderTheConfigDirectory(t *testing.T) {
	home, dir, url := t.TempDir(), t.TempDir(), "https://example.com/no_proxy"
	write := func(file, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(home, "home.txt"), "home.example\n")
	write(filepath.Join(dir, "dot.txt"), "dot.example\n")
	write(filepath.Join(dir, "bare.txt"), "bare.example\n")
	write(bored.CacheFile(bored.NoProxyCacheDir(dir), url), "remote.example\n")
	conf := &config.Config{NoProxy: config.NoProxy{List: []string{"inline.example"}, FromEnv: []string{"NO_PROXY"},
		FromFile: []string{"~/home.txt", "./dot.txt", "bare.txt", url, "./missing.txt"}}}
	options := Options{ConfigDir: dir, Home: home, Getenv: func(string) string { return "env.example" }}
	var missing []string
	got := bored.NoProxyList(NoProxy(conf, options), dir, func(_ error, file string, _ int) { missing = append(missing, file) })
	want := []string{"bare.example", "dot.example", "env.example", "home.example", "inline.example", "remote.example"}
	if !slices.Equal(got, want) || len(missing) != 1 {
		t.Errorf("NoProxyList = %v with %v unread, want %v and the missing file", got, missing, want)
	}
}
