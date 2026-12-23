//go:build !windows

package privileged

import (
	"os"
	"path/filepath"
	"testing"
)

func TestThePrivateDirectoryIsForItsOwnerAlone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "helper", "1000")
	// Again, over one that others were let into.
	for range 2 {
		if err := makePrivateDir(dir); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(dir)
		if err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("mode = %v, %v; want 0700", info.Mode(), err)
		}
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}
