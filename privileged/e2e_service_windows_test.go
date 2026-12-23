//go:build e2e && windows

package privileged

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// serviceProcesses counts the processes of the test binary, which the service runs where it is, but this one: the
// service, also one that waits to go on after a failure.
func serviceProcesses(t *testing.T) int {
	t.Helper()
	image := filepath.Base(testExecutable(t))
	out, err := exec.Command("tasklist", "/FI", "IMAGENAME eq "+image, "/FO", "CSV", "/NH").Output()
	if err != nil {
		t.Fatalf("tasklist: %v", err)
	}
	self := `"` + strconv.Itoa(os.Getpid()) + `"`
	n := 0
	for line := range strings.Lines(string(out)) {
		fields := strings.Split(strings.TrimSpace(line), ",")
		if strings.EqualFold(fields[0], `"`+image+`"`) && len(fields) > 1 && fields[1] != self {
			n++
		}
	}
	return n
}

// checkUserMayStart fails t unless the access list of the service lets this user, who it was installed for, start it,
// as an administrator may anyway.
func checkUserMayStart(t *testing.T) {
	t.Helper()
	user, err := currentUser()
	if err != nil {
		t.Fatal(err)
	}
	sd, err := windows.GetNamedSecurityInfo(serviceName, windows.SE_SERVICE, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			t.Fatal(err)
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			continue
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if sid.String() == user && ace.Mask&windows.SERVICE_START != 0 {
			return
		}
	}
	t.Fatalf("the access list of the service, %s, does not let %s start it", sd, user)
}
