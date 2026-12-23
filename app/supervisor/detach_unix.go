//go:build unix

package supervisor

import (
	"os/exec"
	"syscall"
)

// detach starts cmd in a session of its own, which neither the terminal of the app nor a service manager that ends the
// process group of the app reaches.
func detach(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
}
