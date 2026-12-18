package privileged

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/wzshiming/jumpway/appimage"
)

// executableName is the file name of the service's copy of jumpway, with the extension Windows runs it by.
func executableName() string {
	if runtime.GOOS == "windows" {
		return "jumpway.exe"
	}
	return "jumpway"
}

// selfExecutable is the path of this process's executable, its symlinks resolved.
func selfExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// elevatable is the path by which a process with administrator privileges runs exe: for this process's own executable,
// when it runs from an AppImage, the AppImage, as root cannot read this process's mount of it, and runs the executable
// once the AppImage mounted itself again; exe otherwise.
func elevatable(exe string) string {
	image := appimage.File()
	if image == "" {
		return exe
	}
	self, err := selfExecutable()
	if err != nil || !sameFile(exe, self) {
		return exe
	}
	return image
}

// sameFile reports whether a and b name the same file.
func sameFile(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	return err == nil && os.SameFile(ai, bi)
}

// copyExecutable copies src to dst, readable and executable by everyone and writable by its owner alone, replacing dst
// without overwriting it in place: a running copy keeps running from the file it started from.
func copyExecutable(src, dst string) error {
	if src == dst {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	tmp := dst + ".new"
	_ = os.Remove(tmp)
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, 0o755)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	// Windows cannot replace a file that runs, but can rename it out of the way.
	old := dst + ".old"
	_ = os.Remove(old)
	if err := os.Rename(dst, old); err != nil && !errors.Is(err, os.ErrNotExist) {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Rename(old, dst)
		return err
	}
	_ = os.Remove(old)
	return nil
}
