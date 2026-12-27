package config

import (
	"github.com/wzshiming/bored"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"testing"
)

func TestNoProxyGetListFromFiles(t *testing.T) {
	home := t.TempDir()
	homeEnv := "HOME"
	if runtime.GOOS == "windows" {
		homeEnv = "USERPROFILE"
	}
	t.Setenv(homeEnv, home)
	if err := os.WriteFile(filepath.Join(home, "no_proxy.txt"), []byte("home.example\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, hostname := range []string{"first.example", "second.example"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "no_proxy.txt"), []byte(hostname+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		noProxy := NoProxy{FromFile: []string{"./no_proxy.txt", "~/no_proxy.txt"}}
		want := []string{"home.example", hostname}
		slices.Sort(want)
		if got := noProxy.GetList(dir); !reflect.DeepEqual(got, want) {
			t.Fatalf("GetList(%q) = %v, want %v", dir, got, want)
		}
		// Without the dot it is the same file, whatever the working directory.
		if got := (&NoProxy{FromFile: []string{"no_proxy.txt"}}).GetList(dir); !reflect.DeepEqual(got, []string{hostname}) {
			t.Fatalf("GetList(%q) of a bare name = %v, want %s", dir, got, hostname)
		}
	}
}

// A URL is read from what it was downloaded into, by nothing here, and skipped until then.
func TestNoProxyGetListOfDownloads(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the URL was requested")
	}))
	defer server.Close()
	url, dir := server.URL+"/no_proxy.txt", t.TempDir()
	noProxy := NoProxy{List: []string{"inline.example"}, FromFile: []string{url, "./missing.txt"}}
	if got := noProxy.URLs(); !slices.Equal(got, []string{url}) || len(noProxy.FromFile) != 2 {
		t.Fatalf("URLs = %v", got)
	}
	if got := noProxy.GetList(dir); !slices.Equal(got, []string{"inline.example"}) {
		t.Fatalf("GetList before the download = %v", got)
	}
	file := bored.CacheFile(NoProxyCacheDir(dir), url)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("remote.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := noProxy.GetList(dir); !slices.Equal(got, []string{"inline.example", "remote.example"}) {
		t.Fatalf("GetList = %v", got)
	}
}
