package supervisor

import (
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/wzshiming/jumpway/privileged/asuser"
)

// The runtime of a config directory holds a lock while it runs, whoever it runs as, so that there is one alone, and the
// app knows whether there is: what is in a file outlasts a crash, and the ID of a process is used again. The file holds
// the ID of the process, and is never removed.

// errLocked is of a runtime that finds another one running.
var errLocked = errors.New("another runtime of the config directory runs")

// lockWait is how long a runtime tries to get the lock: that before it may be about to end, and the app looks whether it
// is held by taking it for a moment.
const lockWait = time.Second

// takeLock holds the lock at path, opened as user, until release.
func takeLock(user *asuser.User, path string) (release func(), err error) {
	file, err := asuser.Do(user, func() (*os.File, error) { return openLock(path, true) })
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = &os.PathError{Op: "lock", Path: path, Err: errors.New("not a regular file")}
	}
	for start := time.Now(); err == nil; time.Sleep(20 * time.Millisecond) {
		var locked bool
		if locked, err = tryLock(file, false); locked {
			break
		}
		if err == nil && time.Since(start) > lockWait {
			err = errLocked
		}
	}
	if err == nil {
		err = file.Truncate(0)
	}
	if err == nil {
		_, err = file.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0)
	}
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return func() { _ = file.Close() }, nil
}

// lockHolder tells whether the lock at path is held, and the process that holds it.
func lockHolder(path string) (pid int, held bool) {
	file, err := openLock(path, false)
	if err != nil {
		return 0, false
	}
	defer file.Close()
	if free, err := tryLock(file, true); free || err != nil {
		return 0, false
	}
	text, err := io.ReadAll(io.LimitReader(file, 32))
	if err != nil {
		return 0, true
	}
	pid, _ = strconv.Atoi(strings.TrimSpace(string(text)))
	return pid, true
}
