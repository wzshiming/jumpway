package log

import (
	"os"
	"path/filepath"
	"slices"
)

// stampLayout is the time layout that names the log files and the reports of earlier crashes, so that their names
// sort by time.
const stampLayout = "2006_01_02_15_04_05"

// pruneOldest removes the files of dir that match pattern but the latest keep, which their names sort by.
func pruneOldest(dir, pattern string, keep int) {
	files, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil || len(files) <= keep {
		return
	}
	slices.Sort(files)
	for _, old := range files[:len(files)-keep] {
		_ = os.Remove(old)
	}
}

// restrictFiles takes the access of the other users away from the log files that are in dir, as JumpWay used to write
// them readable by everyone. It is best effort: a file it cannot change is left as it is.
func restrictFiles(dir string) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.log"))
	for _, path := range files {
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o077 != 0 {
			_ = os.Chmod(path, info.Mode().Perm()&^0o077)
		}
	}
}
