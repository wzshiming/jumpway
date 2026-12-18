package appimage

import (
	"os"
	"path/filepath"
	"testing"
)

// writeFile creates the file path, with its directories.
func writeFile(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFile(t *testing.T) {
	root := t.TempDir()
	mount := filepath.Join(root, ".mount_JumpWay")
	exe := writeFile(t, filepath.Join(mount, "usr", "bin", "jumpway"))
	image := writeFile(t, filepath.Join(root, "JumpWay.AppImage"))
	// A mount whose name begins with that of the one above.
	other := writeFile(t, filepath.Join(root, ".mount_JumpWayX", "usr", "bin", "jumpway"))
	link := filepath.Join(root, "link")
	if err := os.Symlink(mount, link); err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		name          string
		exe           string
		image, appDir string
		want          string
	}{
		{"none", exe, "", "", ""},
		{"in the mount", exe, image, mount, image},
		{"the mount through a symlink", exe, image, link, image},
		{"the executable through a symlink", filepath.Join(link, "usr", "bin", "jumpway"), image, mount, image},
		{"started by another AppImage", other, image, mount, ""},
		{"no APPDIR", exe, image, "", ""},
		{"no APPIMAGE", exe, "", mount, ""},
		{"a relative APPIMAGE", exe, "JumpWay.AppImage", mount, ""},
		{"a relative APPDIR", exe, image, ".mount_JumpWay", ""},
		{"APPIMAGE gone", exe, filepath.Join(root, "gone.AppImage"), mount, ""},
		{"APPIMAGE a directory", exe, root, mount, ""},
		{"APPDIR the executable", exe, image, exe, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := map[string]string{"APPIMAGE": tt.image, "APPDIR": tt.appDir}
			if got := file(tt.exe, func(key string) string { return env[key] }); got != tt.want {
				t.Errorf("file = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFileOfThisProcess(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	image := writeFile(t, filepath.Join(t.TempDir(), "JumpWay.AppImage"))
	t.Setenv("APPIMAGE", image)
	t.Setenv("APPDIR", t.TempDir())
	if got := File(); got != "" {
		t.Errorf("File = %q outside APPDIR, want none", got)
	}
	t.Setenv("APPDIR", filepath.Dir(exe))
	if got := File(); got != image {
		t.Errorf("File = %q, want %q", got, image)
	}
}
