package privileged

import (
	"io/fs"
	"net"
	"os"
	"time"

	"github.com/wzshiming/jumpway/log"
)

// IsInstalled reports whether the service's copy of jumpway is installed.
func IsInstalled() bool {
	exe, err := installedExecutable()
	if err != nil {
		return false
	}
	_, err = os.Stat(exe)
	return err == nil
}

// State is what Status reports of the privileged service.
type State struct {
	// Supported tells whether this system has the service.
	Supported bool
	// Elevated tells whether JumpWay has administrator privileges itself, and needs neither the service nor the prompt.
	Elevated bool
	// Installed tells whether the service's copy of jumpway is installed.
	Installed bool
	// Ready tells whether the service starts helpers when JumpWay asks: where the service manager starts it on demand,
	// whether it is ready to, and otherwise whether it answers on its socket, as it does while it runs.
	Ready bool
	// Socket is where the service listens.
	Socket string
}

// Status reports whether the service is installed and ready. It starts no service on demand.
func Status() State {
	socket, err := socketPath()
	if err != nil {
		return State{Elevated: isElevated()}
	}
	return State{Supported: true, Elevated: isElevated(), Installed: IsInstalled(), Ready: ready(socket), Socket: socket}
}

// isSocket reports whether there is a socket at path, as there is while a service manager listens on it for the service.
func isSocket(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().Type() == fs.ModeSocket
}

// answers reports whether something listens on socket: a socket left by a service that ended, or none, refuses the
// connection. The broker drops a connection that sends no request. Where the service manager listens on the socket,
// connecting starts the service.
func answers(socket string) bool {
	conn, err := net.DialTimeout("unix", socket, time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// logStatus logs whether the service is installed and ready, for `jumpway privileged-service status`.
func logStatus() error {
	st := Status()
	if !st.Supported {
		_, err := socketPath()
		return err
	}
	log.Info("Privileged service status", "installed", st.Installed, "ready", st.Ready, "socket", st.Socket)
	return nil
}
