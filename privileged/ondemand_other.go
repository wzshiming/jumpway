//go:build !darwin && !linux && !windows

package privileged

import (
	"context"
	"net"
)

// Elsewhere there is no privileged service, see paths_other.go: these are never reached.

func activatedListener() (net.Listener, error)    { return nil, nil }
func startedOnDemand(bool) bool                   { return false }
func stopIdleService(p *program)                  { p.endRunWait() }
func startOnDemand(context.Context, string) error { return nil }
func ready(socket string) bool                    { return answers(socket) }
func installService(exe, user string) error       { return installAlwaysRunning(exe, user) }
func serviceInstalled() bool                      { return false }
func uninstallService(exe string)                 { uninstallKardianos(exe) }
