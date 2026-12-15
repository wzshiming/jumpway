//go:build !windows

package privileged

import "os/exec"

// hideWindow does nothing: only Windows opens windows for the helpers.
func hideWindow(*exec.Cmd) {}
