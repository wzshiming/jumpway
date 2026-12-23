package supervisor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/privileged"
)

// Keeper runs the runtime with the privileges of the app, and starts it again when it fails, whether the app runs or
// not: the service manager of the system.
type Keeper interface {
	// Start runs `jumpway runtime path`, in place of the one it may run already.
	Start(ctx context.Context, path string) error
	// Stop ends what it runs, if anything.
	Stop(ctx context.Context) error
}

// newKeeper is the Keeper of the runtime of the config directory dir: the service manager of the user where there is
// one that outlasts the app, and otherwise a process.
var newKeeper = func(dir string) Keeper {
	if k := systemKeeper(keeperName(dir), dir); k != nil {
		return orProcess{k}
	}
	return processKeeper{}
}

// keeperName names the service of the runtime of the config directory dir.
func keeperName(dir string) string {
	sum := sha256.Sum256([]byte(dir))
	return "JumpWayRuntime-" + hex.EncodeToString(sum[:4])
}

// WithoutServiceManager has a process keep the runtime, for tests to leave the services of the user alone.
func WithoutServiceManager() { newKeeper = func(string) Keeper { return processKeeper{} } }

// orProcess is a Keeper that has a process run what the service manager does not.
type orProcess struct{ Keeper }

func (k orProcess) Start(ctx context.Context, path string) error {
	err := k.Keeper.Start(ctx, path)
	if err == nil || ctx.Err() != nil {
		return err
	}
	log.Warn("Run the runtime by the service manager; a process of JumpWay keeps it running instead", "err", err)
	return processKeeper{}.Start(ctx, path)
}

// processKeeper keeps the runtime running by a process of its own, `jumpway runtime -keep path`, which ends once path
// no longer holds what it was started for: Windows, whose services need administrator privileges, and the systems
// without a service manager for the user have no other.
type processKeeper struct{}

func (processKeeper) Start(_ context.Context, path string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, privileged.RuntimeCommand, keepArgument, path)
	// What the runtime says before the app connects, and the report of a crash.
	cmd.Stderr = os.Stderr
	privileged.HideWindow(cmd)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// Stop does nothing: the process ends by itself.
func (processKeeper) Stop(context.Context) error { return nil }

// keepDelay is how long keep waits before it starts a runtime that failed again. The runtime waits longer by itself
// after failures in a row.
const keepDelay = time.Second

// keep runs the runtime of path, again each time it fails, until it is done, path holds something else, or ctx ends.
func keep(ctx context.Context, path string) error {
	t, err := readTask(nil, path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	for t.current(nil, path) {
		cmd := exec.CommandContext(ctx, exe, privileged.RuntimeCommand, path)
		cmd.Stderr = os.Stderr
		// It stops as it does by itself.
		cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		privileged.HideWindow(cmd)
		if err := cmd.Start(); err != nil {
			return err
		}
		ended := make(chan struct{})
		go t.killLeft(path, cmd, ended)
		err := cmd.Wait()
		close(ended)
		if err == nil || ctx.Err() != nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(keepDelay):
		}
	}
	return nil
}

// killLeft kills cmd, a runtime of path, once it takes longer than stopTimeout to stop after path no longer holds t.
func (t task) killLeft(path string, cmd *exec.Cmd, ended <-chan struct{}) {
	wait := func(d time.Duration) bool {
		select {
		case <-ended:
			return false
		case <-time.After(d):
			return true
		}
	}
	for wait(time.Second) {
		if !t.current(nil, path) {
			if wait(stopTimeout) {
				_ = cmd.Process.Kill()
			}
			return
		}
	}
}
