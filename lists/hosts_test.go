package lists

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The lists of NewHosts are hosts files, read and downloaded as the sources of the lists are, the first that maps a
// domain answering for it.
func TestManagerOfHosts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("0.0.0.0 ads.example both.example\n# a comment\nnot-an-address name.example\n"))
	}))
	defer server.Close()
	dir := t.TempDir()
	file := filepath.Join(dir, "hosts")
	if err := os.WriteFile(file, []byte("192.0.2.1 both.example\n2001:db8::1 v6.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := NewHosts(nil, nil)
	defer m.Close()
	m.Configure(filepath.Join(dir, "cache"), map[string]List{
		"home":  {Sources: []Source{{File: file}, {URL: server.URL}}},
		"wrong": {Sources: []Source{{File: file, Format: FormatText}}},
	})
	source := m.Hosts("home")
	lookup := func(domain string) []netip.Addr {
		addrs, _ := source.Lookup(domain)
		return addrs
	}
	eventually(t, "the download", func() bool { return len(lookup("ads.example")) != 0 })
	if got := lookup("both.example"); !slices.Equal(got, []netip.Addr{netip.MustParseAddr("192.0.2.1")}) {
		t.Fatalf("both.example = %v, want the address of the first source", got)
	}
	if got := lookup("v6.example"); len(got) != 1 {
		t.Fatalf("v6.example = %v", got)
	}
	if name, ok := source.Name(netip.MustParseAddr("192.0.2.1")); !ok || name != "both.example" {
		t.Fatalf("Name = %q, %v", name, ok)
	}
	if _, ok := m.Hosts("none").Lookup("ads.example"); ok {
		t.Fatal("a list that is not there maps a domain")
	}
	if m.Get("home") == nil {
		t.Fatal("Get of a list of hosts files = nil, want the empty condition of a list")
	}
	statuses := m.Status()
	if len(statuses) != 2 || statuses[0].Name != "home" || len(statuses[0].Sources) != 2 {
		t.Fatalf("status = %+v", statuses)
	}
	if got := statuses[0].Sources[1]; got.Entries != 2 || got.Skipped != 1 || got.Format != formatHosts || got.Error != "" {
		t.Fatalf("status of the download = %+v, want 2 domains and 1 line left out", got)
	}
	if got := statuses[1].Sources[0].Error; got != "a hosts file takes no format and no options" {
		t.Fatalf("status of a source with a format = %q", got)
	}

	// What is no hosts file fails the load, and leaves the file as it was.
	if err := os.WriteFile(file, []byte("<html>not found</html>\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.Refresh("home"); err != nil {
		t.Fatal(err)
	}
	if got := m.Status()[0].Sources[0]; got.Error != "holds no entry that could be read" || got.Entries != 2 {
		t.Fatalf("status of a file that is no hosts file = %+v", got)
	}
	if got := lookup("v6.example"); len(got) != 1 {
		t.Fatalf("v6.example = %v, want it kept", got)
	}
}
