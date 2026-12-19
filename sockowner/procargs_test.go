package sockowner

import (
	"encoding/binary"
	"testing"
)

func TestProcArgsPath(t *testing.T) {
	args := func(argc uint32, rest string) []byte {
		return append(binary.NativeEndian.AppendUint32(nil, argc), rest...)
	}
	for _, test := range []struct {
		name string
		data []byte
		path string
	}{
		{"arguments", args(2, "/usr/bin/curl\x00\x00\x00\x00curl\x00https://example.com\x00HOME=/Users/me\x00"), "/usr/bin/curl"},
		{"no arguments", args(0, "/Applications/Safari.app/Contents/MacOS/Safari\x00"), "/Applications/Safari.app/Contents/MacOS/Safari"},
		{"empty path", args(1, "\x00\x00curl\x00"), ""},
		{"unended path", args(1, "/usr/bin/cu"), ""},
		{"no path", args(1, ""), ""},
		{"short", []byte{1, 0}, ""},
		{"negative count", args(0xffffffff, "/bin/sh\x00"), ""},
	} {
		path, err := procArgsPath(test.data)
		if path != test.path || (err == nil) != (test.path != "") {
			t.Errorf("%s: procArgsPath = %q, %v; want %q", test.name, path, err, test.path)
		}
	}
}
