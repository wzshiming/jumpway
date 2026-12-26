//go:build darwin || linux

package asuser

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// User is a user of the system.
type User struct {
	uid, gid int
	groups   []int
}

func peerID(conn *net.UnixConn) (string, error) {
	uid, _, err := peer(conn)
	return strconv.Itoa(uid), err
}

// again is the user of text alone, which has all there is to tell.
func again(text, _ string) (*User, error) { return parse(text) }

func of(conn *net.UnixConn) (*User, error) {
	uid, gid, err := peer(conn)
	if err != nil {
		return nil, err
	}
	if uid == 0 || os.Geteuid() != 0 {
		return nil, nil
	}
	u := &User{uid: uid, gid: gid, groups: []int{gid}}
	// The groups of a user the system does not list are the one of its process.
	if found, err := user.LookupId(strconv.Itoa(uid)); err == nil {
		ids, err := found.GroupIds()
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if group, err := strconv.Atoi(id); err == nil && group != gid && len(u.groups) < maxGroups {
				u.groups = append(u.groups, group)
			}
		}
	}
	return u, nil
}

// String is the user as an argument of Command, see parse: its ID, that of its group, and those of its groups.
func (u *User) String() string {
	ids := []string{strconv.Itoa(u.uid), strconv.Itoa(u.gid)}
	for _, group := range u.groups {
		ids = append(ids, strconv.Itoa(group))
	}
	return strings.Join(ids, ",")
}

// Own gives u the file at path, itself where it is a link. The directory is to be one that only administrators can change.
func (u *User) Own(path string) error { return os.Lchown(path, u.uid, u.gid) }

func parse(text string) (*User, error) {
	var ids []int
	for id := range strings.SplitSeq(text, ",") {
		n, err := strconv.ParseUint(id, 10, 31)
		if err != nil {
			return nil, err
		}
		ids = append(ids, int(n))
	}
	if len(ids) < 2 || ids[0] == 0 {
		return nil, errors.New("not a user: " + text)
	}
	return &User{uid: ids[0], gid: ids[1], groups: ids[2:]}, nil
}

// run becomes the user and then the program.
func run(as string, command []string) (int, error) {
	u, err := parse(as)
	if err != nil {
		return 2, err
	}
	if err := syscall.Setgroups(u.groups); err != nil {
		return 1, err
	}
	if err := syscall.Setgid(u.gid); err != nil {
		return 1, err
	}
	if err := syscall.Setuid(u.uid); err != nil {
		return 1, err
	}
	if err := takeEnviron(); err != nil {
		return 1, err
	}
	program, err := exec.LookPath(command[0])
	if err != nil {
		return 127, err
	}
	return 1, syscall.Exec(program, command, os.Environ())
}

// find fails unless the program name is one the user may run, in a directory of the PATH of environ or by its path.
func (u *User) find(environ []string, name string) error {
	_, err := Do(u, func() (struct{}, error) {
		if strings.Contains(name, "/") {
			_, err := exec.LookPath(name)
			return struct{}{}, err
		}
		for _, variable := range environ {
			path, ok := strings.CutPrefix(variable, "PATH=")
			if !ok {
				continue
			}
			for _, dir := range filepath.SplitList(path) {
				if _, err := exec.LookPath(filepath.Join(dir, name)); err == nil && dir != "" {
					return struct{}{}, nil
				}
			}
		}
		return struct{}{}, &exec.Error{Name: name, Err: exec.ErrNotFound}
	})
	return err
}

// outlive does nothing: the user is known by the IDs, whatever becomes of its process.
func (u *User) outlive(string) error { return nil }
