package privileged

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
)

// useAppImage has the test binary run from the AppImage it returns, as package appimage tells: the directory of the
// test binary stands for the AppImage's mount.
func useAppImage(t *testing.T) string {
	t.Helper()
	image := filepath.Join(t.TempDir(), "JumpWay.AppImage")
	if err := os.WriteFile(image, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPIMAGE", image)
	t.Setenv("APPDIR", filepath.Dir(testExecutable(t)))
	return image
}

func TestElevatable(t *testing.T) {
	exe := testExecutable(t)
	other := filepath.Join(t.TempDir(), "other")
	if err := os.WriteFile(other, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := elevatable(exe); got != exe {
		t.Errorf("elevatable(self) = %q outside an AppImage, want %q", got, exe)
	}
	image := useAppImage(t)
	if got := elevatable(exe); got != image {
		t.Errorf("elevatable(self) = %q in an AppImage, want the AppImage %q", got, image)
	}
	if got := elevatable(other); got != other {
		t.Errorf("elevatable(other) = %q in an AppImage, want %q", got, other)
	}
}

func TestSessionOfTheAppImage(t *testing.T) {
	image := useAppImage(t)
	exe := testExecutable(t)
	for _, tt := range []struct {
		name string
		// from is the AppImage the session runs from, or empty.
		from string
		ok   bool
	}{
		{"from the AppImage", image, true},
		// Asked for the AppImage, a session that does not run from it refuses: the launcher asks for the AppImage.
		{"from elsewhere", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := &sessionLauncher{start: func(context.Context) (net.Conn, error) { return serveTestSessionFrom(t, tt.from), nil }}
			t.Cleanup(func() { _ = l.Close() })
			p, err := l.Launch(t.Context(), exe, []string{testHelperCommand, "0"})
			if !tt.ok {
				if err == nil {
					_ = p.Wait()
					t.Fatal("a session not from the AppImage started a helper asked for by the AppImage")
				}
				return
			}
			if err != nil {
				t.Fatalf("Launch: %v", err)
			}
			if err := p.Wait(); err != nil {
				t.Errorf("Wait: %v", err)
			}
		})
	}
}

func TestSessionFromTheAppImageRunsItsExecutableAlone(t *testing.T) {
	image := useAppImage(t)
	exe := testExecutable(t)
	other := filepath.Join(t.TempDir(), "other")
	if err := os.WriteFile(other, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := newSession(serveTestSessionFrom(t, image))
	for _, name := range []string{exe, image} {
		p, err := s.launch(t.Context(), name, []string{testHelperCommand, "0"})
		if err != nil {
			t.Fatalf("launch by %q: %v", name, err)
		}
		if err := p.Wait(); err != nil {
			t.Errorf("Wait: %v", err)
		}
	}
	if _, err := s.launch(t.Context(), other, []string{testHelperCommand, "0"}); err == nil {
		t.Fatal("launch of another executable succeeded")
	}
}
