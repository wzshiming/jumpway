package asuser

import (
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

// maxGroups bounds the groups of a User, as the system does.
const maxGroups = 16

// peer is the user and the group of the process at the other end of conn.
func peer(conn *net.UnixConn) (uid, gid int, err error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, 0, err
	}
	var cred *unix.Xucred
	if failed := raw.Control(func(fd uintptr) {
		cred, err = unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	}); failed != nil {
		return 0, 0, failed
	}
	if err != nil {
		return 0, 0, err
	}
	return int(cred.Uid), int(cred.Groups[0]), nil
}

// become makes this thread alone the user's, for good, as pthread_setugid_np does.
func (u *User) become() error {
	if _, _, errno := syscall.Syscall(syscall.SYS_SETTID, uintptr(u.uid), uintptr(u.gid), 0); errno != 0 {
		return errno
	}
	return nil
}
