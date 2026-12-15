package log

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"

	"github.com/wzshiming/jumpway/i18n"
)

const (
	// crashFile is the file of a log directory that the report of a crash of the current run goes to.
	crashFile = "crash.log"
	// crashPrefix names the reports of earlier runs that crashed, followed by the time of the crash.
	crashPrefix = "crash_"
	// keepCrashes is how many reports of earlier crashes are kept.
	keepCrashes = 5
)

// CaptureCrashes writes the report of an unhandled panic or other fatal error of this process to crash.log in dir,
// besides stderr, which goes nowhere for a Windows service or a tray opened from the desktop: so that the cause of a
// crash, after which the OS service starts JumpWay again, is kept.
//
// A crash.log that a run that crashed left is first renamed after the time it was written, and its path returned;
// the latest five of them are kept.
func CaptureCrashes(dir string) (previous string, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, crashFile)
	// Let go of the file an earlier call opened, as Windows renames no file that is still open.
	if err := debug.SetCrashOutput(nil, debug.CrashOptions{}); err != nil {
		return "", err
	}
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		previous = filepath.Join(dir, crashPrefix+info.ModTime().Format("2006_01_02_15_04_05")+".log")
		if err := os.Rename(path, previous); err != nil {
			return "", err
		}
		pruneCrashes(dir)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return previous, err
	}
	// SetCrashOutput keeps a duplicate of the file's descriptor.
	defer func() { _ = f.Close() }()
	return previous, debug.SetCrashOutput(f, debug.CrashOptions{})
}

// pruneCrashes removes the reports of earlier crashes in dir but the latest keepCrashes, which their names sort by.
func pruneCrashes(dir string) {
	reports, err := filepath.Glob(filepath.Join(dir, crashPrefix+"*.log"))
	if err != nil || len(reports) <= keepCrashes {
		return
	}
	slices.Sort(reports)
	for _, report := range reports[:len(reports)-keepCrashes] {
		_ = os.Remove(report)
	}
}

// KeepCrashes captures the crashes of this run in dir, as CaptureCrashes does, and reports a crash of the run before
// as an error, which alerts unless alerts are off.
func KeepCrashes(dir string) {
	previous, err := CaptureCrashes(dir)
	if previous != "" {
		Error(fmt.Errorf("the report is in %s", previous), i18n.CrashedLastTime())
	}
	if err != nil {
		Warn("Keep the report of a crash", "err", err)
	}
}
