package keepalive

import (
	"os"
	"path/filepath"
	"testing"
)

func useSystemd(t *testing.T, systemd bool) (dir string, reloads *int) {
	dir, reloads = t.TempDir(), new(int)
	previousDir, previousIs, previousReload := systemdUnitDir, isSystemd, daemonReload
	systemdUnitDir, isSystemd = dir, func() bool { return systemd }
	daemonReload = func() error {
		*reloads++
		return nil
	}
	t.Cleanup(func() { systemdUnitDir, isSystemd, daemonReload = previousDir, previousIs, previousReload })
	return dir, reloads
}

func TestApplyWritesTheDropInOnce(t *testing.T) {
	dir, reloads := useSystemd(t, true)
	if err := os.WriteFile(filepath.Join(dir, "JumpWay.service"), []byte("[Service]\nRestart=always\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed, err := Apply("JumpWay", false); err != nil || !changed {
		t.Fatalf("Apply = %v, %v", changed, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "JumpWay.service.d", systemdDropInName))
	if err != nil || string(data) != systemdDropIn {
		t.Fatalf("drop-in = %q, %v", data, err)
	}
	if changed, err := Apply("JumpWay", false); err != nil || changed {
		t.Fatalf("Apply again = %v, %v", changed, err)
	}
	if *reloads != 1 {
		t.Fatalf("daemon-reload ran %d times, want once", *reloads)
	}

	if err := Remove("JumpWay"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "JumpWay.service.d")); !os.IsNotExist(err) {
		t.Fatalf("drop-in directory left: %v", err)
	}
	if err := Remove("JumpWay"); err != nil || *reloads != 2 {
		t.Fatalf("Remove again = %v, reloads = %d", err, *reloads)
	}
}

func TestApplyReplacesAnOutdatedDropIn(t *testing.T) {
	dir, reloads := useSystemd(t, true)
	_ = os.WriteFile(filepath.Join(dir, "JumpWay.service"), nil, 0o644)
	path := filepath.Join(dir, "JumpWay.service.d", systemdDropInName)
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, []byte("[Service]\nRestart=always\n"), 0o644)
	if changed, err := Apply("JumpWay", false); err != nil || !changed || *reloads != 1 {
		t.Fatalf("Apply = %v, %v, reloads = %d", changed, err, *reloads)
	}
}

func TestApplyNeedsTheUnit(t *testing.T) {
	_, reloads := useSystemd(t, true)
	if changed, err := Apply("JumpWay", false); !os.IsNotExist(err) || changed || *reloads != 0 {
		t.Fatalf("Apply without a unit = %v, %v, reloads = %d", changed, err, *reloads)
	}
}

func TestApplyLeavesOtherInitSystems(t *testing.T) {
	dir, reloads := useSystemd(t, false)
	if changed, err := Apply("JumpWay", false); err != nil || changed || *reloads != 0 {
		t.Fatalf("Apply = %v, %v", changed, err)
	}
	if err := Remove("JumpWay"); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("wrote %v", entries)
	}
}

// A service installed by an earlier JumpWay with the drop-in of Apply gets that of ApplyWithoutWatchdog, which leaves
// out the watchdog, and keeps it.
func TestApplyWithoutWatchdogReplacesTheWatchdog(t *testing.T) {
	dir, reloads := useSystemd(t, true)
	if err := os.WriteFile(filepath.Join(dir, "JumpWayHelper.service"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if changed, err := Apply("JumpWayHelper", false); err != nil || !changed {
		t.Fatalf("Apply = %v, %v", changed, err)
	}
	if changed, err := ApplyWithoutWatchdog("JumpWayHelper", false); err != nil || !changed || *reloads != 2 {
		t.Fatalf("ApplyWithoutWatchdog = %v, %v, reloads = %d", changed, err, *reloads)
	}
	data, err := os.ReadFile(filepath.Join(dir, "JumpWayHelper.service.d", systemdDropInName))
	if err != nil || string(data) != systemdRestartDropIn {
		t.Fatalf("drop-in = %q, %v", data, err)
	}
	if changed, err := ApplyWithoutWatchdog("JumpWayHelper", false); err != nil || changed || *reloads != 2 {
		t.Fatalf("ApplyWithoutWatchdog again = %v, %v, reloads = %d", changed, err, *reloads)
	}
}
