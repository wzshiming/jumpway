package watchdog

import (
	"net"
	"os"
	"strconv"
	"sync"

	"github.com/wzshiming/jumpway/log"
)

// notifyAlive tells systemd that the process is alive, when systemd watches it: WATCHDOG_USEC is set, for this process.
func notifyAlive() {
	if os.Getenv("WATCHDOG_USEC") == "" {
		return
	}
	if pid := os.Getenv("WATCHDOG_PID"); pid != "" && pid != strconv.Itoa(os.Getpid()) {
		return
	}
	if err := sdNotify(os.Getenv("NOTIFY_SOCKET"), "WATCHDOG=1"); err != nil {
		// Once in the log: systemd ends a service that does not tell it in time, and this tells why.
		notifyFailed.Do(func() { log.Warn("Tell systemd that the service is alive", "err", err) })
	}
}

var notifyFailed sync.Once

// sdNotify sends state to the systemd notification socket at path; a path that starts with @ is in the abstract
// namespace.
func sdNotify(path, state string) error {
	if path == "" {
		return nil
	}
	if path[0] == '@' {
		path = "\x00" + path[1:]
	}
	conn, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	_, err = conn.Write([]byte(state))
	return err
}
