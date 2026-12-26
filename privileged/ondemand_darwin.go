package privileged

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/wzshiming/jumpway/log"
)

// On macOS, launchd listens on the socket of the service once it loads its job, at boot, and starts the service when
// JumpWay connects to it, and again after it failed; the service stops itself once it is done.

// serviceInstalled reports whether the launch daemon of the service is installed.
func serviceInstalled() bool {
	_, err := os.Stat(launchdPlistPath)
	return err == nil
}

// launchdPlistPath is the plist of the service's launch daemon.
var launchdPlistPath = filepath.Join("/Library/LaunchDaemons", launchdLabel+".plist")

// launchctl runs launchctl with args.
var launchctl = func(args ...string) error {
	if out, err := exec.Command("launchctl", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// activatedListener returns the socket launchd listens on for the service, or nil when the service does not run
// under launchd, or its job has no such socket.
func activatedListener() (net.Listener, error) {
	fds, err := launchActivateSocket(launchdSocketName)
	if errors.Is(err, syscall.ESRCH) || errors.Is(err, syscall.ENOENT) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("launch_activate_socket: %w", err)
	}
	if len(fds) == 0 {
		return nil, nil
	}
	for _, fd := range fds[1:] {
		_ = os.NewFile(uintptr(fd), "").Close()
	}
	return fileListener(uintptr(fds[0]))
}

// ready tells whether the service runs the runtime when asked: whether launchd listens on its socket, which connecting
// to would start the service.
func ready(socket string) bool { return isSocket(socket) }

// installService installs the launch daemon of the service of exe for user, and loads it: launchd listens on its
// socket from then on, and at each boot.
func installService(exe, user string) error {
	socket, err := socketPath()
	if err != nil {
		return err
	}
	plist := launchdPlist(exe, user, socket, logDirectory())
	if err := os.WriteFile(launchdPlistPath, []byte(plist), 0o644); err != nil {
		return fmt.Errorf("install the service: %w", err)
	}
	if err := launchctl("load", "-w", launchdPlistPath); err != nil {
		return fmt.Errorf("load the service: %w", err)
	}
	return nil
}

// uninstallService unloads and removes the launch daemon of the service, as this build or an earlier one installed it.
func uninstallService(string) {
	if _, err := os.Stat(launchdPlistPath); err == nil {
		_ = launchctl("unload", launchdPlistPath)
		if err := os.Remove(launchdPlistPath); err != nil {
			log.Warn("Remove the launch daemon of the privileged service", "err", err)
		}
	}
	if dir, err := stateDir(); err == nil {
		_ = os.RemoveAll(dir)
	}
}

// launchActivateSocket returns the descriptors of the sockets of the job's plist named name, which launchd listens on,
// as launch_activate_socket(3) does.
func launchActivateSocket(name string) ([]int32, error) {
	cname, err := syscall.BytePtrFromString(name)
	if err != nil {
		return nil, err
	}
	var fds *int32
	var count uintptr
	r, _, _ := syscall_syscall(libc_launch_activate_socket_trampoline_addr,
		uintptr(unsafe.Pointer(cname)), uintptr(unsafe.Pointer(&fds)), uintptr(unsafe.Pointer(&count)))
	if r != 0 {
		return nil, syscall.Errno(r)
	}
	if fds == nil {
		return nil, nil
	}
	out := append([]int32(nil), unsafe.Slice(fds, count)...)
	syscall_syscall(libc_free_trampoline_addr, uintptr(unsafe.Pointer(fds)), 0, 0)
	return out, nil
}

// libSystem's functions, called as golang.org/x/sys/unix calls them, without cgo, through the trampolines of
// ondemand_darwin.s.

//go:cgo_import_dynamic libc_launch_activate_socket launch_activate_socket "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_free free "/usr/lib/libSystem.B.dylib"

var (
	libc_launch_activate_socket_trampoline_addr uintptr
	libc_free_trampoline_addr                   uintptr
)

//go:linkname syscall_syscall syscall.syscall
func syscall_syscall(fn, a1, a2, a3 uintptr) (r1, r2 uintptr, err syscall.Errno)
