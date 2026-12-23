//go:build !darwin && !linux && !windows

package asuser

import (
	"errors"
	"net"
)

// User is a user of the system, which this one tells nothing of.
type User struct{}

func of(*net.UnixConn) (*User, error) { return nil, errors.ErrUnsupported }

func peerID(*net.UnixConn) (string, error) { return "", errors.ErrUnsupported }

func again(string, string) (*User, error) { return nil, errors.ErrUnsupported }

func (u *User) String() string { return "" }

func (u *User) become() error { return errors.ErrUnsupported }

func run(string, []string) (int, error) { return 1, errors.ErrUnsupported }

func (u *User) find([]string, string) error { return errors.ErrUnsupported }

// Own fails: nobody is told apart here.
func (u *User) Own(string) error { return errors.ErrUnsupported }

// outlive does nothing: the user is known by the IDs, whatever becomes of its process.
func (u *User) outlive(string) error { return nil }
