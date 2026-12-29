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
	// mu guards all of these. No line goes to the file before once Redirect, RedirectDir or Close returned.
	mu     sync.RWMutex
	logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	// output is where the lines of logger go.
	output io.Writer = os.Stderr
	// noAlerts keeps errors out of desktop alerts, as a service with no desktop must.
	noAlerts bool
	// file is the file Redirect or RedirectDir logs to, nil while logging to stderr.
	file io.WriteCloser
)

// keepLogs is how many log files RedirectDir keeps in its directory, the new one included.
const keepLogs = 20

// logPattern matches the files RedirectDir names after the time, and no other file of the directory.
const logPattern = "[0-9][0-9][0-9][0-9]_[0-9][0-9]_[0-9][0-9]_[0-9][0-9]_[0-9][0-9]_[0-9][0-9].log"

// fileMode is the mode of the files of a log directory: they tell where the user connects to, and may quote what the
// config keeps from the other users, so only their owner may read them.
const fileMode = 0o600

// maxLogSize is the size past which RedirectDir moves on to a new log file.
const maxLogSize = 16 << 20

// RedirectDir creates dir and logs to a new file in it named after the current time, which it returns. It removes the
// older log files but the latest, so that the files of the runs that a service manager starts again and again do not
// pile up; and once the file holds maxLogSize it moves on to a new one, so that a run that lasts does not fill the
// disk either. Path tells the file it logs to.
func RedirectDir(dir string) (string, error) {
	return RedirectDirAs(dir, func(f func() error) error { return f() })
}

// RedirectDirAs is RedirectDir with all that touches dir, then and as the log moves on, done by do: with administrator
// privileges, as the user who names dir, see package asuser.
func RedirectDirAs(dir string, do func(func() error) error) (string, error) {
	r := &rotatingFile{dir: dir, path: filepath.Join(dir, time.Now().Format(stampLayout)+".log"), max: maxLogSize, now: time.Now, do: do}
	err := do(func() (err error) {
		if err = os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		restrictFiles(dir)
		r.file, err = os.OpenFile(r.path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, fileMode)
		return err
	})
	if err != nil {
		return "", err
	}
	install(r)
	r.prune()
	return r.path, nil
}

// Handler logs records among the lines of this package, for a library that logs by package slog.
func Handler() slog.Handler { return slog.NewTextHandler(lineWriter{}, nil) }

// lineWriter writes what slog writes at once, a line, by WriteLine.
type lineWriter struct{}

func (lineWriter) Write(line []byte) (int, error) {
	WriteLine(string(line))
	return len(line), nil
}

// Pattern is where the files RedirectDir makes in dir are, for filepath.Glob: their names sort by time.
func Pattern(dir string) string { return filepath.Join(dir, logPattern) }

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

// install logs to f in place of stderr or the previous file, which it closes.
func install(f io.WriteCloser) {
	mu.Lock()
	defer mu.Unlock()

	setOutput(f)
	if file != nil {
		_ = file.Close()
	}
	file = f
}

// setOutput has every later line written to w; the caller holds mu.
func setOutput(w io.Writer) { logger, output = slog.New(slog.NewTextHandler(w, nil)), w }

// Close closes the log file, if any, and logs to stderr again.
func Close() error {
	mu.Lock()
	defer mu.Unlock()

	setOutput(os.Stderr)
	if file == nil {
		return nil
	}
	err := file.Close()
	file = nil
	return err
}

// Alert shows an error that the runtime logged, in another process, as a desktop alert, unless alerts are off.
func Alert(err error, msg string) { alert(err, msg) }

// alert shows an error that was logged as a desktop alert, unless alerts are off.
func alert(err error, msg string) {
	mu.RLock()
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
		ErrorQuietly(e, i18n.Alert(msg))
	}
}

// WriteLine writes line, which ends in a newline, among those logged: one that another process logged.
func WriteLine(line string) {
	mu.Lock()
	defer mu.Unlock()
	_, _ = io.WriteString(output, line)
}

// Error logs err and shows it as a desktop alert, unless alerts are off.
func Error(err error, msg string, keysAndValues ...any) {
	ErrorQuietly(err, msg, keysAndValues...)
	alert(err, msg)
}

// ErrorQuietly logs err as Error does, without an alert.
func ErrorQuietly(err error, msg string, keysAndValues ...any) {
	mu.RLock()
	defer mu.RUnlock()

	write(slog.LevelError, msg, "err", err, keysAndValues)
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
