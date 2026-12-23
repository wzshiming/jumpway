//go:build unix

package supervisor

import "syscall"

// alive tells whether the process pid runs.
func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }
