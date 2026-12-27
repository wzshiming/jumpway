//go:build !unix

package supervisor

import "os/exec"

// detach does nothing: a process of this system outlives the one that started it as it is.
func detach(*exec.Cmd) {}
