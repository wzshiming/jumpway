package privileged

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"

	"github.com/wzshiming/jumpway/log"
)

// Service is the privileged service of this machine, as JumpWay without the privileges uses it.
type Service struct{}

// Prepare installs the service unless this executable, for this user, already is it, which puts up the administrator
// prompt: the error wraps elevate.ErrDenied when that is declined.
func (Service) Prepare(ctx context.Context) error {
	wanted, err := ownRecord()
	if err != nil {
		return err
	}
	if IsInstalled() && installedRecord() == wanted {
		return nil
	}
	log.Info("Install the privileged service, which runs the transparent proxy", "executable", wanted.Executable)
	if err := Install(ctx); err != nil {
		return fmt.Errorf("install the privileged service: %w", err)
	}
	return nil
}

// Dial connects to the service, which starts it when it does not run.
func (Service) Dial(ctx context.Context) (net.Conn, error) {
	socket, err := socketPath()
	if err != nil {
		return nil, err
	}
	if err := startOnDemand(ctx, socket); err != nil {
		return nil, err
	}
	return new(net.Dialer).DialContext(ctx, "unix", socket)
}

// Pending tells whether the service runs, or is to go on by itself once it is started again after a failure.
func (Service) Pending() bool { return IsInstalled() && pending() }

// recordVersion changes with what installService installs, so that JumpWay installs again what an earlier version did.
const recordVersion = 3

// record tells which service is installed.
type record struct {
	Version    int    `json:"version"`
	Executable string `json:"executable"`
	User       string `json:"user"`
}

// ownRecord is that of the service of this executable for this user.
func ownRecord() (record, error) {
	exe, err := selfExecutable()
	if err != nil {
		return record{}, err
	}
	user, err := currentUser()
	return record{Version: recordVersion, Executable: exe, User: user}, err
}

// recordPath is where installHere writes the record, which everyone may read and only administrators write.
func recordPath() (string, error) {
	dir, err := installDir()
	return filepath.Join(dir, "service.json"), err
}

// installedRecord is that of the service that is installed, the zero record when there is none, as an earlier version
// left none.
func installedRecord() record {
	var r record
	path, err := recordPath()
	if err != nil {
		return r
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return r
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return record{}
	}
	return r
}

func writeRecord(r record) error {
	path, err := recordPath()
	if err != nil {
		return err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// StateFile is the file of a Host.StateDir that tells what the service goes on with after a failure.
const StateFile = "runtime.json"

// hasState tells whether there is a StateFile.
func hasState() bool {
	dir, err := stateDir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, StateFile))
	return !errors.Is(err, os.ErrNotExist)
}
