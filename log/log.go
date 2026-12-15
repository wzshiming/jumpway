package log

import (
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wzshiming/jumpway"
	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/sysnotify"
)

var (
	logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	mut    sync.RWMutex
	// noAlerts keeps errors out of desktop alerts, as a service with no desktop must.
	noAlerts bool
	// file is the file Redirect logs to, nil while logging to stderr.
	file *os.File
)

// keepLogs is how many log files RedirectDir keeps in its directory, the new one included.
const keepLogs = 20

// logPattern matches the files RedirectDir names after the time, and no other file of the directory.
const logPattern = "[0-9][0-9][0-9][0-9]_[0-9][0-9]_[0-9][0-9]_[0-9][0-9]_[0-9][0-9]_[0-9][0-9].log"

// RedirectDir creates dir and logs to a new file in it named after the current time, which it returns. It removes the
// older log files but the latest, so that the files of the runs that a service manager starts again and again do not
// pile up.
func RedirectDir(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	logfile := filepath.Join(dir, time.Now().Format(stampLayout)+".log")
	if err := Redirect(logfile); err != nil {
		return "", err
	}
	pruneOldest(dir, logPattern, keepLogs)
	return logfile, nil
}

// DisableAlerts keeps every later error out of desktop alerts; they are only logged.
func DisableAlerts() {
	mut.Lock()
	defer mut.Unlock()
	noAlerts = true
}

func Redirect(logfile string) error {
	f, err := os.OpenFile(logfile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}

	mut.Lock()
	defer mut.Unlock()

	if file != nil {
		file.Close()
	}
	file = f
	logger = slog.New(slog.NewTextHandler(f, nil))
	return nil
}

// Close closes the file Redirect logs to, if any, and logs to stderr again.
func Close() error {
	mut.Lock()
	defer mut.Unlock()

	logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	if file == nil {
		return nil
	}
	err := file.Close()
	file = nil
	return err
}

func Error(err error, msg string, keysAndValues ...interface{}) {
	mut.RLock()
	defer mut.RUnlock()

	logger.Error(msg, append([]any{"err", err}, keysAndValues...)...)
	if noAlerts {
		return
	}
	var detail string
	if err != nil {
		detail = err.Error()
	}
	e := sysnotify.Alert(jumpway.AppName+" "+msg, detail, "")
	if e != nil {
		logger.Error(i18n.Alert(msg), "err", e)
	}
}

func Warn(msg string, keysAndValues ...interface{}) {
	mut.RLock()
	defer mut.RUnlock()

	logger.Warn(msg, keysAndValues...)
}

func Info(msg string, keysAndValues ...interface{}) {
	mut.RLock()
	defer mut.RUnlock()

	logger.Info(msg, keysAndValues...)
}
