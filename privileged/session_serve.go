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

	"github.com/wzshiming/elevate"
	"github.com/wzshiming/elevate/connect"

	"github.com/wzshiming/jumpway/log"
)

// sessionStderrLimit is how much of the end of a helper's standard error the session reports.
const sessionStderrLimit = 4 << 10

// isElevated reports whether the process has administrator privileges; tests replace it.
var isElevated = elevate.IsElevated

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
		_, _ = fmt.Fprintln(os.Stderr, SessionCommand+":", err)
		return 1
	}
	conn, rest, err := connect.Dial(context.Background(), args)
	if err != nil || len(rest) != 0 {
		if err == nil || errors.Is(err, connect.ErrUsage) {
			_, _ = fmt.Fprintln(os.Stderr, "usage: jumpway "+SessionCommand+" <where to connect>")
			return 2
		}
		_, _ = fmt.Fprintln(os.Stderr, SessionCommand+":", err)
		return 1
	}
	defer func() { _ = conn.Close() }()
	if err := serveSession(conn, exe, sessionCommands); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, SessionCommand+":", err)
		return 1
	}
	return 0
}

// serveSession starts exe for each request of conn, with arguments that begin with one of commands, and reports when
// it started and how it exited, until conn ends; it returns nil then. The helpers outlive it.
func serveSession(conn io.ReadWriter, exe string, commands []string) error {
	self, err := os.Stat(exe)
	if err != nil {
		return err
	}
	var wmu sync.Mutex
	enc := json.NewEncoder(conn)
	send := func(r sessionReply) {
		wmu.Lock()
		defer wmu.Unlock()
		if d, ok := conn.(interface{ SetWriteDeadline(time.Time) error }); ok {
			_ = d.SetWriteDeadline(time.Now().Add(10 * time.Second))
			defer func() { _ = d.SetWriteDeadline(time.Time{}) }()
		}
		_ = enc.Encode(r)
	}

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
			send(sessionReply{ID: req.ID, Error: "the helper's arguments do not begin with a command the session allows"})
			continue
		}
		// The session runs nothing but its own executable, the one JumpWay asked for.
		if info, err := os.Stat(req.Exe); err != nil || !os.SameFile(self, info) {
			send(sessionReply{ID: req.ID, Error: fmt.Sprintf("%q is not the executable the session runs", req.Exe)})
			continue
		}
		stderr := &tailWriter{limit: sessionStderrLimit}
		cmd := exec.Command(exe, req.Args...)
		cmd.Stderr = stderr
		hideWindow(cmd)
		if err := cmd.Start(); err != nil {
			send(sessionReply{ID: req.ID, Error: err.Error()})
			continue
		}
		send(sessionReply{ID: req.ID, Started: true})
		go func(id uint64) {
			code := 0
			if err := cmd.Wait(); err != nil {
				code = -1
				if ee, ok := errors.AsType[*exec.ExitError](err); ok {
					code = ee.ExitCode()
				}
			}
			send(sessionReply{ID: id, Exited: true, Code: code, Stderr: stderr.String()})
		}(req.ID)
	}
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
