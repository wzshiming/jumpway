//go:build !windows

package privileged

import "os/exec"

// HideWindow does nothing: only Windows opens windows for them.
func HideWindow(*exec.Cmd) {}
