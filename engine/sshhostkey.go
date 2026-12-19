package engine

import (
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/log"
	"github.com/wzshiming/jumpway/proxy"
)

// loadSSHHostKey gives the SSH servers of the rules the host key kept in configDir, made there at the first start,
// so that SSH clients see the same host from one start to the next. A key file that is broken is replaced, and one
// that cannot be written leaves the key of this run only; both are logged, and neither stops the engine.
func loadSSHHostKey(configDir string) {
	path := config.SSHHostKeyPath(configDir)
	key, err := config.LoadSSHHostKey(path)
	if err != nil {
		log.Warn("Load the SSH host key, a new one is used", "path", path, "err", err)
	}
	if key == nil {
		return
	}
	if err := proxy.SetSSHHostKey(key); err != nil {
		log.Warn("Set the SSH host key", "path", path, "err", err)
	}
}
