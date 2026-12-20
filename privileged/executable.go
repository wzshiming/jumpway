package privileged

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/wzshiming/jumpway/log"
)

// executableName is the file name of the copy of jumpway earlier builds installed for the service, with the extension
// Windows runs it by.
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

// removeLegacyExecutable removes the copy of jumpway an earlier build installed for the service, if any; on Windows,
// where a running file cannot go, it is renamed out of the way, to go with the install directory.
func removeLegacyExecutable(path string) {
	err := os.Remove(path)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return
	}
	if rerr := os.Rename(path, path+".old"); rerr != nil {
		log.Warn("Remove the copy of JumpWay of an earlier privileged service", "path", path, "err", err)
	}
}
