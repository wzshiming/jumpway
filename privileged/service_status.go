package privileged

import (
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
	// Listening tells whether the service answers on its socket, as it does while it runs.
	Listening bool
	// Socket is where the service listens.
	Socket string
}

// Status reports whether the service is installed and listening.
func Status() State {
	socket, err := socketPath()
	if err != nil {
		return State{Elevated: isElevated()}
	}
	return State{Supported: true, Elevated: isElevated(), Installed: IsInstalled(), Listening: answers(socket), Socket: socket}
}

// answers reports whether something listens on socket: a socket left by a service that ended, or none, refuses the
// connection. The broker drops a connection that sends no request.
func answers(socket string) bool {
	conn, err := net.DialTimeout("unix", socket, time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// logStatus logs whether the service is installed and answers, for `jumpway privileged-service status`.
func logStatus() error {
	st := Status()
	if !st.Supported {
		_, err := socketPath()
		return err
	}
	log.Info("Privileged service status", "installed", st.Installed, "listening", st.Listening, "socket", st.Socket)
	return nil
}
