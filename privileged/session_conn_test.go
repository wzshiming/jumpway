package privileged

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/wzshiming/elevate"
)

func TestSessionReportsHowTheHelperExited(t *testing.T) {
	s := newSession(serveTestSession(t))
	exe := testExecutable(t)

	p, err := s.launch(t.Context(), exe, []string{testHelperCommand, "0"})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	if err := p.Wait(); err != nil {
		t.Errorf("Wait = %v, want nil", err)
	}

	p, err = s.launch(t.Context(), exe, []string{testHelperCommand, "3", "it failed"})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	exit, ok := errors.AsType[*elevate.ExitError](p.Wait())
	if !ok || exit.Code != 3 || exit.Stderr != "it failed" {
		t.Errorf("Wait = %v, want exit 3 saying it failed", p.Wait())
	}
	if again := p.Wait(); again != p.Wait() {
		t.Errorf("Wait again = %v", again)
	}
}

func TestSessionStartsHelpersSideBySide(t *testing.T) {
	s := newSession(serveTestSession(t))
	exe := testExecutable(t)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			p, err := s.launch(t.Context(), exe, []string{testHelperCommand, strconv.Itoa(i)})
			if err != nil {
				t.Errorf("launch %d: %v", i, err)
				return
			}
			err = p.Wait()
			if i == 0 && err != nil {
				t.Errorf("Wait %d = %v, want nil", i, err)
			}
			if exit, ok := errors.AsType[*elevate.ExitError](err); i != 0 && (!ok || exit.Code != i) {
				t.Errorf("Wait %d = %v, want exit %d", i, err, i)
			}
		})
	}
	wg.Wait()
}

func TestSessionRefusesOtherCommands(t *testing.T) {
	s := newSession(serveTestSession(t))
	_, err := s.launch(t.Context(), testExecutable(t), []string{"bogus"})
	if err == nil {
		t.Fatal("launch of another command succeeded")
	}
	if !s.alive() {
		t.Error("a refusal ended the session")
	}
}

func TestSessionRefusesOtherExecutables(t *testing.T) {
	s := newSession(serveTestSession(t))
	other := filepath.Join(t.TempDir(), "other")
	if err := os.WriteFile(other, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := s.launch(t.Context(), other, []string{testHelperCommand, "0"}); err == nil {
		t.Fatal("launch of another executable succeeded")
	}
}

func TestSessionLostFailsTheHelpersItStarted(t *testing.T) {
	conn := serveTestSession(t)
	s := newSession(conn)
	p, err := s.launch(t.Context(), testExecutable(t), []string{testHelperCommand, "wait"})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	_ = conn.Close()
	if err := p.Wait(); !errors.Is(err, errSessionLost) {
		t.Errorf("Wait = %v, want the session lost", err)
	}
	if s.alive() {
		t.Error("the session is alive after its connection closed")
	}
	if _, err := s.launch(t.Context(), testExecutable(t), []string{testHelperCommand, "0"}); !errors.Is(err, errSessionLost) {
		t.Errorf("launch on a lost session = %v, want the session lost", err)
	}
}

func TestSessionWaitEndsWithItsContext(t *testing.T) {
	s := newSession(serveTestSession(t))
	ctx, cancel := context.WithCancel(t.Context())
	p, err := s.launch(ctx, testExecutable(t), []string{testHelperCommand, "wait"})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	cancel()
	if err := p.Wait(); !errors.Is(err, context.Canceled) {
		t.Errorf("Wait = %v, want context.Canceled", err)
	}
}
