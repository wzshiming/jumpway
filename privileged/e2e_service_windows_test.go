//go:build e2e && windows

package privileged

import (
	"os/exec"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// serviceProcesses counts the processes of the service's copy of jumpway: the service and the helpers it started.
func serviceProcesses(t *testing.T) int {
	t.Helper()
	out, err := exec.Command("tasklist", "/FI", "IMAGENAME eq "+executableName(), "/FO", "CSV", "/NH").Output()
	if err != nil {
		t.Fatalf("tasklist: %v", err)
	}
	n := 0
	for line := range strings.Lines(string(out)) {
		if strings.HasPrefix(line, `"`+executableName()+`"`) {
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
