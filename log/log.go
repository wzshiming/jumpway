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
	mu     sync.RWMutex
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
	mu.Lock()
	defer mu.Unlock()
	noAlerts = true
}

// Redirect logs to logfile, truncated, in place of stderr or the previous file.
func Redirect(logfile string) error {
	f, err := os.OpenFile(logfile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}

	mu.Lock()
	defer mu.Unlock()

	if file != nil {
		_ = file.Close()
	}
	file = f
	logger = slog.New(slog.NewTextHandler(f, nil))
	return nil
}

// Close closes the file Redirect logs to, if any, and logs to stderr again.
func Close() error {
	mu.Lock()
	defer mu.Unlock()

	logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	if file == nil {
		return nil
	}
	err := file.Close()
	file = nil
	return err
}

// Error logs err and shows it as a desktop alert, unless alerts are off.
func Error(err error, msg string, keysAndValues ...any) {
	// The line is logged under the lock, in order with the others; the alert, which can block, is shown after.
	mu.RLock()
	logger.Error(msg, append([]any{"err", err}, keysAndValues...)...)
	quiet := noAlerts
	mu.RUnlock()

	if quiet {
		return
	}
	var detail string
	if err != nil {
		detail = err.Error()
	}
	if e := sysnotify.Alert(jumpway.AppName+" "+msg, detail, ""); e != nil {
		// Logged to the current logger, as a Redirect while the alert showed closed the one before.
		mu.RLock()
		logger.Error(i18n.Alert(msg), "err", e)
		mu.RUnlock()
	}
}

// Warn logs a warning.
func Warn(msg string, keysAndValues ...any) {
	mu.RLock()
	defer mu.RUnlock()

	logger.Warn(msg, keysAndValues...)
}

// Info logs information.
func Info(msg string, keysAndValues ...any) {
	mu.RLock()
	defer mu.RUnlock()

	logger.Info(msg, keysAndValues...)
}
