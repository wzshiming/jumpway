package supervisor

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	boredconfig "github.com/wzshiming/bored/config"
)

// The unix sockets the runtime serves its REST API and its metrics at, for its user alone: see socketsOf, and for a runtime
// with administrator privileges privileged.Host.
const (
	apiSocket     = "api.sock"
	metricsSocket = "metrics.sock"
)

// maxSocketPath is what every system takes of the path of a socket, macOS the least: 104 bytes with one that ends it.
const maxSocketPath = 103

// socketAt is the address of the socket called name in dir.
func socketAt(dir, name string) string { return boredconfig.UnixScheme + filepath.Join(dir, name) }

// socketsOf is the directory of the sockets of the runtime whose task is at path: that of its task, or one of this user for
// temporary files, see ownDir, where the paths would be too long, or others could change what is there meanwhile.
func socketsOf(path string) string {
	dir, err := filepath.Abs(filepath.Dir(path))
	if err == nil && len(filepath.Join(dir, metricsSocket)) <= maxSocketPath && ownerOf(filepath.Dir(dir)) == nil {
		return dir
	}
	sum := sha256.Sum256([]byte(dir))
	return filepath.Join(temporary(), fmt.Sprintf("jumpway-%d-%s", max(os.Geteuid(), 0), hex.EncodeToString(sum[:8])))
}

// socketDirs makes the directory of the sockets conf names where it is not that of the task of j.
func (j *job) socketDirs(conf *boredconfig.Config) error {
	for _, address := range []boredconfig.Address{conf.Admin.API.Listen, conf.Admin.Metrics.Listen} {
		if path := address.Unix(); path != "" && j.private == "" && filepath.Dir(path) != filepath.Dir(j.path) {
			if err := ownDir(filepath.Dir(path)); err != nil {
				return err
			}
		}
	}
	return nil
}

// dropSockets removes the directory socketDirs made for the sockets, which are gone.
func (j *job) dropSockets() {
	if path := boredconfig.Address(j.api).Unix(); path != "" && j.private == "" && filepath.Dir(path) != filepath.Dir(j.path) {
		_ = os.Remove(filepath.Dir(path))
	}
}

// giveSockets gives the sockets of conf, which bored made for the user of its process alone, to the user of j. Only
// administrators can change what is in their directory.
func (j *job) giveSockets(conf *boredconfig.Config) error {
	if j.private == "" || j.user == nil {
		return nil
	}
	for _, address := range []boredconfig.Address{conf.Admin.API.Listen, conf.Admin.Metrics.Listen} {
		if path := address.Unix(); path != "" {
			if err := j.user.Own(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}
