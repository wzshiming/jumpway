package asuser

import (
	"net"
	"unsafe"

	"golang.org/x/sys/unix"
)

// maxGroups bounds the groups of a User.
const maxGroups = 1 << 10

// peer is the user and the group of the process at the other end of conn.
func peer(conn *net.UnixConn) (uid, gid int, err error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, 0, err
	}
	var cred *unix.Ucred
	if failed := raw.Control(func(fd uintptr) {
		cred, err = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); failed != nil {
		return 0, 0, failed
	}
	if err != nil {
		return 0, 0, err
	}
	return int(cred.Uid), int(cred.Gid), nil
}

// become makes this thread alone the user's, for good: the system calls themselves change no other, unlike those of
// package syscall.
func (u *User) become() error {
	groups := make([]uint32, len(u.groups))
	for i, group := range u.groups {
		groups[i] = uint32(group)
	}
	var first unsafe.Pointer
	if len(groups) != 0 {
		first = unsafe.Pointer(&groups[0])
	}
	if _, _, errno := unix.RawSyscall(unix.SYS_SETGROUPS, uintptr(len(groups)), uintptr(first), 0); errno != 0 {
		return errno
	}
	if _, _, errno := unix.RawSyscall(unix.SYS_SETRESGID, uintptr(u.gid), uintptr(u.gid), uintptr(u.gid)); errno != 0 {
		return errno
	}
	if _, _, errno := unix.RawSyscall(unix.SYS_SETRESUID, uintptr(u.uid), uintptr(u.uid), uintptr(u.uid)); errno != 0 {
		return errno
	}
	return nil
}
