//go:build !darwin

package tray

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	runRuntime()
	os.Exit(m.Run())
}
