package bored

import (
	"os"
	"testing"
	"time"
)

func TestSentReloadIsNotified(t *testing.T) {
	reloads, stop, err := NotifyReloads()
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for range 2 {
		if err := SendReload(os.Getpid()); err != nil {
			t.Fatal(err)
		}
		select {
		case <-reloads:
		case <-time.After(5 * time.Second):
			t.Fatal("the reload never came")
		}
	}
	stop()
	stop()
}
