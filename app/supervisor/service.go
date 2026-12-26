package supervisor

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wzshiming/jumpway/atomicfile"
	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/privileged"
	"github.com/wzshiming/jumpway/privileged/asuser"
)

// The app tells the privileged service what a signal tells the runtime of the user, which may not signal this one: to look
// at its task again. It connects to the socket, which starts the service on demand, writes one line, the path of the task,
// and closes the connection. All else the service tells and is told by the files beside the task.

// pointer is what the service goes on with after a failure: the task, and its user, see asuser.Again, empty when there is
// nobody to tell apart. It is in the state directory for as long as there is something to go on with.
type pointer struct {
	Path string `json:"path"`
	User string `json:"user,omitempty"`
}

// Serve runs the runtime as the privileged service: it goes on with what a run before it failed at, or waits for the app
// of the user of host to tell it what to run. It returns nil once that is done, or nobody told it anything in time.
func Serve(ctx context.Context, host privileged.Host) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	saved := filepath.Join(host.StateDir, privileged.StateFile)
	told := make(chan greeting)
	go greet(ctx, host, told)
	end := func() error {
		if err := atomicfile.Remove(saved); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Warn("Forget what the privileged service ran", "err", err)
		}
		return keepalive.End(host.StateDir)
	}

	var before pointer
	data, err := os.ReadFile(saved)
	if err == nil {
		err = json.Unmarshal(data, &before)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Warn("Go on with what the privileged service ran", "err", err)
	}
	var again, idle <-chan time.Time
	switch {
	case err == nil:
		again = time.After(backOff(host.StateDir))
	case host.Idle > 0:
		idle = time.After(host.Idle)
	}
	var (
		path string
		user *asuser.User
	)
	select {
	case <-ctx.Done():
		return end()
	case <-idle:
		return nil
	case <-again:
		path = before.Path
		if before.User != "" {
			if user, err = asuser.Again(before.User, host.User); err != nil {
				// As a user of Windows who logged off since: there is nobody to do it for.
				log.Warn("Go on with what the privileged service ran", "err", err)
				return end()
			}
		}
	case g := <-told:
		path = g.path
		user, err = asuser.Of(g.conn)
		_ = g.conn.Close()
		if err != nil {
			return err
		}
		p := pointer{Path: path}
		if user != nil {
			p.User = user.String()
		}
		data, err := json.Marshal(p)
		if err == nil {
			err = atomicfile.Write(saved, data, 0o600)
		}
		if err != nil {
			return err
		}
		if again == nil {
			_ = backOff(host.StateDir)
		}
	}

	reloads := make(chan struct{}, 1)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case next := <-told:
				if next.path != path {
					next.refuse()
				} else {
					select {
					case reloads <- struct{}{}:
					default:
					}
				}
				_ = next.conn.Close()
			}
		}
	}()
	if err := (&job{path: path, reloads: reloads, private: host.PrivateDir, sockets: host.SocketDir, user: user}).run(ctx); err != nil {
		return err
	}
	return end()
}

// greeting is a connection of the app, which who is told of it closes, and what it told: the path of a task.
type greeting struct {
	path string
	conn net.Conn
}

// refuse tells the app of a task that the service runs another one.
func (g greeting) refuse() {
	user, err := asuser.Of(g.conn)
	if err != nil {
		log.Warn("Refuse to run another configuration", "err", err)
		return
	}
	t, err := readTask(user, g.path)
	if err != nil || !t.Elevated {
		return
	}
	data, err := readFile(user, t.File, maxConfig)
	if err != nil {
		return
	}
	r := result{ID: t.ID, PID: os.Getpid(), Build: t.Build, Elevated: true, Config: hashOf(data), Refused: true, Down: true,
		Error: "the privileged service runs for another configuration"}
	if err := r.write(user, g.path); err != nil {
		log.Warn("Refuse to run another configuration", "err", err)
	}
}

const (
	// greetTimeout bounds how long an app that connected takes to tell what it wants, and maxGreeting what it tells.
	greetTimeout = 10 * time.Second
	maxGreeting  = 64 << 10
)

// greet has told get what the connections of the user of host tell, until ctx is done.
func greet(ctx context.Context, host privileged.Host, told chan<- greeting) {
	context.AfterFunc(ctx, func() { _ = host.Listener.Close() })
	for {
		conn, err := host.Listener.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			log.Warn("Accept a connection of JumpWay", "err", err)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		go func() {
			id, err := asuser.Peer(conn)
			if err != nil || id != host.User {
				log.Info("Refuse a connection to the privileged service", "user", id, "err", err)
				_ = conn.Close()
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(greetTimeout))
			line, err := bufio.NewReader(io.LimitReader(conn, maxGreeting)).ReadString('\n')
			g := greeting{path: strings.TrimSuffix(line, "\n"), conn: conn}
			if err != nil || !filepath.IsAbs(g.path) {
				// As one that only asks whether the service answers.
				_ = conn.Close()
				return
			}
			select {
			case told <- g:
			case <-ctx.Done():
				_ = conn.Close()
			}
		}()
	}
}
