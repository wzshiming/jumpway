package lists

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wzshiming/jumpway/route"
)

// has reports whether list holds target, a domain or an address, as the routes ask it of a connection there.
func has(list route.Condition, target string) bool {
	if list == nil {
		return false
	}
	r := route.NewRequest("tcp", net.JoinHostPort(target, "443"))
	r.Sniffed = true
	return list.Match(context.Background(), nil, &r) == route.Yes
}

// hasPort reports whether list holds the connections to port of a domain it does not hold.
func hasPort(list route.Condition, port int) bool {
	r := route.NewRequest("tcp", net.JoinHostPort("port.example", strconv.Itoa(port)))
	r.Sniffed = true
	return list.Match(context.Background(), nil, &r) == route.Yes
}

// register registers format until the test ends.
func register(t *testing.T, format Format) {
	t.Helper()
	RegisterFormat(format)
	t.Cleanup(func() {
		formatsMu.Lock()
		delete(formats, format.Name)
		formatsMu.Unlock()
	})
}

func TestDecodeText(t *testing.T) {
	const text = `
# A list as they are published.
example.com            # itself and the domains under it
domain:Example.ORG
+.example.net
.under.example
*.wild.example
full:exact.example @ads
time.*.example
192.0.2.0/24, 2001:db8::1
198.51.100.7
keyword:Track
regexp:^ad[0-9]{1,3}\.example$ @ads # the commas are its own

regexp:(
include:other
not a domain
0.0.0.0 hosts.example
`
	var b Builder
	if err := decodeText(strings.NewReader(text), &b); err != nil || b.read != 12 || b.skipped != 4 {
		t.Fatalf("decodeText read %d, skipped %d, %v, want 12, 4, nil", b.read, b.skipped, err)
	}
	list := b.build()
	if _, ok := list.(*route.Set); !ok {
		t.Fatalf("a list of domains and networks is a %T, want a *route.Set", list)
	}
	for target, want := range map[string]bool{
		"example.com": true, "www.example.com": true, "notexample.com": false,
		"example.org": true, "a.b.example.org": true,
		"example.net": true, "x.example.net": true,
		"under.example": false, "x.under.example": true,
		"wild.example": false, "x.wild.example": true,
		"exact.example": true, "x.exact.example": false,
		"time.a.example":  true,
		"my-tracker.test": true, "trac.test": false,
		"ad1.example": true, "ad123.example": true, "ad1234.example": false,
		"hosts.example": false, "other": false,
		"192.0.2.9": true, "2001:db8::1": true, "198.51.100.7": true, "198.51.100.8": false, "0.0.0.0": false,
	} {
		if got := has(list, target); got != want {
			t.Errorf("the list holds %q = %v, want %v", target, got, want)
		}
	}
}

func TestSourceCheck(t *testing.T) {
	register(t, Format{Name: "test_tagged", Options: []string{"tag", "attr"}, New: func(options Options) (Decoder, error) {
		if tag, err := options.One("tag"); err != nil || tag == "" {
			return nil, errors.Join(err, errors.New("option tag is required"))
		}
		return decodeText, nil
	}})
	for _, tt := range []struct {
		source Source
		want   string
	}{
		{Source{Entries: []string{"example.com", "10.0.0.0/8", "keyword:ads", "regexp:^a,b$"}}, ""},
		{Source{File: "/tmp/list.txt"}, ""},
		{Source{URL: "https://example.com/list.txt", Interval: time.Hour, Format: FormatText}, ""},
		{Source{File: "a", Format: "test_tagged", Options: Options{"tag": {"cn"}, "attr": {"ads", "cn"}}}, ""},
		{Source{}, "has none of entries, file and url"},
		{Source{File: "a", URL: "https://example.com/a"}, "file and url cannot both be set"},
		{Source{URL: "ftp://example.com/a"}, `url "ftp://example.com/a" is no http or https URL`},
		{Source{File: "a", Interval: time.Hour}, "update_interval is only used with url"},
		{Source{URL: "https://example.com/a", Via: "proxy"}, ""},
		{Source{File: "a", Via: "proxy"}, "download_rule is only used with url"},
		{Source{URL: "https://example.com/a", Interval: time.Minute}, "update_interval 1m0s is shorter than 1h0m0s"},
		{Source{File: "a", Format: "dat"}, `format "dat" is not a format, which are abp, autoproxy, test_tagged, text`},
		{Source{Entries: []string{"example.com"}, Format: FormatText}, "format and options are only used with file or url"},
		{Source{Entries: []string{"example.com"}, Options: Options{"tag": {"cn"}}}, "format and options are only used with file or url"},
		{Source{File: "a", Options: Options{"tag": {"cn"}}}, `format text: option "tag" is unknown: the format takes none`},
		{Source{File: "a", Format: "test_tagged", Options: Options{"tag": {"cn"}, "tags": {"x"}}}, `format test_tagged: option "tags" is unknown: the format takes tag, attr`},
		{Source{File: "a", Format: "test_tagged", Options: Options{"tag": {"cn", "us"}}}, "format test_tagged: option \"tag\" takes one value, not 2\noption tag is required"},
		{Source{File: "a", Format: "test_tagged"}, "format test_tagged: option tag is required"},
		{Source{Entries: []string{"example.com", "a b"}}, `entries[1] "a b" is no address, CIDR or domain`},
		{Source{Entries: []string{"regexp:("}}, `entries[0] "regexp:(" is no address, CIDR or domain`},
	} {
		err := tt.source.Check()
		if tt.want == "" && err != nil || tt.want != "" && (err == nil || err.Error() != tt.want) {
			t.Errorf("%+v: Check() = %v, want %q", tt.source, err, tt.want)
		}
	}
}

// sections is a format of several lists in one file, each under a "[name]" line: a list takes the one its option tag
// names, as the lists of the formats that keep many in a file do.
func sections(options Options) (Decoder, error) {
	tag, err := options.One("tag")
	if err != nil || tag == "" {
		return nil, errors.Join(err, errors.New("option tag is required"))
	}
	return func(r io.Reader, b *Builder) error {
		content, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		found, inside := false, false
		for line := range strings.Lines(string(content)) {
			line = strings.TrimSpace(line)
			if name, ok := strings.CutPrefix(line, "["); ok {
				inside = name == tag+"]"
				found = found || inside
			} else if inside && line != "" {
				b.Text(line)
			}
		}
		if !found {
			return fmt.Errorf("has no section %q", tag)
		}
		return nil
	}, nil
}

// A format is one Format: it takes the options it defines, reads its content as it likes, and may hold more than
// domains and networks.
func TestRegisterFormat(t *testing.T) {
	register(t, Format{Name: "test_sections", Options: []string{"tag"}, New: sections})
	// A format of its own kind of list: the destination ports of its lines.
	register(t, Format{Name: "test_ports", New: func(options Options) (Decoder, error) {
		return func(r io.Reader, b *Builder) error {
			content, err := io.ReadAll(r)
			if err != nil {
				return err
			}
			var ports []uint16
			for field := range strings.FieldsSeq(string(content)) {
				port, err := strconv.ParseUint(field, 10, 16)
				if b.Entry(err) {
					ports = append(ports, uint16(port))
				}
			}
			b.AddCondition(route.ConditionFunc(func(_ context.Context, _ *route.Env, r *route.Request) route.Result {
				if slices.Contains(ports, r.Port) {
					return route.Yes
				}
				return route.No
			}))
			return nil
		}, nil
	}})
	register(t, Format{Name: "test_panics", New: func(Options) (Decoder, error) {
		return func(io.Reader, *Builder) error { panic("out of range") }, nil
	}})
	if got := Formats(); !slices.Equal(got, []string{"abp", "autoproxy", "test_panics", "test_ports", "test_sections", "text"}) {
		t.Fatalf("Formats() = %v", got)
	}
	for _, bad := range []Format{
		{Name: FormatText, New: newText},
		{Name: "", New: newText},
		{Name: "Not A Name", New: newText},
		{Name: "test_no_decoder"},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("RegisterFormat(%+v) did not panic", bad)
				}
			}()
			RegisterFormat(bad)
		}()
	}

	dir := t.TempDir()
	write := func(name, content string) string {
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	geo := write("geo.txt", "[cn]\ncn.example\n203.0.113.0/24\n[ads]\nads.example\nnot an entry\n")
	ports := write("ports.txt", "443 8443 https\n")
	m := New(nil, nil)
	defer m.Close()
	m.Configure(dir, map[string]Source{
		"cn":      {File: geo, Format: "test_sections", Options: Options{"tag": {"cn"}}},
		"ads":     {File: geo, Format: "test_sections", Options: Options{"tag": {"ads"}}, Entries: []string{"more-ads.example"}},
		"missing": {File: geo, Format: "test_sections", Options: Options{"tag": {"us"}}, Entries: []string{"kept.example"}},
		"web":     {File: ports, Format: "test_ports", Entries: []string{"web.example"}},
		"panics":  {File: ports, Format: "test_panics", Entries: []string{"kept.example"}},
		"unknown": {File: ports, Format: "test_unknown", Entries: []string{"kept.example"}},
	})
	// One file, a list of each of its parts.
	if cn := m.Get("cn"); !has(cn, "www.cn.example") || !has(cn, "203.0.113.7") || has(cn, "ads.example") {
		t.Fatal("the list of the section cn does not hold it alone")
	}
	if ads := m.Get("ads"); !has(ads, "ads.example") || !has(ads, "more-ads.example") || has(ads, "cn.example") {
		t.Fatal("the list of the section ads does not hold it and its entries alone")
	}
	if status := statusOf(t, m, "ads"); status.Entries != 2 || status.Skipped != 1 || status.Error != "" {
		t.Fatalf("status = %+v, want 2 entries and 1 left out", status)
	}
	// A list that is more than domains and networks holds them as well.
	web := m.Get("web")
	if !hasPort(web, 443) || !hasPort(web, 8443) || hasPort(web, 80) || !has(web, "web.example") {
		t.Fatal("the list of ports does not hold its ports and its entries")
	}
	if _, ok := web.(*route.Set); ok {
		t.Fatal("a list with a condition of its format is a Set alone")
	}
	if status := statusOf(t, m, "web"); status.Entries != 3 || status.Skipped != 1 {
		t.Fatalf("status = %+v, want 3 entries and 1 left out", status)
	}
	// What a format cannot read, or cannot bear, and a format that is none leave a list its entries and an error.
	for name, want := range map[string]string{
		"missing": `has no section "us"`,
		"panics":  "the format failed on the content: out of range",
		"unknown": `format "test_unknown" is not a format`,
	} {
		if status := statusOf(t, m, name); !strings.Contains(status.Error, want) || !has(m.Get(name), "kept.example") {
			t.Errorf("status of %s = %+v, want the error %q and its entries kept", name, status, want)
		}
	}

	// Other options are another list: it is read again at once.
	m.Configure(dir, map[string]Source{"cn": {File: geo, Format: "test_sections", Options: Options{"tag": {"ads"}}}})
	if cn := m.Get("cn"); has(cn, "cn.example") || !has(cn, "ads.example") {
		t.Fatal("the list does not hold the section its options name now")
	}
}

func TestOptions(t *testing.T) {
	options := Options{"tag": {"cn"}, "attr": {"ads", "cn"}}
	if err := options.Only("tag", "attr", "more"); err != nil {
		t.Fatal(err)
	}
	if err := options.Only("tag"); err == nil || err.Error() != `option "attr" is unknown: the format takes tag` {
		t.Fatalf("Only = %v", err)
	}
	if err := (Options{}).Only(); err != nil {
		t.Fatal(err)
	}
	if tag, err := options.One("tag"); err != nil || tag != "cn" {
		t.Fatalf("One(tag) = %q, %v", tag, err)
	}
	if none, err := options.One("none"); err != nil || none != "" {
		t.Fatalf("One(none) = %q, %v", none, err)
	}
	if _, err := options.One("attr"); err == nil {
		t.Fatal("One of an option with two values succeeded")
	}
}

// statusOf returns the status of the list name of m.
func statusOf(t *testing.T, m *Manager, name string) Status {
	t.Helper()
	for _, status := range m.Status() {
		if status.Name == name {
			return status
		}
	}
	t.Fatalf("no status of the list %q", name)
	return Status{}
}

// eventually waits for ok to hold.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestManagerReadsEntriesAndFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "corp.txt")
	if err := os.WriteFile(file, []byte("corp.example\n10.0.0.0/8\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := New(nil, nil)
	defer m.Close()
	m.Configure(dir, map[string]Source{
		"inline": {Entries: []string{"inline.example"}},
		"corp":   {File: file, Entries: []string{"extra.example"}},
		"gone":   {File: filepath.Join(dir, "missing.txt")},
	})
	if !has(m.Get("inline"), "x.inline.example") {
		t.Fatal("the list of entries does not hold them")
	}
	corp := m.Get("corp")
	if !has(corp, "corp.example") || !has(corp, "extra.example") || !has(corp, "10.1.2.3") {
		t.Fatal("the list of a file does not hold its entries and those of the file")
	}
	if status := statusOf(t, m, "corp"); status.Entries != 3 || status.Error != "" || status.Updated.IsZero() {
		t.Fatalf("status = %+v, want 3 entries read", status)
	}
	if status := statusOf(t, m, "gone"); status.Error == "" || status.Entries != 0 || has(m.Get("gone"), "corp.example") {
		t.Fatalf("status of a missing file = %+v, want an error and an empty list", status)
	}
	if m.Get("unknown") != nil {
		t.Fatal("a name that is no list has a Set")
	}

	// A reload reads the file again, and drops the lists that are gone.
	if err := os.WriteFile(file, []byte("other.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.Configure(dir, map[string]Source{"corp": {File: file, Entries: []string{"extra.example"}}})
	corp = m.Get("corp")
	if has(corp, "corp.example") || !has(corp, "other.example") || !has(corp, "extra.example") {
		t.Fatal("the list does not hold what its file holds now")
	}
	if m.Get("inline") != nil || len(m.Status()) != 1 {
		t.Fatal("a list the config dropped is still held")
	}

	// A file that can no longer be read leaves the list as it was.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	m.Configure(dir, map[string]Source{"corp": {File: file, Entries: []string{"extra.example"}}})
	if status := statusOf(t, m, "corp"); status.Error == "" || !has(m.Get("corp"), "other.example") {
		t.Fatalf("status = %+v, want an error and the list as it was", status)
	}
}

func TestManagerDownloadsCachesAndRefreshes(t *testing.T) {
	var body atomic.Value
	var hits atomic.Int32
	body.Store("first.example\n")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		content := body.Load().(string)
		if content == "" {
			http.Error(w, "gone", http.StatusNotFound)
			return
		}
		fmt.Fprint(w, content)
	}))
	defer server.Close()

	dir := t.TempDir()
	source := Source{URL: server.URL + "/list.txt", Entries: []string{"always.example"}}
	m := New(server.Client(), nil)
	m.Configure(dir, map[string]Source{"remote": source})
	// Until it is downloaded, the list holds its entries.
	if !has(m.Get("remote"), "always.example") {
		t.Fatal("the list does not hold its entries before its download")
	}
	eventually(t, "the download", func() bool { return has(m.Get("remote"), "first.example") })
	eventually(t, "the cache", func() bool {
		files, _ := filepath.Glob(filepath.Join(dir, "*"))
		return len(files) == 1 && !strings.HasSuffix(files[0], ".tmp")
	})
	if status := statusOf(t, m, "remote"); status.Entries != 2 || status.Error != "" {
		t.Fatalf("status = %+v, want 2 entries", status)
	}
	m.Close()
	downloads := hits.Load()

	// The next start reads what was downloaded, without the network.
	body.Store("")
	m = New(server.Client(), nil)
	m.Configure(dir, map[string]Source{"remote": source})
	if !has(m.Get("remote"), "first.example") {
		t.Fatal("the list does not hold its download of before at once")
	}
	time.Sleep(50 * time.Millisecond)
	if hits.Load() != downloads {
		t.Fatal("a list downloaded within its interval was downloaded again")
	}
	m.Close()

	// A download older than the interval is downloaded again; one that fails, or holds no entry, leaves the list as it is.
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	old := time.Now().Add(-2 * DefaultInterval)
	if err := os.Chtimes(files[0], old, old); err != nil {
		t.Fatal(err)
	}
	m = New(server.Client(), nil)
	m.retry = 10 * time.Millisecond
	defer m.Close()
	m.Configure(dir, map[string]Source{"remote": source})
	eventually(t, "the failed download", func() bool { return statusOf(t, m, "remote").Error != "" })
	if !has(m.Get("remote"), "first.example") {
		t.Fatal("a failed download emptied the list")
	}
	body.Store("<html>not a list</html>\n")
	eventually(t, "the download of what is no list", func() bool {
		return strings.Contains(statusOf(t, m, "remote").Error, "holds no entry")
	})
	if !has(m.Get("remote"), "first.example") {
		t.Fatal("a download of no entry emptied the list")
	}
	// It is tried again, and the list follows.
	body.Store("second.example\n")
	eventually(t, "the next download", func() bool { return has(m.Get("remote"), "second.example") })
	if list := m.Get("remote"); has(list, "first.example") || !has(list, "always.example") {
		t.Fatal("the list holds what its URL no longer lists, or lost its entries")
	}
	if status := statusOf(t, m, "remote"); status.Error != "" {
		t.Fatalf("status = %+v, want no error after a download", status)
	}
}

// Refresh loads a list again without waiting for its interval, and tells that it does.
func TestManagerRefreshes(t *testing.T) {
	var body atomic.Value
	body.Store("first.example\n")
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
		fmt.Fprint(w, body.Load().(string))
	}))
	defer server.Close()

	dir := t.TempDir()
	file := filepath.Join(dir, "corp.txt")
	if err := os.WriteFile(file, []byte("corp.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := New(server.Client(), nil)
	defer m.Close()
	m.Configure(filepath.Join(dir, "cache"), map[string]Source{
		"remote": {URL: server.URL + "/list.txt"},
		"corp":   {File: file},
		"inline": {Entries: []string{"inline.example"}},
	})
	// A list that was never downloaded is being downloaded from the start.
	if status := statusOf(t, m, "remote"); !status.Loading || !status.Updated.IsZero() {
		t.Fatalf("status = %+v, want a first download under way", status)
	}
	if statusOf(t, m, "corp").Loading || statusOf(t, m, "inline").Loading {
		t.Fatal("a list without a URL is being downloaded")
	}
	release <- struct{}{}
	eventually(t, "the download", func() bool { return has(m.Get("remote"), "first.example") })
	eventually(t, "the end of the download", func() bool { return !statusOf(t, m, "remote").Loading })

	// Within its interval, the list is downloaded again when asked.
	body.Store("second.example\n")
	if err := m.Refresh("remote"); err != nil {
		t.Fatal(err)
	}
	if !statusOf(t, m, "remote").Loading {
		t.Fatal("a list asked to refresh is not being downloaded")
	}
	release <- struct{}{}
	eventually(t, "the download asked for", func() bool { return has(m.Get("remote"), "second.example") })
	eventually(t, "the end of the download asked for", func() bool { return !statusOf(t, m, "remote").Loading })

	// The file of a list is read again before Refresh returns.
	if err := os.WriteFile(file, []byte("other.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.Refresh("corp"); err != nil {
		t.Fatal(err)
	}
	if corp := m.Get("corp"); has(corp, "corp.example") || !has(corp, "other.example") {
		t.Fatal("a refreshed list does not hold what its file holds now")
	}
	if err := m.Refresh("inline"); err != nil {
		t.Fatalf("Refresh of a list of entries = %v", err)
	}
	if err := m.Refresh("unknown"); err == nil {
		t.Fatal("Refresh of a name that is no list did not fail")
	}
	close(release)
}

// The lists of one URL, as those that take different parts of one file, share its download and what is kept of it.
func TestManagerSharesTheDownloadOfAURL(t *testing.T) {
	register(t, Format{Name: "test_sections", Options: []string{"tag"}, New: sections})
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, "[cn]\ncn.example\n[ads]\nads.example\n[jp]\njp.example\n")
	}))
	defer server.Close()
	dir := t.TempDir()
	list := func(tag string) Source {
		return Source{URL: server.URL + "/geo", Format: "test_sections", Options: Options{"tag": {tag}}}
	}
	m := New(server.Client(), nil)
	defer m.Close()
	m.Configure(dir, map[string]Source{"cn": list("cn"), "ads": list("ads"), "us": list("us")})
	eventually(t, "the lists", func() bool {
		return has(m.Get("cn"), "cn.example") && has(m.Get("ads"), "ads.example") && statusOf(t, m, "us").Error != ""
	})
	if has(m.Get("cn"), "ads.example") || has(m.Get("ads"), "cn.example") {
		t.Fatal("a list holds a part of the file its options do not name")
	}
	// The list whose part the file lacks did not keep the others from sharing it, and is not downloaded in a loop.
	time.Sleep(50 * time.Millisecond)
	if got := hits.Load(); got > 2 {
		t.Fatalf("the URL was downloaded %d times for three lists, want once for those that read it and once for the one that cannot", got)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "*")); len(files) != 1 {
		t.Fatalf("downloads kept: %v, want one for the URL", files)
	}

	// A list of another part of the file is read from what is kept, without the network.
	downloads := hits.Load()
	m.Configure(dir, map[string]Source{"cn": list("cn"), "jp": list("jp")})
	if !has(m.Get("jp"), "jp.example") || !has(m.Get("cn"), "cn.example") || m.Get("ads") != nil {
		t.Fatal("the lists are not those of the config at once")
	}
	time.Sleep(50 * time.Millisecond)
	if hits.Load() != downloads {
		t.Fatal("a list of a URL downloaded within its interval was downloaded again")
	}
}

// countingTransport counts the requests it carries.
type countingTransport struct {
	http.RoundTripper
	requests *atomic.Int32
}

func (c countingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	c.requests.Add(1)
	return c.RoundTripper.RoundTrip(req)
}

// A download goes over the Transport of its list, and has no time limit: a body that comes slowly is waited for, and
// one that never ends is ended with its list, which a list of the same URL then downloads again.
func TestManagerDownloadsOverTransportWithNoTimeLimit(t *testing.T) {
	finish := make(chan struct{})
	ended := make(chan struct{})
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit := hits.Add(1)
		fmt.Fprint(w, "first.example\n")
		w.(http.Flusher).Flush()
		if hit == 2 {
			// The second never ends but with its client.
			<-r.Context().Done()
			close(ended)
			return
		}
		select {
		case <-finish:
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, "second.example\n")
	}))
	defer server.Close()

	var via atomic.Int32
	source := Source{URL: server.URL + "/list.txt", Via: "proxy", Transport: countingTransport{server.Client().Transport, &via}}
	m := New(server.Client(), nil)
	defer m.Close()
	dir := t.TempDir()
	m.Configure(dir, map[string]Source{"slow": source})
	eventually(t, "the download to start", func() bool { return hits.Load() == 1 })
	// Long after the start, the download is still waited for.
	time.Sleep(300 * time.Millisecond)
	if status := statusOf(t, m, "slow"); !status.Loading || status.Error != "" {
		t.Fatalf("status = %+v, want the download still under way", status)
	}
	close(finish)
	eventually(t, "the slow download", func() bool {
		list := m.Get("slow")
		return has(list, "first.example") && has(list, "second.example")
	})
	if got := via.Load(); got != 1 {
		t.Fatalf("requests over the transport of the list = %d, want 1", got)
	}

	// Dropped while its download goes on for ever, the list ends it; another list of its URL downloads it.
	if err := m.Refresh("slow"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the endless download to start", func() bool { return hits.Load() == 2 })
	again := source
	again.Via, again.Transport = "", nil
	m.Configure(dir, map[string]Source{"again": again})
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("dropping the list did not end its download")
	}
	if err := m.Refresh("again"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the download of the other list", func() bool { return hits.Load() == 3 })
	if got := via.Load(); got != 2 {
		t.Fatalf("requests over the transport of the dropped list = %d, want 2", got)
	}
}

func TestNilManager(t *testing.T) {
	if err := (*Manager)(nil).Refresh("any"); err == nil {
		t.Fatal("a nil Manager refreshed a list")
	}
	var m *Manager
	m.Configure("", map[string]Source{"a": {Entries: []string{"example.com"}}})
	if m.Get("a") != nil || m.Status() != nil {
		t.Fatal("a nil Manager holds a list")
	}
	m.Close()
}
