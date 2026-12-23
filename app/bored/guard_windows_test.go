package bored

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// openToOthers lets every user write path.
func openToOthers(t *testing.T, path string) {
	setAccess(t, path, "D:P(A;;FA;;;BA)(A;;FA;;;SY)(A;;FW;;;BU)")
}

func setAccess(t *testing.T, path, sddl string) {
	t.Helper()
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
}

func TestGuard(t *testing.T) {
	// What Windows itself has is of the administrators all along.
	system := filepath.Join(os.Getenv("SystemRoot"), "System32", "drivers", "etc", "hosts")
	if err := Guard(system); err != nil {
		t.Errorf("%s = %v, want it taken", system, err)
	}
	file := filepath.Join(t.TempDir(), "file")
	write(t, file, "")
	openToOthers(t, file)
	if err := guardOne(file, changes); err == nil {
		t.Error("a file every user can write is taken")
	}
	if err := Guard(filepath.Join(filepath.Dir(file), "none")); err == nil {
		t.Error("a file there is none of is taken")
	}
}

func TestAdministers(t *testing.T) {
	for text, want := range map[string]bool{
		"S-1-5-32-544":                 true,
		"S-1-5-18":                     true,
		trustedInstaller:               true,
		"S-1-5-21-1111-2222-3333-500":  true,
		"S-1-5-21-1111-2222-3333-1001": false,
		"S-1-5-32-545":                 false,
		"S-1-1-0":                      false,
	} {
		sid, err := windows.StringToSid(text)
		if err != nil {
			t.Fatal(err)
		}
		if got := administers(sid); got != want {
			t.Errorf("administers(%s) = %v", text, got)
		}
	}
}
