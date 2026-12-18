package privileged

import "testing"

func TestActivatedListenerOutsideLaunchd(t *testing.T) {
	// The test runs as no launchd job with a socket: launch_activate_socket, called without cgo, says so.
	ln, err := activatedListener()
	if ln != nil || err != nil {
		t.Fatalf("activatedListener() = %v, %v; want none", ln, err)
	}
}
