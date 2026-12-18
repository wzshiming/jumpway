package appimage

import (
	"os"
	"path/filepath"
	"strings"
)

// File returns the absolute path of the AppImage this process runs from, or "" when it runs from none.
//
// It runs from one when its executable lies under APPDIR and APPIMAGE names a file: what JumpWay starts inherits the
// variables, and so does JumpWay from what starts it, which may be another AppImage, so neither alone tells.
func File() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return file(exe, os.Getenv)
}

// file is File for the executable exe, with the environment getenv reads.
func file(exe string, getenv func(string) string) string {
	image, dir := getenv("APPIMAGE"), getenv("APPDIR")
	if !filepath.IsAbs(image) || !filepath.IsAbs(dir) || !inside(exe, dir) {
		return ""
	}
	if info, err := os.Stat(image); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return filepath.Clean(image)
}

// inside reports whether path lies under dir, their symlinks resolved.
func inside(path, dir string) bool {
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
