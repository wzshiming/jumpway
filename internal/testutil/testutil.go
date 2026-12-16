// Package testutil holds the helpers the tests of several packages share: loopback echo servers, a free port, polling,
// a fake TUN device, DNS messages and rules. Only tests import it, and it imports only the standard library and outside
// modules, so that any package's tests can.
package testutil

import (
	"testing"
	"time"
)

// Eventually polls ready every 10ms until it holds, failing the test when it does not within timeout.
func Eventually(t testing.TB, timeout time.Duration, what string, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
