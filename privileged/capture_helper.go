package privileged

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"github.com/wzshiming/elevate"
	"github.com/wzshiming/elevate/connect"
	"github.com/wzshiming/elevate/helper"
	tproxyelevated "github.com/wzshiming/tproxy/elevated"
	tunelevated "github.com/wzshiming/tun/elevated"

	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/tunproxy"
)

// CaptureHelperCommand is the subcommand of jumpway that runs the capture helper: `jumpway capture-helper <where to
// connect>`, the one process with administrator privileges that holds the TUN and the TPROXY capture of the
// transparent proxy, either or both. JumpWay starts it through the privileged service, or the privileged session, the
// first time it opens one of them, and asks it for each: it runs the helper of package tun/elevated and that of
// package tproxy/elevated in itself, as roles, in place of a process each.
const CaptureHelperCommand = "capture-helper"

// captureRoles are the roles of the capture helper, by the command the packages launch their helpers as.
var captureRoles = map[string]func(ctx context.Context, args []string) int{
	tunelevated.Command: tunelevated.Helper,
	tproxyelevated.Command: func(ctx context.Context, args []string) int {
		return tproxyelevated.Helper(ctx, args, tunproxy.RunRelay)
	},
}

// captureHelperIdle is how long the capture helper runs with no role before it exits; JumpWay starts it again for
// the next one.
var captureHelperIdle = 30 * time.Second

// RunCaptureHelper runs the capture helper JumpWay starts as CaptureHelperCommand, with args, its arguments past it,
// and returns its exit code. It connects back to JumpWay and runs a role for each request JumpWay sends, until JumpWay
// closes the connection, as it does by quitting or dying, or no role ran for captureHelperIdle; it ends its roles then,
// which remove what they set up on the system, ctx ending ends them as well.
func RunCaptureHelper(ctx context.Context, args []string) int {
	if !isElevated() {
		_, _ = fmt.Fprintln(os.Stderr, CaptureHelperCommand+": needs administrator privileges")
		return 2
	}
	log.DisableAlerts()
	exe, err := selfExecutable()
	if err != nil {
		return captureHelperFailed(err)
	}
	conn, rest, err := connect.Dial(context.Background(), args)
	if err != nil || len(rest) != 0 {
		if err == nil || errors.Is(err, connect.ErrUsage) {
			_, _ = fmt.Fprintln(os.Stderr, "usage: jumpway "+CaptureHelperCommand+" <where to connect>")
			return 2
		}
		return captureHelperFailed(err)
	}
	if err := serveCaptureHelper(ctx, conn, exe, captureRoles, captureHelperIdle); err != nil {
		return captureHelperFailed(err)
	}
	return 0
}

func captureHelperFailed(err error) int {
	_, _ = fmt.Fprintln(os.Stderr, CaptureHelperCommand+":", err)
	return 1
}

// serveCaptureHelper runs a role of roles for each request of conn until conn ends, ctx ends or no role ran for idle,
// and then ends the roles that run and waits for them.
func serveCaptureHelper(ctx context.Context, conn net.Conn, exe string, roles map[string]func(context.Context, []string) int, idle time.Duration) error {
	ctx, cancel := context.WithCancel(ctx)
	r := &roleRunner{ctx: ctx, roles: roles, idle: make(chan struct{}, 1)}
	defer func() {
		cancel()
		_ = conn.Close()
		r.wg.Wait()
	}()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	go r.closeWhenIdle(ctx, conn, idle)
	commands := make([]string, 0, len(roles))
	for command := range roles {
		commands = append(commands, command)
	}
	return serveSession(conn, exe, commands, r.start)
}

// roleRunner runs the roles of the capture helper.
type roleRunner struct {
	ctx   context.Context
	roles map[string]func(context.Context, []string) int
	wg    sync.WaitGroup

	mu      sync.Mutex
	running int
	// idle is signalled each time no role runs any more.
	idle chan struct{}
}

// start runs the role of args, args[0], with the rest of them, and replies that it started and, once it returns, its code.
func (r *roleRunner) start(replies *replyWriter, id uint64, _ string, args []string) {
	run := r.roles[args[0]]
	r.mu.Lock()
	r.running++
	r.mu.Unlock()
	replies.send(sessionReply{ID: id, Started: true})
	r.wg.Go(func() {
		code := run(r.ctx, args[1:])
		replies.send(sessionReply{ID: id, Exited: true, Code: code})
		r.mu.Lock()
		r.running--
		none := r.running == 0
		r.mu.Unlock()
		if none {
			select {
			case r.idle <- struct{}{}:
			default:
			}
		}
	})
}

// closeWhenIdle closes conn once no role ran for idle, which ends serveSession.
func (r *roleRunner) closeWhenIdle(ctx context.Context, conn net.Conn, idle time.Duration) {
	timer := time.NewTimer(idle)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.idle:
			timer.Reset(idle)
		case <-timer.C:
			r.mu.Lock()
			running := r.running
			r.mu.Unlock()
			if running == 0 {
				_ = conn.Close()
				return
			}
			timer.Reset(idle)
		}
	}
}

// captureHelperLauncher is the elevate.Launcher of the helpers of packages tun/elevated and tproxy/elevated: it asks
// the capture helper to run each as a role, starting the capture helper with launch first when none runs, and again
// once the one that ran exited.
func captureHelperLauncher(launch elevate.Launcher) elevate.Launcher {
	l := &sessionLauncher{start: func(ctx context.Context) (net.Conn, error) {
		h, err := (&helper.Launcher{Launch: launch}).Start(ctx, CaptureHelperCommand, nil)
		if err != nil {
			return nil, err
		}
		return h.Conn(), nil
	}}
	return l.Launch
}
