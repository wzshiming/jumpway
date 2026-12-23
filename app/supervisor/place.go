package supervisor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	headless "github.com/wzshiming/jumpway/app/bored"
	"github.com/wzshiming/jumpway/app/systemproxy"
	"github.com/wzshiming/jumpway/atomicfile"
	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/privileged"
)

// buildOf tells the executable of this process from every other; a variable for the tests.
var buildOf = func() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// place is where the runtime of a config directory is told what to do, and by whom it is run.
type place struct {
	// path is that of the task.
	path       string
	keeper     func() Keeper
	privileged Privileged
}

// state is what the files of a place tell.
type state struct {
	// held tells that the process pid runs.
	held bool
	pid  int
	// task is the zero one when there is none, and so is result.
	task   task
	result result
}

func (p place) look() state {
	var s state
	s.pid, s.held = lockHolder(beside(p.path, lockFile))
	s.task, _ = readTask(nil, p.path)
	s.result, _ = readResult(p.path)
	return s
}

// told tells whether the result is of the process that runs, which so is past its start.
func (s state) told() bool { return s.held && s.pid != 0 && s.result.PID == s.pid }

// serves tells whether the process runs a configuration for the task.
func (s state) serves() bool { return s.told() && s.result.ID == s.task.ID && !s.result.Down }

// elevated tells whether the privileged service is the one that runs, or is to.
func (s state) elevated() bool { return s.task.Elevated || s.told() && s.result.Elevated }

// nudge has the runtime look at its task and at its configuration again.
func (p place) nudge(ctx context.Context, elevated bool) error {
	if elevated {
		return p.greet(ctx, p.path)
	}
	// Nobody else is signalled: the process that holds the lock told that it is the runtime. One that starts yet reads
	// both by itself, and is told again if it did too early.
	if s := p.look(); s.told() && !s.result.Elevated {
		return headless.SendReload(s.pid)
	}
	return nil
}

// greetWait bounds how long the privileged service takes to read what it is told.
const greetWait = 5 * time.Second

// greet tells the privileged service line, which starts it, and waits until it read it or ended.
func (p place) greet(ctx context.Context, line string) error {
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	conn, err := p.privileged.Dial(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(greetWait))
	if _, err := io.WriteString(conn, line+"\n"); err == nil {
		// One that is about to end does not answer: it is told again.
		_, _ = conn.Read(make([]byte, 1))
	}
	return nil
}

// discard leaves what runs, or is to start again, nothing to do.
func (p place) discard() {
	if err := atomicfile.Remove(p.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Warn("Forget what the runtime ran", "path", p.path, "err", err)
	}
	if err := keepalive.End(beside(p.path, ".")); err != nil {
		log.Warn("Record the clean exit", "err", err)
	}
}

// stoppedFile is beside the task once StopRunning stopped the rules, until an app applies a configuration: one that waits
// to try a start again has no task to miss.
const stoppedFile = "stopped"

func (p place) markStopped() {
	path := beside(p.path, stoppedFile)
	if err := writeFile(ownerOf(filepath.Dir(path)), path, nil); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Warn("Tell that the rules are stopped", "err", err)
	}
}

func (p place) markedStopped() bool {
	_, err := os.Stat(beside(p.path, stoppedFile))
	return err == nil
}

func (p place) unmarkStopped() {
	if err := atomicfile.Remove(beside(p.path, stoppedFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Warn("Forget that the rules were stopped", "err", err)
	}
}

// end stops the runtime, by the service manager where it does not stop by itself and the app may, and sees to it that none
// comes back that failed.
func (p place) end() error {
	before := p.look()
	p.discard()
	elevated := before.elevated()
	if !before.held {
		if before.task.ID != "" && !elevated {
			p.stopKept()
		}
		if elevated {
			p.endWaiting(0)
		}
		return nil
	}
	if p.ended(stopTimeout, elevated) {
		if elevated {
			// It may have failed rather.
			p.endWaiting(time.Second)
		}
		return nil
	}
	if !elevated {
		p.stopKept()
		if p.ended(greetWait, false) {
			return nil
		}
	}
	return errors.New("the runtime did not stop")
}

// endWaiting has the privileged service not go on, which waits after a failure if it is still to after d.
func (p place) endWaiting(d time.Duration) {
	for start := time.Now(); p.privileged.Pending(); time.Sleep(10 * time.Millisecond) {
		if time.Since(start) < d {
			continue
		}
		if err := p.nudge(context.Background(), true); err != nil {
			log.Warn("Stop the privileged service", "err", err)
		}
		return
	}
}

// ended waits for the runtime that has nothing to do any more to end, for no longer than d, and tells whether it did.
func (p place) ended(d time.Duration, elevated bool) bool {
	var nudged time.Time
	for start := time.Now(); ; time.Sleep(10 * time.Millisecond) {
		if _, held := lockHolder(beside(p.path, lockFile)); !held {
			return true
		}
		if time.Since(start) > d {
			return false
		}
		if time.Since(nudged) > nudgeAgain {
			nudged = time.Now()
			if err := p.nudge(context.Background(), elevated); err != nil {
				log.Warn("Stop the runtime", "err", err)
			}
		}
	}
}

// stopKept has the keeper stop what it runs, and not start it again.
func (p place) stopKept() {
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	if err := p.keeper().Stop(ctx); err != nil {
		log.Info("Stop the service of the runtime", "err", err)
	}
}

// endEarlier stops the runtime an earlier JumpWay left, which holds no lock and knows no signal: its keeper ends it once
// its task is gone, and its privileged service once it is told to forget it, as a new one does not understand.
func (p place) endEarlier() {
	before := p.look()
	if before.held {
		return
	}
	if p.privileged.Pending() && !before.task.Elevated {
		if err := p.greet(context.Background(), `{"forget":true}`); err != nil {
			log.Warn("Stop the privileged service", "err", err)
		}
	}
	if before.task.Address == "" {
		return
	}
	log.Info("Stop the runtime of an earlier JumpWay", "address", before.task.Address)
	p.discard()
	p.stopKept()
	for start := time.Now(); listens(before.task.Address) && time.Since(start) < stopTimeout+greetWait; {
		time.Sleep(50 * time.Millisecond)
	}
}

// listens tells whether something does at address, a host:port.
func listens(address string) bool {
	conn, err := net.DialTimeout("tcp", address, time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// StopRunning stops the runtime an app with the config directory dir left running, puts the system proxy back, and tells
// whether there was one.
func StopRunning(dir string) (bool, error) {
	p := place{path: savedPath(dir), keeper: func() Keeper { return newKeeper(dir) }, privileged: privileged.Service{}}
	p.endEarlier()
	before := p.look()
	p.markStopped()
	err := p.end()
	if ownerOf(filepath.Dir(p.path)) != nil {
		// This user has settings of their own.
		if _, on, _ := systemproxy.Read(dir); on {
			err = errors.Join(err, errors.New("the system proxy is left as it is, which only its user can put back"))
		}
		return before.held, err
	}
	before.task.Dir = dir
	return before.held, errors.Join(err, before.task.putBackSystemProxy())
}
