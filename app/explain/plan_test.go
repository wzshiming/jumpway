package explain

import (
	"testing"

	"github.com/wzshiming/jumpway/app/translate"
	"github.com/wzshiming/jumpway/settings/config"
)

// TestTheTUNIsOnForItsMode has the entries of capture on, whether a rule carries them or not: the TUN's addresses are
// then what the rules of both entries name.
func TestTheTUNIsOnForItsMode(t *testing.T) {
	for mode, want := range map[string]bool{config.CaptureTUN: true, config.CaptureAuto: true, config.CaptureTPROXY: false} {
		e := New(nil, func() translate.Options { return translate.Options{ConfigDir: t.TempDir()} })
		out, _, err := e.translate(&config.Config{Capture: config.Capture{Mode: mode}})
		if err != nil {
			t.Fatal(err)
		}
		if out.TUN.Enabled != want {
			t.Errorf("%s: the TUN is on %v, want %v", mode, out.TUN.Enabled, want)
		}
	}
}
