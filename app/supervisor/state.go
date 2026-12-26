package supervisor

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/wzshiming/jumpway/atomicfile"
	"github.com/wzshiming/jumpway/keepalive"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/privileged"
	"github.com/wzshiming/jumpway/privileged/asuser"
)

// The files the app and the runtime tell each other by, in the directory runtime of the config directory: the task, see
// savedPath, and beside it the configuration the app generates, what the runtime made of it, and the lock it holds while it
// runs. Only the user can read them. What the app keeps for its next run is there as well, see settingsFile.
const (
	generatedFile = "config.yaml"
	resultFile    = "result.json"
	lockFile      = "lock"
)

// savedPath is where the app of the config directory dir saves what the runtime is to do.
func savedPath(dir string) string { return filepath.Join(dir, "runtime", privileged.StateFile) }

// beside is the file name of the directory of path, a task.
func beside(path, name string) string { return filepath.Join(filepath.Dir(path), name) }

// task is what the app has a runtime do. It is in a file from when the runtime is to run until it is to run no more: one
// that is started and finds none, or another than it runs once it is told to look, has nothing to do. One that goes on for
// another that failed needs no more either. Its environment may hold secrets.
type task struct {
	// ID tells one from the next.
	ID string `json:"id"`
	// Elevated has the privileged service do it, and nobody else; Admin tells that the app has administrator privileges.
	Elevated bool `json:"elevated,omitempty"`
	Admin    bool `json:"admin,omitempty"`
	// Dir and File are the config directory and the generated configuration.
	Dir  string `json:"dir"`
	File string `json:"file"`
	// Crashes and Logs, unless empty, are the directories the runtime keeps the report of its crash and its log in.
	Crashes string `json:"crashes,omitempty"`
	Logs    string `json:"logs,omitempty"`
	// Environ and WorkDir are those of the app, which a runtime that a service manager starts has not.
	Environ []string `json:"environ"`
	WorkDir string   `json:"work_dir"`
	// Build is the build of the app.
	Build string `json:"build"`
	// Address is set by an earlier JumpWay alone, whose runtime took calls there and knows nothing of the other files.
	Address string `json:"address,omitempty"`
}

// maxState bounds a file the runtime reads of the app, maxConfig the configuration.
const (
	maxState  = 8 << 20
	maxConfig = 64 << 20
)

// readTask reads path as user, or as this process runs for nil.
func readTask(user *asuser.User, path string) (task, error) {
	var t task
	data, err := readFile(user, path, maxState)
	if err == nil {
		err = json.Unmarshal(data, &t)
	}
	return t, err
}

func (t task) write(path string) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return writeFile(nil, path, data)
}

// current tells whether path still holds t.
func (t task) current(user *asuser.User, path string) bool {
	now, err := readTask(user, path)
	return err == nil && now.ID == t.ID
}

// forget removes t from path, as there is nothing left to do.
func (t task) forget(user *asuser.User, path string) {
	if t.current(user, path) {
		_, err := asuser.Do(user, func() (struct{}, error) { return struct{}{}, atomicfile.Remove(path) })
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Warn("Forget what the runtime ran", "path", path, "err", err)
		}
	}
	_, err := asuser.Do(user, func() (struct{}, error) { return struct{}{}, keepalive.End(filepath.Dir(path)) })
	if err != nil {
		log.Warn("Record the clean exit", "err", err)
	}
}

// result is what became of the configuration the runtime took last.
type result struct {
	// ID is that of its task, and PID, Build and Elevated tell the process.
	ID       string `json:"id"`
	PID      int    `json:"pid"`
	Build    string `json:"build,omitempty"`
	Elevated bool   `json:"elevated,omitempty"`
	// Config is the hash of the generated configuration, see hashOf.
	Config string `json:"config"`
	// Refused tells that it was not taken, and the one before, if any, runs on.
	Refused bool `json:"refused,omitempty"`
	// Down tells that nothing runs: the process ends, and what started it starts it again unless the first configuration
	// was refused.
	Down bool `json:"down,omitempty"`
	// Error is why, or else what failed to start of it.
	Error string `json:"error,omitempty"`
	// API and Metrics are where the runtime serves them, as host:port or unix://PATH.
	API     string `json:"api,omitempty"`
	Metrics string `json:"metrics,omitempty"`
	// Files are, by what a runtime with administrator privileges has in their place, the files the configuration names.
	Files map[string]string `json:"files,omitempty"`
}

func readResult(path string) (result, error) {
	var r result
	data, err := readFile(nil, beside(path, resultFile), maxState)
	if err == nil {
		err = json.Unmarshal(data, &r)
	}
	return r, err
}

func (r result) write(user *asuser.User, path string) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return writeFile(user, beside(path, resultFile), data)
}

// writeFile replaces the file at path at once, as user.
func writeFile(user *asuser.User, path string, data []byte) error {
	_, err := asuser.Do(user, func() (struct{}, error) { return struct{}{}, atomicfile.Write(path, data, 0o600) })
	return err
}

// hashOf tells one configuration from the next: each the app writes has a serial of its own.
func hashOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// newID tells one task from the next.
func newID() string { return rand.Text() }
