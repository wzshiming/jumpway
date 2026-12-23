//go:build darwin || linux

package privileged

import (
	"context"
	"fmt"
	"net"
	"os"
)

// fileListener returns the listener of the socket of descriptor fd, which the service manager handed the service, and
// closes fd in place of a duplicate that the programs the service starts do not inherit.
func fileListener(fd uintptr) (net.Listener, error) {
	f := os.NewFile(fd, "activated socket")
	defer func() { _ = f.Close() }()
	ln, err := net.FileListener(f)
	if err != nil {
		return nil, fmt.Errorf("the socket handed by the service manager: %w", err)
	}
	return ln, nil
}

// startedOnDemand tells whether the service ends once it is done: when the service manager started it on its socket.
func startedOnDemand(activated bool) bool { return activated }

// stopService has the service stop, as a signal does.
func stopService(p *program) { p.endRunWait() }

// startOnDemand does nothing: the service manager starts the service when JumpWay connects to its socket.
func startOnDemand(context.Context, string) error { return nil }
