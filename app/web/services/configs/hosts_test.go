package configs

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// useSystemHosts has GetSystemHosts read path until the test ends.
func useSystemHosts(t *testing.T, path string) {
	t.Helper()
	before := systemHostsPath
	systemHostsPath = func() string { return path }
	t.Cleanup(func() { systemHostsPath = before })
}

func TestGetSystemHosts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	useSystemHosts(t, path)
	text := "# The hosts of the system.\n127.0.0.1 localhost\n::1 localhost ip6-localhost\n192.168.1.2 nas.lan # the NAS\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := (&ConfigsService{}).GetSystemHosts()
	if err != nil {
		t.Fatal(err)
	}
	want := &SystemHosts{Path: path, Total: 3, Entries: []HostsEntry{
		{Domain: "localhost", Addresses: []string{"127.0.0.1", "::1"}},
		{Domain: "ip6-localhost", Addresses: []string{"::1"}},
		{Domain: "nas.lan", Addresses: []string{"192.168.1.2"}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GetSystemHosts = %+v, want %+v", got, want)
	}
}

func TestGetSystemHostsBoundsTheEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	useSystemHosts(t, path)
	var text strings.Builder
	for i := range MaxSystemHostsEntries + 5 {
		fmt.Fprintf(&text, "0.0.0.0 ad%d.example\n", i)
	}
	if err := os.WriteFile(path, []byte(text.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := (&ConfigsService{}).GetSystemHosts()
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != MaxSystemHostsEntries+5 || len(got.Entries) != MaxSystemHostsEntries || got.Entries[0].Domain != "ad0.example" {
		t.Errorf("GetSystemHosts = %d entries of %d, the first %+v; want the first %d of %d", len(got.Entries), got.Total, got.Entries[0], MaxSystemHostsEntries, MaxSystemHostsEntries+5)
	}
}

func TestGetSystemHostsOfAFileThatCannotBeRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing")
	useSystemHosts(t, path)
	got, err := (&ConfigsService{}).GetSystemHosts()
	if err != nil {
		t.Fatal(err)
	}
	if got.Path != path || got.Error == "" || len(got.Entries) != 0 || got.Total != 0 {
		t.Errorf("GetSystemHosts of a missing file = %+v, want its path and why it cannot be read", got)
	}
}
