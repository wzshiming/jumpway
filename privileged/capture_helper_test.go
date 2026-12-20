package privileged

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"time"

	"github.com/wzshiming/elevate"
)

// TestCaptureHelperRunsRolesInItself runs two roles at once in one capture helper, reports how each ended, ends those
// that run once JumpWay closes the connection, and exits once idle.
func TestCaptureHelperRunsRolesInItself(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan string, 4)
	roles := map[string]func(context.Context, []string) int{
		"tun-helper": func(ctx context.Context, args []string) int {
			<-ctx.Done()
			ended <- "tun"
			return 0
		},
		"tproxy-elevated": func(ctx context.Context, args []string) int {
			if len(args) == 1 && args[0] == "fail" {
				return 3
			}
			<-ctx.Done()
			ended <- "tproxy"
			return 0
		},
	}
	server, client := net.Pipe()
	done := make(chan error, 1)
	go func() { done <- serveCaptureHelper(context.Background(), server, exe, roles, time.Hour) }()
	s := newSession(client)

	failed, err := s.launch(t.Context(), exe, []string{"tproxy-elevated", "fail"})
	if err != nil {
		t.Fatal(err)
	}
	if exit, ok := errors.AsType[*elevate.ExitError](failed.Wait()); !ok || exit.Code != 3 {
		t.Fatalf("Wait = %v, want exit 3", failed.Wait())
	}
	tun, err := s.launch(t.Context(), exe, []string{"tun-helper"})
	if err != nil {
		t.Fatal(err)
	}
	tproxy, err := s.launch(t.Context(), exe, []string{"tproxy-elevated"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.launch(t.Context(), exe, []string{"privileged-service"}); err == nil {
		t.Error("the capture helper ran a command that is no role")
	}
	_ = s.close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serveCaptureHelper = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the capture helper did not end once JumpWay closed the connection")
	}
	if len(ended) != 2 {
		t.Errorf("%d roles ended, want both", len(ended))
	}
	for _, p := range []elevate.Proc{tun, tproxy} {
		if err := p.Wait(); err == nil {
			t.Error("Wait = nil for a role of a capture helper whose connection was lost")
		}
	}
}

func TestCaptureHelperExitsWhenIdle(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	roles := map[string]func(context.Context, []string) int{"tun-helper": func(context.Context, []string) int { return 0 }}
	server, client := net.Pipe()
	done := make(chan error, 1)
	go func() { done <- serveCaptureHelper(context.Background(), server, exe, roles, 50*time.Millisecond) }()
	s := newSession(client)
	p, err := s.launch(t.Context(), exe, []string{"tun-helper"})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Wait(); err != nil {
		t.Fatalf("Wait = %v", err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the capture helper did not exit once idle")
	}
	if s.alive() {
		<-s.done
	}
}
