package keepalive

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// runFile is the file, in a directory of the program's own, that is there while a run lasts and that a clean exit
// removes: one that a run finds tells that the run before failed.
const runFile = "run.json"

const (
	// MaxBackoff is the longest that a run waits, after failures in a row, before it starts its work; see Begin.
	MaxBackoff = 5 * time.Minute
	// quickRun is how long a run lasts at most for its failure to follow the one of the run before in a series of
	// failures: a run that lasts longer starts the count over.
	quickRun = time.Minute
	// firstBackoff is how long a run waits after two failures in a row; the wait doubles with each further one.
	firstBackoff = time.Second
)

// runState is what runFile holds.
type runState struct {
	// Started is when the run started its work, after its wait.
	Started time.Time `json:"started"`
	// Failures counts the runs in a row before it that failed.
	Failures int `json:"failures"`
}

// Begin records in dir that a run begins and returns how long it should wait before it starts its work.
//
// The service manager starts JumpWay again a second after it fails, and none of them backs off on every system:
// launchd never does, nor systemd before 254. So the run waits itself: not at all after a clean exit or a single
// failure, then from one second, doubling for each further run in a row that failed within a minute, up to
// MaxBackoff.
func Begin(dir string) (time.Duration, error) { return begin(dir, time.Now()) }

func begin(dir string, now time.Time) (time.Duration, error) {
	path := filepath.Join(dir, runFile)
	failures := 0
	if data, err := os.ReadFile(path); err == nil {
		failures = 1
		var last runState
		// A run killed during its wait started after now, which counts as quick.
		if json.Unmarshal(data, &last) == nil && now.Sub(last.Started) < quickRun {
			failures = last.Failures + 1
		}
	}
	wait := backoff(failures)
	data, err := json.Marshal(runState{Started: now.Add(wait), Failures: failures})
	if err == nil {
		err = os.MkdirAll(dir, 0o755)
	}
	if err == nil {
		err = os.WriteFile(path, data, 0o644)
	}
	return wait, err
}

// backoff is how long a run waits after failures runs in a row failed quickly.
func backoff(failures int) time.Duration {
	if failures < 2 {
		return 0
	}
	wait := firstBackoff
	for i := 2; i < failures && wait < MaxBackoff; i++ {
		wait *= 2
	}
	return min(wait, MaxBackoff)
}

// End records in dir that the run that Begin recorded ended cleanly.
func End(dir string) error {
	err := os.Remove(filepath.Join(dir, runFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
