package privileged

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wzshiming/elevate/connect"

	"github.com/wzshiming/jumpway/appimage"
	"github.com/wzshiming/jumpway/log"
)

// sessionStderrLimit is how much of the end of a helper's standard error the session reports.
const sessionStderrLimit = 4 << 10

// RunSession runs the session JumpWay starts as SessionCommand, with args, its arguments past SessionCommand, and
// returns its exit code. It connects back to JumpWay and starts its own executable for each request JumpWay sends, as
// one of sessionCommands alone, until JumpWay closes the connection, as it does by quitting or dying.
func RunSession(args []string) int {
	if !isElevated() {
		_, _ = fmt.Fprintln(os.Stderr, SessionCommand+": needs administrator privileges")
		return 2
	}
	log.DisableAlerts()
	exe, err := selfExecutable()
	if err != nil {
		return sessionFailed(err)
	}
	conn, rest, err := connect.Dial(context.Background(), args)
	if err != nil || len(rest) != 0 {
		if err == nil || errors.Is(err, connect.ErrUsage) {
			_, _ = fmt.Fprintln(os.Stderr, "usage: jumpway "+SessionCommand+" <where to connect>")
			return 2
		}
		return sessionFailed(err)
	}
	defer func() { _ = conn.Close() }()
	if err := serveSession(conn, exe, appimage.File(), sessionCommands); err != nil {
		return sessionFailed(err)
	}
	return 0
}

// sessionFailed reports err on standard error and returns the exit code of a failed session, 1.
func sessionFailed(err error) int {
	_, _ = fmt.Fprintln(os.Stderr, SessionCommand+":", err)
	return 1
}

// serveSession starts exe for each request of conn, with arguments that begin with one of commands, and reports when
// it started and how it exited, until conn ends; it returns nil then. The helpers outlive it. A request names exe, or
// image, the AppImage exe runs from, unless image is empty.
func serveSession(conn io.ReadWriter, exe, image string, commands []string) error {
	names := []string{exe}
	if image != "" {
		names = append(names, image)
	}
	selves := make([]os.FileInfo, 0, len(names))
	for _, name := range names {
		info, err := os.Stat(name)
		if err != nil {
			return err
		}
		selves = append(selves, info)
	}
	replies := newReplyWriter(conn)
	dec := json.NewDecoder(conn)
	for {
		var req sessionRequest
		if err := dec.Decode(&req); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("read a request: %w", err)
		}
		if len(req.Args) == 0 || !slices.Contains(commands, req.Args[0]) {
			replies.send(sessionReply{ID: req.ID, Error: "the helper's arguments do not begin with a command the session allows"})
			continue
		}
		// The session runs nothing but its own executable, the one JumpWay asked for: by its AppImage, when JumpWay runs
		// from one, as the session cannot read JumpWay's mount of it.
		if info, err := os.Stat(req.Exe); err != nil || !slices.ContainsFunc(selves, func(self os.FileInfo) bool { return os.SameFile(self, info) }) {
			replies.send(sessionReply{ID: req.ID, Error: fmt.Sprintf("%q is not the executable the session runs", req.Exe)})
			continue
		}
		startHelper(replies, req.ID, exe, req.Args)
	}
}

// startHelper starts exe with args for the request of id, and replies that it started, or why not, and then, from
// the background, how it exited.
func startHelper(replies *replyWriter, id uint64, exe string, args []string) {
	stderr := &tailWriter{limit: sessionStderrLimit}
	cmd := exec.Command(exe, args...)
	cmd.Stderr = stderr
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		replies.send(sessionReply{ID: id, Error: err.Error()})
		return
	}
	replies.send(sessionReply{ID: id, Started: true})
	go func() {
		code := 0
		if err := cmd.Wait(); err != nil {
			code = -1
			if ee, ok := errors.AsType[*exec.ExitError](err); ok {
				code = ee.ExitCode()
			}
		}
		replies.send(sessionReply{ID: id, Exited: true, Code: code, Stderr: stderr.String()})
	}()
}

// replyWriter sends the session's replies on its connection one at a time, as the helpers that exit meanwhile send
// theirs too, each within writeTimeout when the connection has deadlines.
type replyWriter struct {
	mu   sync.Mutex
	conn io.Writer
	enc  *json.Encoder
}

func newReplyWriter(conn io.Writer) *replyWriter {
	return &replyWriter{conn: conn, enc: json.NewEncoder(conn)}
}

// send writes r; a reply that cannot be written is dropped.
func (w *replyWriter) send(r sessionReply) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if d, ok := w.conn.(interface{ SetWriteDeadline(time.Time) error }); ok {
		_ = d.SetWriteDeadline(time.Now().Add(writeTimeout))
		defer func() { _ = d.SetWriteDeadline(time.Time{}) }()
	}
	_ = w.enc.Encode(r)
}

// tailWriter keeps the last limit bytes written to it.
type tailWriter struct {
	mu    sync.Mutex
	limit int
	buf   []byte
}

func (w *tailWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	if over := len(w.buf) - w.limit; over > 0 {
		w.buf = append(w.buf[:0], w.buf[over:]...)
	}
	return len(p), nil
}

// String returns what was kept, less the spaces around it.
func (w *tailWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.TrimSpace(string(w.buf))
}
