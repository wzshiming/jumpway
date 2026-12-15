//go:build e2e && windows

package engine

import "golang.org/x/sys/windows"

const ttE2ENotPrivileged = "needs an elevated process, as tun.Open fails with ErrNotElevated without it"

func ttE2EPrivileged() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}
