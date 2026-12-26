package asuser

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// sioAFUnixGetPeerPID is SIO_AF_UNIX_GETPEERPID, which x/sys/windows lacks: the ID of the process at the other end of a
// Unix socket.
const sioAFUnixGetPeerPID = 0x58000100

// User is the user of a process.
type User struct {
	pid uint32
	// process is held so that its ID stays its own.
	process windows.Handle
	// input is that of the process while it is one that stands in, which ends with it.
	input io.Closer
	// token has a thread be the user.
	token windows.Token
}

func peerID(conn *net.UnixConn) (string, error) {
	pid, err := peer(conn)
	if err != nil {
		return "", err
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", fmt.Errorf("open process %d: %w", pid, err)
	}
	defer func() { _ = windows.CloseHandle(process) }()
	var token windows.Token
	if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token); err != nil {
		return "", fmt.Errorf("open the token of process %d: %w", pid, err)
	}
	defer func() { _ = token.Close() }()
	return sidOf(token)
}

func sidOf(token windows.Token) (string, error) {
	user, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String(), nil
}

// again is the user of the SID id, by the token of a session it is logged on to, as the processes of the one before may
// be gone. Only LocalSystem, as which the service runs, may ask for that.
func again(_, id string) (*User, error) {
	token, err := sessionToken(id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = token.Close() }()
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	process, input, err := startStandIn(self, &syscall.SysProcAttr{Token: syscall.Token(token), HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW})
	if err != nil {
		return nil, err
	}
	u, _, err := userOf(process)
	if err != nil {
		_ = input.Close()
		return nil, err
	}
	u.input = input
	return u, nil
}

// sessionToken is the token of the user of the SID id in a session.
func sessionToken(id string) (windows.Token, error) {
	var first *windows.WTS_SESSION_INFO
	var count uint32
	if err := windows.WTSEnumerateSessions(0, 0, 1, &first, &count); err != nil {
		return 0, fmt.Errorf("list the sessions: %w", err)
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(first)))
	for _, session := range unsafe.Slice(first, count) {
		var token windows.Token
		// It fails for a session nobody is logged on to.
		if windows.WTSQueryUserToken(session.SessionID, &token) != nil {
			continue
		}
		if sid, err := sidOf(token); err == nil && sid == id {
			return token, nil
		}
		_ = token.Close()
	}
	return 0, fmt.Errorf("the user %s is not logged on", id)
}

// startStandIn starts exe, as attributes tell, as a process that does nothing but be one of the user until its input
// ends.
func startStandIn(exe string, attributes *syscall.SysProcAttr) (pid uint32, input io.Closer, err error) {
	cmd := exec.Command(exe, Command, standIn)
	if input, err = cmd.StdinPipe(); err != nil {
		return 0, nil, err
	}
	cmd.SysProcAttr = attributes
	if err := cmd.Start(); err != nil {
		return 0, nil, fmt.Errorf("start a process of the user: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return uint32(cmd.Process.Pid), input, nil
}

func of(conn *net.UnixConn) (*User, error) {
	pid, err := peer(conn)
	if err != nil {
		return nil, err
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		return nil, nil
	}
	u, elevated, err := userOf(pid)
	if err == nil && elevated {
		u.close()
		return nil, nil
	}
	return u, err
}

// userOf is the user of the process pid, and whether that has administrator privileges.
func userOf(pid uint32) (_ *User, elevated bool, err error) {
	u := &User{pid: pid}
	defer func() {
		if err != nil {
			u.close()
		}
	}()
	if u.process, err = windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid); err != nil {
		return nil, false, fmt.Errorf("open process %d: %w", pid, err)
	}
	var token windows.Token
	if err = windows.OpenProcessToken(u.process, windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE, &token); err != nil {
		return nil, false, fmt.Errorf("open the token of process %d: %w", pid, err)
	}
	defer func() { _ = token.Close() }()
	if err = windows.DuplicateTokenEx(token, windows.TOKEN_QUERY|windows.TOKEN_IMPERSONATE, nil, windows.SecurityImpersonation, windows.TokenImpersonation, &u.token); err != nil {
		return nil, false, fmt.Errorf("duplicate the token of process %d: %w", pid, err)
	}
	return u, token.IsElevated(), nil
}

// outlive has a process of its own, exe, stand in for that of the user, whose children the programs are: a process that
// has ended can have none. It is a child of that one, and so the user's, and ends with this process.
func (u *User) outlive(exe string) error {
	if u.input != nil {
		// It is one already.
		return nil
	}
	parent, err := windows.OpenProcess(windows.PROCESS_CREATE_PROCESS|windows.PROCESS_DUP_HANDLE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, u.pid)
	if err != nil {
		return fmt.Errorf("open process %d: %w", u.pid, err)
	}
	defer func() { _ = windows.CloseHandle(parent) }()
	pid, input, err := startStandIn(exe, &syscall.SysProcAttr{
		ParentProcess: syscall.Handle(parent),
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	})
	if err != nil {
		return err
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		_ = input.Close()
		return fmt.Errorf("open process %d: %w", pid, err)
	}
	_ = windows.CloseHandle(u.process)
	// input stays open for as long as this process runs.
	u.pid, u.process, u.input = pid, process, input
	return nil
}

func (u *User) close() {
	if u.input != nil {
		_ = u.input.Close()
	}
	if u.token != 0 {
		_ = u.token.Close()
	}
	if u.process != 0 {
		_ = windows.CloseHandle(u.process)
	}
}

func peer(conn *net.UnixConn) (uint32, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var pid uint32
	if failed := raw.Control(func(fd uintptr) {
		var n uint32
		err = windows.WSAIoctl(windows.Handle(fd), sioAFUnixGetPeerPID, nil, 0, (*byte)(unsafe.Pointer(&pid)), uint32(unsafe.Sizeof(pid)), &n, nil, 0)
	}); failed != nil {
		return 0, failed
	}
	if err != nil {
		return 0, fmt.Errorf("SIO_AF_UNIX_GETPEERPID: %w", err)
	}
	return pid, nil
}

// become makes this thread alone the user's.
func (u *User) become() error { return windows.SetThreadToken(nil, u.token) }

// String is the user as an argument of Command: the ID of its process.
func (u *User) String() string { return strconv.FormatUint(uint64(u.pid), 10) }

// run runs the program as a child of the process of the user, whose token it then has, and waits for it. It ends with
// this process.
func run(as string, command []string) (int, error) {
	pid, err := strconv.ParseUint(as, 10, 32)
	if err != nil {
		return 2, err
	}
	parent, err := windows.OpenProcess(windows.PROCESS_CREATE_PROCESS|windows.PROCESS_DUP_HANDLE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 1, fmt.Errorf("open process %d: %w", pid, err)
	}
	defer func() { _ = windows.CloseHandle(parent) }()
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 1, err
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE}}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return 1, err
	}
	if err := takeEnviron(); err != nil {
		return 1, err
	}
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{
		ParentProcess: syscall.Handle(parent),
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	if err := cmd.Start(); err != nil {
		return 1, err
	}
	child, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, child)
		_ = windows.CloseHandle(child)
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return 1, err
	}
	// Its own ends of the pipes are the program's alone now, so that either end sees the other one go.
	_, _ = os.Stdin.Close(), os.Stdout.Close()
	err = cmd.Wait()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode(), nil
	}
	if err != nil {
		return 1, err
	}
	return 0, nil
}

// Own does nothing: who may open a file is told by what it inherits of its directory.
func (u *User) Own(string) error { return nil }

// find finds nothing out: the program is looked for where it is started.
func (u *User) find([]string, string) error { return nil }
