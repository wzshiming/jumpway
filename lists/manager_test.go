package lists

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// counted registers a format of name that reads as FormatText does, and returns how many contents it read.
func counted(t *testing.T, name string) *atomic.Int32 {
	t.Helper()
	var reads atomic.Int32
	register(t, Format{Name: name, New: func(Options) (Decoder, error) {
		return func(r io.Reader, b *Builder) error {
			reads.Add(1)
			return decodeText(r, b)
		}, nil
	}})
	return &reads
}

// A Configure that reads a file slowly holds no Get up: the lists answer as they were until it returns.
func TestManagerGetDuringConfigure(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	register(t, Format{Name: "test_slow", New: func(Options) (Decoder, error) {
		return func(r io.Reader, b *Builder) error {
			entered <- struct{}{}
			<-release
			return decodeText(r, b)
		}, nil
	}})
	dir := t.TempDir()
	file := filepath.Join(dir, "slow.txt")
	if err := os.WriteFile(file, []byte("slow.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := New(nil, nil)
	defer m.Close()
	// Before Close, which waits for Configure, when the test fails.
	var releasing sync.Once
	defer releasing.Do(func() { close(release) })
	m.Configure(dir, asLists(map[string]legacy{
		"kept":    {Entries: []string{"kept.example"}},
		"changed": {Entries: []string{"before.example"}},
	}))
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.Configure(dir, asLists(map[string]legacy{
			"kept":    {Entries: []string{"kept.example"}},
			"changed": {Entries: []string{"after.example"}},
			"slow":    {File: file, Format: "test_slow"},
		}))
	}()
	<-entered
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		for range 100 {
			_ = m.Get("kept")
			_ = m.Status()
		}
	}()
	select {
	case <-answered:
	case <-time.After(5 * time.Second):
		t.Fatal("Get waited for a Configure that reads a file")
	}
	if !has(m.Get("kept"), "kept.example") || !has(m.Get("changed"), "before.example") || m.Get("slow") != nil {
		t.Fatal("the lists are not those of before while Configure reads")
	}
	releasing.Do(func() { close(release) })
	<-done
	if !has(m.Get("changed"), "after.example") || has(m.Get("changed"), "before.example") || !has(m.Get("slow"), "slow.example") {
		t.Fatal("the lists are not those of the config once Configure returned")
	}
}

// A file that did not change since it was read is not read again by a Configure, but by Refresh, and is read again
// once it changes.
func TestManagerReadsAFileOnceUnchanged(t *testing.T) {
	reads := counted(t, "test_counted")
	dir := t.TempDir()
	file := filepath.Join(dir, "corp.txt")
	if err := os.WriteFile(file, []byte("corp.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var logged atomic.Int32
	m := New(nil, func(string, int, SourceStatus) { logged.Add(1) })
	defer m.Close()
	config := asLists(map[string]legacy{"corp": {File: file, Format: "test_counted"}})
	m.Configure(dir, config)
	updated := statusOf(t, m, "corp").Updated
	m.Configure(dir, config)
	m.Configure(dir, config)
	if got := reads.Load(); got != 1 {
		t.Fatalf("the file was read %d times by three Configures, want once", got)
	}
	if status := statusOf(t, m, "corp"); status.Entries != 1 || status.Error != "" || !status.Updated.Equal(updated) {
		t.Fatalf("status of a file not read again = %+v, want that of its read", status)
	}
	if got := logged.Load(); got != 1 {
		t.Fatalf("logged %d loads, want the one read", got)
	}

	if err := m.Refresh("corp"); err != nil {
		t.Fatal(err)
	}
	if got := reads.Load(); got != 2 {
		t.Fatalf("Refresh read the file %d times in all, want it read again", got-1)
	}

	// Of the same size, but changed later.
	if err := os.WriteFile(file, []byte("corp.exampl2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(file, later, later); err != nil {
		t.Fatal(err)
	}
	m.Configure(dir, config)
	if got := reads.Load(); got != 3 || !has(m.Get("corp"), "corp.exampl2") {
		t.Fatalf("a changed file was not read again: %d reads", got)
	}

	// A file that could not be read is tried again.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	m.Configure(dir, config)
	if err := os.WriteFile(file, []byte("back.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.Configure(dir, config)
	if !has(m.Get("corp"), "back.example") || statusOf(t, m, "corp").Error != "" {
		t.Fatal("a file back after it could not be read is not read again")
	}
}

// validatingServer serves body with the validators of version, and answers 304 to a request whose validators are
// those of the version it holds. Each validator is sent only when its field is set.
type validatingServer struct {
	etag, lastModified bool

	mu      sync.Mutex
	body    string
	version int
	full    int
	not     int
	asked   []string
}

func (v *validatingServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	defer v.mu.Unlock()
	etag := fmt.Sprintf(`"v%d"`, v.version)
	modified := time.Date(2026, 1, 1, 0, 0, v.version, 0, time.UTC).Format(http.TimeFormat)
	v.asked = append(v.asked, r.Header.Get("If-None-Match")+"|"+r.Header.Get("If-Modified-Since"))
	if v.etag {
		w.Header().Set("ETag", etag)
	}
	if v.lastModified {
		w.Header().Set("Last-Modified", modified)
	}
	if v.etag && r.Header.Get("If-None-Match") == etag || !v.etag && v.lastModified && r.Header.Get("If-Modified-Since") == modified {
		v.not++
		w.WriteHeader(http.StatusNotModified)
		return
	}
	v.full++
	fmt.Fprint(w, v.body)
}

// set makes the server hold body as a new version.
func (v *validatingServer) set(body string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.body = body
	v.version++
}

// counts returns how many full answers and how many 304 the server made, and the validators of the last request.
func (v *validatingServer) counts() (full, not int, last string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.asked) != 0 {
		last = v.asked[len(v.asked)-1]
	}
	return v.full, v.not, last
}

// A download asks its server whether it changed since the one kept, by its ETag or its Last-Modified: one that did not
// is not read again, and the time of its cache and its status are those of the answer.
func TestManagerConditionalDownloads(t *testing.T) {
	for _, tc := range []struct {
		name               string
		etag, lastModified bool
		want               string
	}{
		{"etag", true, false, `"v1"|`},
		{"last-modified", false, true, "|Thu, 01 Jan 2026 00:00:01 GMT"},
		{"both", true, true, `"v1"|Thu, 01 Jan 2026 00:00:01 GMT`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reads := counted(t, "test_counted_"+strings.ReplaceAll(tc.name, "-", "_"))
			server := &validatingServer{etag: tc.etag, lastModified: tc.lastModified}
			server.set("first.example\n")
			ts := httptest.NewServer(server)
			defer ts.Close()
			dir := t.TempDir()
			config := asLists(map[string]legacy{"remote": {URL: ts.URL + "/list.txt", Format: "test_counted_" + strings.ReplaceAll(tc.name, "-", "_")}})

			m := New(ts.Client(), nil)
			m.Configure(dir, config)
			eventually(t, "the download", func() bool { return has(m.Get("remote"), "first.example") })
			eventually(t, "the end of the download", func() bool { return !statusOf(t, m, "remote").Loading })
			caches, _ := filepath.Glob(filepath.Join(dir, "*.meta"))
			if len(caches) != 1 {
				t.Fatalf("validators kept: %v, want one file", caches)
			}
			cache := strings.TrimSuffix(caches[0], ".meta")
			before := statusOf(t, m, "remote").Updated

			// Asked again, it did not change.
			if err := m.Refresh("remote"); err != nil {
				t.Fatal(err)
			}
			eventually(t, "the answer", func() bool { _, not, _ := server.counts(); return not == 1 })
			eventually(t, "the end of the refresh", func() bool { return !statusOf(t, m, "remote").Loading })
			if _, _, last := server.counts(); last != tc.want {
				t.Fatalf("validators asked = %q, want %q", last, tc.want)
			}
			status := statusOf(t, m, "remote")
			if !status.Updated.After(before) || status.Error != "" || status.Entries != 1 || !has(m.Get("remote"), "first.example") {
				t.Fatalf("status after a 304 = %+v, want it updated and the list as it was", status)
			}
			if got := reads.Load(); got != 1 {
				t.Fatalf("read %d contents, want the download alone", got)
			}
			if info, err := os.Stat(cache); err != nil || info.ModTime().Before(before) {
				t.Fatalf("the cache was not made as new by the 304: %v", err)
			}
			m.Close()

			// The next start reads the cache and its validators; a download that is due asks with them.
			old := time.Now().Add(-2 * DefaultInterval)
			if err := os.Chtimes(cache, old, old); err != nil {
				t.Fatal(err)
			}
			m = New(ts.Client(), nil)
			defer m.Close()
			m.Configure(dir, config)
			eventually(t, "the answer of the next start", func() bool { _, not, _ := server.counts(); return not == 2 })
			eventually(t, "the end of its download", func() bool { return !statusOf(t, m, "remote").Loading })
			if full, _, _ := server.counts(); full != 1 || reads.Load() != 2 || !has(m.Get("remote"), "first.example") {
				t.Fatalf("%d full downloads and %d reads, want one download and the cache read once more", full, reads.Load())
			}
			if info, err := os.Stat(cache); err != nil || info.ModTime().Before(time.Now().Add(-time.Minute)) {
				t.Fatalf("the cache was not made as new by the 304: %v", err)
			}

			// What changed is downloaded, read, and kept with its validators.
			server.set("second.example\n")
			if err := m.Refresh("remote"); err != nil {
				t.Fatal(err)
			}
			eventually(t, "the new download", func() bool { return has(m.Get("remote"), "second.example") })
			eventually(t, "the end of the new download", func() bool { return !statusOf(t, m, "remote").Loading })
			if err := m.Refresh("remote"); err != nil {
				t.Fatal(err)
			}
			eventually(t, "the answer to the new validators", func() bool { _, not, _ := server.counts(); return not == 3 })
			if full, _, _ := server.counts(); full != 2 {
				t.Fatalf("%d full downloads, want 2", full)
			}
		})
	}
}

// The sources of one URL, which share its cache, each ask whether it changed since what they hold, and are not read
// again when it did not.
func TestManagerSharesAnUnchangedDownload(t *testing.T) {
	reads := counted(t, "test_counted")
	server := &validatingServer{etag: true}
	server.set("shared.example\n")
	ts := httptest.NewServer(server)
	defer ts.Close()
	dir := t.TempDir()
	m := New(ts.Client(), nil)
	defer m.Close()
	source := legacy{URL: ts.URL + "/list.txt", Format: "test_counted"}
	m.Configure(dir, asLists(map[string]legacy{"a": source, "b": source}))
	eventually(t, "the downloads", func() bool {
		return has(m.Get("a"), "shared.example") && has(m.Get("b"), "shared.example") &&
			!statusOf(t, m, "a").Loading && !statusOf(t, m, "b").Loading
	})
	if full, _, _ := server.counts(); full != 1 || reads.Load() != 2 {
		t.Fatalf("%d downloads and %d reads, want one download read by each", full, reads.Load())
	}
	if err := m.Refresh("a"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the answer", func() bool { _, not, _ := server.counts(); return not == 1 })
	eventually(t, "the end of the refresh", func() bool { return !statusOf(t, m, "a").Loading })
	if err := m.Refresh("b"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the answer to the other", func() bool { _, not, _ := server.counts(); return not == 2 })
	eventually(t, "the end of its refresh", func() bool { return !statusOf(t, m, "b").Loading })
	if reads.Load() != 2 || statusOf(t, m, "a").Error != "" || statusOf(t, m, "b").Error != "" || !has(m.Get("b"), "shared.example") {
		t.Fatalf("read %d contents after the 304s, want none more", reads.Load())
	}
}
