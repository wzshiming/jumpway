package bored

import (
	"fmt"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// fileDeleteChild is FILE_DELETE_CHILD, the right to delete what a directory holds.
const fileDeleteChild = 0x40

// changes are the rights that let their holder change a file, what is in a directory, or who may.
const changes = windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA | fileDeleteChild | windows.DELETE |
	windows.WRITE_DAC | windows.WRITE_OWNER | windows.GENERIC_WRITE | windows.GENERIC_ALL

// replaces are the rights that let their holder replace what a directory on the way holds: anybody
// may add to the root of a drive, which changes nothing that is there.
const replaces = fileDeleteChild | windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER | windows.GENERIC_ALL

// trustedInstaller is the service that owns the files of Windows.
const trustedInstaller = "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"

// Guard refuses path unless only administrators can change it, and replace a directory on the way there.
func Guard(path string) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	// The one that links lead to.
	if path, err = filepath.EvalSymlinks(path); err != nil {
		return err
	}
	for rights := windows.ACCESS_MASK(changes); ; rights = replaces {
		if err := guardOne(path, rights); err != nil {
			return err
		}
		parent := filepath.Dir(path)
		if parent == path {
			return nil
		}
		path = parent
	}
}

func guardOne(path string, rights windows.ACCESS_MASK) error {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if !administers(owner) {
		return fmt.Errorf("%s is of %s, not of the administrators", path, owner)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if dacl == nil {
		return fmt.Errorf("%s can be written by everyone", path)
	}
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 || ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE {
			continue
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return fmt.Errorf("%s has an access list that is not understood", path)
		}
		if sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart)); ace.Mask&rights != 0 && !administers(sid) {
			return fmt.Errorf("%s can be changed by %s, no administrator", path, sid)
		}
	}
	return nil
}

// administers tells whether sid is the administrators, the account Administrator, which unlike another of them has no
// programs without the privileges and owns what it makes by itself, or the system.
func administers(sid *windows.SID) bool {
	return sid.IsWellKnown(windows.WinBuiltinAdministratorsSid) || sid.IsWellKnown(windows.WinLocalSystemSid) ||
		sid.IsWellKnown(windows.WinAccountAdministratorSid) ||
		sid.String() == trustedInstaller
}
