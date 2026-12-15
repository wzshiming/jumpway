package keepalive

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyPlistKeepsTheFileMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "JumpWay.plist")
	if err := os.WriteFile(path, []byte(kardianosPlist("false")), 0o600); err != nil {
		t.Fatal(err)
	}
	if changed, err := applyPlist(path); err != nil || !changed {
		t.Fatalf("applyPlist = %v, %v", changed, err)
	}
	data, _ := os.ReadFile(path)
	info, _ := os.Stat(path)
	if !strings.Contains(string(data), launchdKeepAlive) || info.Mode().Perm() != 0o600 {
		t.Fatalf("plist mode %v:\n%s", info.Mode(), data)
	}
	if changed, err := applyPlist(path); err != nil || changed {
		t.Fatalf("applyPlist again = %v, %v", changed, err)
	}
}

func TestPlistPath(t *testing.T) {
	if path, _ := plistPath("JumpWayHelper", false); path != "/Library/LaunchDaemons/JumpWayHelper.plist" {
		t.Errorf("daemon plist = %s", path)
	}
	home, _ := os.UserHomeDir()
	if path, _ := plistPath("JumpWay", true); path != filepath.Join(home, "Library/LaunchAgents/JumpWay.plist") {
		t.Errorf("agent plist = %s", path)
	}
}
