// Package watchdog ends a process that hangs, so that the OS service starts it again, as it does after a crash.
//
// A hang, such as a deadlock, keeps the process running while it no longer does its work, and no service manager
// sees it. Run checks the parts of the process that a hang would stop, on a timer; when one stays without answer it
// panics with the stacks of every goroutine, which package log keeps as the report of the crash, and the service
// manager starts the process again. Where systemd watches the service (WatchdogSec), Run also tells it that the
// process is alive while every check passes, so that systemd ends a process that hangs as a whole, the watchdog too.
package watchdog

import (
	"context"
	"fmt"
	"runtime/debug"
	"time"

	"github.com/wzshiming/jumpway/log"
)

// Probe checks a part of the process that a hang would stop.
type Probe struct {
	// Name names the part in the log and the report of the crash.
	Name string
	// Check returns nil while the part answers; it is given Timeout to.
	Check func(ctx context.Context) error
}

// The timing of Run. A probe that fails every check ends the process within Interval*Failures+Timeout of the last
// round that passed; the systemd watchdog that package keepalive sets up waits longer, so that this panic, whose
// report names what hung, comes first. A test of package keepalive checks it.
const (
	// Interval is how often Run checks.
	Interval = 30 * time.Second
	// Timeout is how long a check may take.
	Timeout = 20 * time.Second
	// Failures is how many checks of a probe in a row fail before Run takes the process for hung: about two minutes.
	Failures = 4
)

// monitor is Run with its timing and its ends replaceable in tests.
type monitor struct {
	interval, timeout time.Duration
	failures          int
	// hung ends the process that a probe found hung, after it failed failures checks in a row.
	hung func(name string, failures int, err error)
	// alive tells the service manager that the process is alive.
	alive func()
}

// Run checks the probes every Interval until ctx is done. When a probe fails Failures times in a row, it panics with the
// stacks of every goroutine. With no probes, it only tells the service manager that the process is alive.
func Run(ctx context.Context, probes ...Probe) {
	m := monitor{interval: Interval, timeout: Timeout, failures: Failures, hung: panicHung, alive: notifyAlive}
	m.run(ctx, probes)
}

func (m monitor) run(ctx context.Context, probes []Probe) {
	m.alive()
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()
	failed := make([]int, len(probes))
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		errs := m.checkAll(ctx, probes)
		healthy := true
		for i, probe := range probes {
			// A check that failed as Run stops is no sign of a hang.
			if ctx.Err() != nil {
				return
			}
			err := errs[i]
			if err == nil {
				failed[i] = 0
				continue
			}
			healthy = false
			failed[i]++
			log.Warn("Watchdog check failed", "probe", probe.Name, "failures", failed[i], "of", m.failures, "err", err)
			if failed[i] >= m.failures {
				m.hung(probe.Name, failed[i], err)
				return
			}
		}
		if healthy {
			m.alive()
		}
	}
}

// checkAll checks every probe at once and returns their results in the order of probes. It returns within
// m.timeout, as each check does.
func (m monitor) checkAll(ctx context.Context, probes []Probe) []error {
	results := make([]chan error, len(probes))
	for i, probe := range probes {
		results[i] = make(chan error, 1)
		go func() { results[i] <- check(ctx, probe, m.timeout) }()
	}
	errs := make([]error, len(probes))
	for i := range results {
		errs[i] = <-results[i]
	}
	return errs
}

// check runs probe for timeout at most; a check that does not return in time fails, and is left to return.
func check(ctx context.Context, probe Probe, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- probe.Check(ctx) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return fmt.Errorf("no answer within %v", timeout)
	}
}

// panicHung ends the process with a panic whose report holds the stacks of every goroutine, to tell where it hung.
func panicHung(name string, failures int, err error) {
	log.Warn("Watchdog: the process hangs, ending it to start again", "probe", name, "err", err)
	debug.SetTraceback("all")
	panic(fmt.Sprintf("watchdog: %s failed %d checks in a row, the last: %v; the stacks of every goroutine follow",
		name, failures, err))
}
