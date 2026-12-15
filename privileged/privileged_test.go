package privileged

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestCopyExecutableReplacesTarget(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "sub", "dst")
	if err := os.WriteFile(src, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyExecutable(src, dst); err != nil {
		t.Fatalf("copyExecutable: %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil || string(data) != "new" {
		t.Fatalf("dst = %q, %v; want new", data, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(dst)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o755 {
			t.Errorf("dst mode = %v, want 0755", info.Mode().Perm())
		}
	}
	for _, leftover := range []string{dst + ".new", dst + ".old"} {
		if _, err := os.Stat(leftover); !os.IsNotExist(err) {
			t.Errorf("%s left behind: %v", leftover, err)
		}
	}
}

func TestCopyExecutableToItselfDoesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exe")
	if err := os.WriteFile(path, []byte("same"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyExecutable(path, path); err != nil {
		t.Fatalf("copyExecutable: %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "same" {
		t.Errorf("file = %q, want same", data)
	}
}

func TestServiceConfigRunsTheBrokerForUser(t *testing.T) {
	c := serviceConfig("/opt/jumpway", "1000")
	if c.Name != serviceName || c.Executable != "/opt/jumpway" {
		t.Errorf("config = %q %q, want %q /opt/jumpway", c.Name, c.Executable, serviceName)
	}
	if want := []string{Command, "run", "-user", "1000"}; !slices.Equal(c.Arguments, want) {
		t.Errorf("arguments = %q, want %q", c.Arguments, want)
	}
	if c.Option["UserService"] != false {
		t.Error("the service must be a system service, with administrator privileges")
	}
}

func TestMainRejectsUnknownCommands(t *testing.T) {
	for _, args := range [][]string{nil, {"bogus"}, {"run", "-bogus"}} {
		if code := Main(args); code != 2 {
			t.Errorf("Main(%q) = %d, want 2", args, code)
		}
	}
}

func TestRunWithoutUserFails(t *testing.T) {
	if code := Main([]string{"run"}); code != 1 {
		t.Errorf("Main(run) = %d, want 1", code)
	}
}

func TestHelperCommandsAreTheCaptureHelpers(t *testing.T) {
	if !slices.Contains(helperCommands, "tun-helper") || !slices.Contains(helperCommands, "tproxy-elevated") || len(helperCommands) != 2 {
		t.Errorf("helperCommands = %q, want tun-helper and tproxy-elevated alone", helperCommands)
	}
}
