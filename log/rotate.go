package log

import (
	"os"
	"path/filepath"
	"sync"
	"time"
)

// rotatingFile is the log file of a directory: once a line would take it past max, the lines go to a new file of the
// directory named after the time, and the oldest files go, as RedirectDir removes them.
type rotatingFile struct {
	dir string
	max int64
	now func() time.Time
	// do does what touches the directory, see RedirectDirAs.
	do func(func() error) error

	// mu guards the file the lines go to, its path and its size.
	mu   sync.Mutex
	path string
	file *os.File
	size int64
}

// Write writes p, one line of the log as slog writes each, to the current file, after moving on to a new one if p
// would take it past max.
func (r *rotatingFile) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.size > 0 && r.size+int64(len(p)) > r.max {
		r.rotate()
	}
	n, err := r.file.Write(p)
	r.size += int64(n)
	return n, err
}

// rotate moves on to a new file, unless one named after the current second exists: the lines then keep going to the
// current file, until a later line finds a new name.
func (r *rotatingFile) rotate() {
	path := filepath.Join(r.dir, r.now().Format(stampLayout)+".log")
	var f *os.File
	err := r.do(func() (err error) {
		f, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
		return err
	})
	if err != nil {
		return
	}
	_ = r.file.Close()
	r.path, r.file, r.size = path, f, 0
	r.prune()
}

// prune removes the oldest files of the directory.
func (r *rotatingFile) prune() {
	_ = r.do(func() error {
		pruneOldest(r.dir, logPattern, keepLogs)
		return nil
	})
}

// current is the path of the file the lines go to.
func (r *rotatingFile) current() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.path
}

// Close closes the current file.
func (r *rotatingFile) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.file.Close()
}
