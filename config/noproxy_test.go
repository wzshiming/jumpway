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
	"strings"
	"sync/atomic"
	"testing"
	"time"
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

func TestNoProxyDownloadIsBounded(t *testing.T) {
	for _, scenario := range []struct {
		name  string
		serve func(http.ResponseWriter, <-chan struct{})
	}{
		// Headers, and then a body that never ends: a reload must not wait for it.
		{"stalled", func(writer http.ResponseWriter, done <-chan struct{}) {
			io.WriteString(writer, "stalled.example\n")
			writer.(http.Flusher).Flush()
			<-done
		}},
		{"too long", func(writer http.ResponseWriter, _ <-chan struct{}) {
			io.WriteString(writer, "long.example\n"+strings.Repeat("x", 2048))
		}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			before, beforeSize := fetchTimeout, maxSourceSize
			fetchTimeout, maxSourceSize = 200*time.Millisecond, 1024
			t.Cleanup(func() { fetchTimeout, maxSourceSize = before, beforeSize })
			done := make(chan struct{})
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				requests.Add(1)
				scenario.serve(writer, done)
			}))
			t.Cleanup(server.Close)
			t.Cleanup(func() { close(done) })
			noProxy := NoProxy{List: []string{"inline.example"}, FromFile: []string{server.URL + "/no_proxy.txt"}}
			dir := t.TempDir()
			for attempt := 1; attempt <= 2; attempt++ {
				start := time.Now()
				got := noProxy.GetList(dir)
				if took := time.Since(start); took > 5*time.Second {
					t.Fatalf("GetList took %v, want it bounded by the fetch timeout", took)
				}
				// What the source held before it failed is not taken, as a cut list is not the list.
				if !slices.Equal(got, []string{"inline.example"}) {
					t.Fatalf("GetList = %v, want the inline entries alone", got)
				}
				// A failed download is not cached: the next reload tries again.
				if requests.Load() != int32(attempt) {
					t.Fatalf("after GetList %d: requests = %d, want %d", attempt, requests.Load(), attempt)
				}
			}
		})
	}
}
