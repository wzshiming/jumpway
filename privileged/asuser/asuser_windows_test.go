package asuser

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestThingsAreDoneAsTheUserOfAProcess has this process stand in for the user's: a test has no way to one of a user
// with other privileges.
func TestThingsAreDoneAsTheUserOfAProcess(t *testing.T) {
	u, elevated, err := userOf(uint32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(u.close)
	t.Logf("elevated: %v", elevated)
	useUser(t, u)
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if data, err := Do(u, func() ([]byte, error) { return os.ReadFile(path) }); err != nil || string(data) != "text" {
		t.Errorf("reading the file = %q, %v", data, err)
	}
	checkQuoted(t, told(t))
}

// TestCommandsRunOnceTheProcessOfTheUserIsGone has the app of the user end before a cmd: hop runs.
func TestCommandsRunOnceTheProcessOfTheUserIsGone(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	app := exec.Command(exe, tell, "text")
	input, err := app.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	u, _, err := userOf(uint32(app.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(u.close)
	useUser(t, u)
	_ = input.Close()
	if err := app.Wait(); err != nil {
		t.Fatal(err)
	}
	checkQuoted(t, told(t))
}
