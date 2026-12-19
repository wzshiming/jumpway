package log

import (
	"context"
	"io"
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
	// file is the file Redirect or RedirectDir logs to, nil while logging to stderr.
	file io.WriteCloser
)

// keepLogs is how many log files RedirectDir keeps in its directory, the new one included.
const keepLogs = 20

// logPattern matches the files RedirectDir names after the time, and no other file of the directory.
const logPattern = "[0-9][0-9][0-9][0-9]_[0-9][0-9]_[0-9][0-9]_[0-9][0-9]_[0-9][0-9]_[0-9][0-9].log"

// maxLogSize is the size past which RedirectDir moves on to a new log file.
const maxLogSize = 16 << 20

// RedirectDir creates dir and logs to a new file in it named after the current time, which it returns. It removes the
// older log files but the latest, so that the files of the runs that a service manager starts again and again do not
// pile up; and once the file holds maxLogSize it moves on to a new one, so that a run that lasts does not fill the
// disk either. Path tells the file it logs to.
func RedirectDir(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	logfile := filepath.Join(dir, time.Now().Format(stampLayout)+".log")
	f, err := os.OpenFile(logfile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return "", err
	}
	install(&rotatingFile{dir: dir, path: logfile, file: f, max: maxLogSize, now: time.Now})
	pruneOldest(dir, logPattern, keepLogs)
	return logfile, nil
}

// Path is the file the log goes to, empty while it goes to stderr.
func Path() string {
	mu.RLock()
	defer mu.RUnlock()
	switch f := file.(type) {
	case *os.File:
		return f.Name()
	case *rotatingFile:
		return f.current()
	}
	return ""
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
	install(f)
	return nil
}

// install logs to f in place of stderr or the previous file, which it closes.
func install(f io.WriteCloser) {
	mu.Lock()
	defer mu.Unlock()

	if file != nil {
		_ = file.Close()
	}
	file = f
	logger = slog.New(slog.NewTextHandler(f, nil))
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
	write(slog.LevelError, msg, "err", err, keysAndValues)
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

	write(slog.LevelWarn, msg, "", nil, keysAndValues)
}

// Info logs information.
func Info(msg string, keysAndValues ...any) {
	mu.RLock()
	defer mu.RUnlock()

	write(slog.LevelInfo, msg, "", nil, keysAndValues)
}

// write logs msg at level with the pair key and value first, when key is not empty, then keysAndValues, as
// slog.Logger would; the caller holds mu. It asks the handler whether the level is enabled before it builds the
// record, and leaves out the caller's program counter that slog.Logger looks up for each line, as the handler does
// not show the source.
func write(level slog.Level, msg string, key string, value any, keysAndValues []any) {
	ctx := context.Background()
	handler := logger.Handler()
	if !handler.Enabled(ctx, level) {
		return
	}
	r := slog.NewRecord(time.Now(), level, msg, 0)
	if key != "" {
		r.Add(key, value)
	}
	r.Add(keysAndValues...)
	_ = handler.Handle(ctx, r)
}
