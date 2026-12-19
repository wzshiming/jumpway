//go:build darwin

package sockowner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestExecutable(t *testing.T) {
	got, err := Executable(context.Background(), os.Getpid())
	if err != nil || filepath.Base(got) != filepath.Base(os.Args[0]) {
		t.Fatalf("Executable(own pid) = %q, %v, want the path of %q", got, err, os.Args[0])
	}
	// kern.procargs2 tells the same as ps, without running it.
	if want, err := psExecutable(context.Background(), os.Getpid()); err != nil || got != want {
		t.Errorf("Executable(own pid) = %q, ps tells %q, %v", got, want, err)
	}
	if _, err := Executable(context.Background(), -1); err == nil {
		t.Fatal("the executable of no process was told")
	}
}
