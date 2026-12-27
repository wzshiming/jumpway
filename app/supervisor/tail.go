package supervisor

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/wzshiming/jumpway/log"
)

// logsBelow is where the runtime logs and keeps the reports of its crashes, apart from those of the app in logs; empty
// when that is.
func logsBelow(logs string) string {
	if logs == "" {
		return ""
	}
	return filepath.Join(logs, "runtime")
}

// tailInterval is how often the log of the runtime is looked at.
const tailInterval = 250 * time.Millisecond

// tail writes what the runtime logs to dir from now on among the lines of the app, and shows its errors as alerts, as those
// of the app are, until ctx is done.
func tail(ctx context.Context, dir func() string) {
	t := tailer{}
	t.skip(dir())
	for {
		t.read(dir())
		select {
		case <-ctx.Done():
			return
		case <-time.After(tailInterval):
		}
	}
}

// tailer is how far the log is read: up to offset of path, but for rest, a line that is not whole yet.
type tailer struct {
	path   string
	offset int64
	rest   string
}

// files are the log files in dir, the newest last.
func (*tailer) files(dir string) []string {
	if dir == "" {
		return nil
	}
	files, _ := filepath.Glob(log.Pattern(dir))
	return files
}

// skip has what dir holds already be read.
func (t *tailer) skip(dir string) {
	if files := t.files(dir); len(files) != 0 {
		t.path = files[len(files)-1]
		if info, err := os.Stat(t.path); err == nil {
			t.offset = info.Size()
		}
	}
}

// read passes on the lines since it was called last.
func (t *tailer) read(dir string) {
	files := t.files(dir)
	for _, path := range files {
		if path < t.path && filepath.Dir(path) == filepath.Dir(t.path) {
			continue
		}
		if path != t.path {
			*t = tailer{path: path}
		}
		data, err := t.next()
		if err != nil {
			continue
		}
		t.offset += int64(len(data))
		lines := t.rest + string(data)
		end := strings.LastIndexByte(lines, '\n') + 1
		t.rest = lines[end:]
		for line := range strings.Lines(lines[:end]) {
			log.WriteLine(line)
			if message, err := errorOf(line); message != "" {
				log.Alert(err, message)
			}
		}
	}
}

// maxTail bounds what is read of the log at once.
const maxTail = 1 << 20

func (t *tailer) next() ([]byte, error) {
	file, size, err := openFile(nil, t.path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if size < t.offset {
		// Another run began it anew within the same second.
		t.offset, t.rest = 0, ""
	}
	return io.ReadAll(io.NewSectionReader(file, t.offset, maxTail))
}

// errorOf is the message and the error of line, as slog.TextHandler writes a record, if it is one of an error.
func errorOf(line string) (message string, err error) {
	if !strings.Contains(line, " level=ERROR ") {
		return "", nil
	}
	fields := map[string]string{}
	for line = strings.TrimSpace(line); line != ""; line = strings.TrimPrefix(line, " ") {
		key, rest, ok := strings.Cut(line, "=")
		if !ok {
			break
		}
		value, after, _ := strings.Cut(rest, " ")
		if quoted, bad := strconv.QuotedPrefix(rest); bad == nil {
			value, _ = strconv.Unquote(quoted)
			after = rest[len(quoted):]
		}
		if _, ok := fields[key]; !ok {
			fields[key] = value
		}
		line = after
	}
	if fields["level"] != "ERROR" {
		return "", nil
	}
	if text := fields["err"]; text != "" {
		err = errors.New(text)
	}
	return fields["msg"], err
}
