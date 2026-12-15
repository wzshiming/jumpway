//go:build !windows

package privileged

import (
	"os"
	"strconv"
	"testing"
)

func TestInvokingUserPrefersPkexecThenSudo(t *testing.T) {
	t.Setenv("PKEXEC_UID", "")
	t.Setenv("SUDO_UID", "")
	if got, _ := invokingUser(); got != strconv.Itoa(os.Getuid()) {
		t.Errorf("invokingUser = %q without either, want this process's %d", got, os.Getuid())
	}
	t.Setenv("SUDO_UID", "501")
	if got, _ := invokingUser(); got != "501" {
		t.Errorf("invokingUser = %q with SUDO_UID, want 501", got)
	}
	t.Setenv("PKEXEC_UID", "1000")
	if got, _ := invokingUser(); got != "1000" {
		t.Errorf("invokingUser = %q with PKEXEC_UID, want 1000", got)
	}
	t.Setenv("PKEXEC_UID", "x")
	if _, err := invokingUser(); err == nil {
		t.Error("invokingUser accepted a PKEXEC_UID that is no user ID")
	}
}
