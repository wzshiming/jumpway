package config

import (
	"io"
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
	}
}

func TestNoProxyHTTPCacheIsolation(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		io.WriteString(writer, "cached.example\n")
	}))
	t.Cleanup(server.Close)
	noProxy := NoProxy{FromFile: []string{server.URL + "/no_proxy.txt"}}
	dirs := []string{t.TempDir(), t.TempDir()}
	for _, dir := range dirs {
		if got := noProxy.GetList(dir); !slices.Equal(got, []string{"cached.example"}) {
			t.Fatalf("GetList(%q) = %v, want [cached.example]", dir, got)
		}
	}
	server.Close()
	if requests != len(dirs) {
		t.Fatalf("HTTP requests = %d, want %d independent cache fills", requests, len(dirs))
	}
	for _, dir := range dirs {
		if got := noProxy.GetList(dir); !slices.Equal(got, []string{"cached.example"}) {
			t.Fatalf("cached GetList(%q) = %v, want [cached.example]", dir, got)
		}
	}
}
