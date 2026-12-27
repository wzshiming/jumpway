package configs

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"
)

func TestParseHosts(t *testing.T) {
	text := "\ufeff# The hosts of the system.\n" +
		"127.0.0.1\tlocalhost LocalHost.Localdomain. # a comment\n" +
		"::1 localhost ip6-localhost\n" +
		"fe80::1%lo0 localhost\n" +
		"not-an-address example.com\n" +
		"192.0.2.1\n" +
		"192.0.2.2 *.wild.example\n" +
		"  10.0.0.1   nas   nas.lan  \n" +
		"::ffff:10.0.0.1 nas\n" +
		"10.0.0.2 nas" // the last line, without a newline
	want := []HostsEntry{
		{Domain: "localhost", Addresses: []string{"127.0.0.1", "::1"}},
		{Domain: "localhost.localdomain", Addresses: []string{"127.0.0.1"}},
		{Domain: "ip6-localhost", Addresses: []string{"::1"}},
		{Domain: "nas", Addresses: []string{"10.0.0.1", "10.0.0.2"}},
		{Domain: "nas.lan", Addresses: []string{"10.0.0.1"}},
	}
	if got, err := parseHosts(strings.NewReader(text)); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("parseHosts = %+v, %v, want %+v", got, err, want)
	}
	broken := errors.New("broken")
	if _, err := parseHosts(io.MultiReader(strings.NewReader("127.0.0.1 a\n"), iotest.ErrReader(broken))); !errors.Is(err, broken) {
		t.Errorf("parseHosts of a reader that fails = %v, want its error", err)
	}
}

func TestSystemHostsPath(t *testing.T) {
	want := "/etc/hosts"
	if runtime.GOOS == "windows" {
		want = filepath.Join(os.Getenv("SystemRoot"), "System32", "drivers", "etc", "hosts")
	}
	if got := SystemHostsPath(); got != want {
		t.Errorf("SystemHostsPath = %q, want %q", got, want)
	}
}
