package keepalive

import (
	"errors"
	"strings"
	"testing"
)

// kardianosPlist is a plist as github.com/kardianos/service writes it.
func kardianosPlist(keepAlive string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Disabled</key>
	<false/>
	<key>KeepAlive</key>
	<` + keepAlive + `/>
	<key>Label</key>
	<string>JumpWay</string>
	<key>ProgramArguments</key>
	<array>
		<string>/Applications/JumpWay.app/Contents/MacOS/jumpway</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>SessionCreate</key>
	<false/>
</dict>
</plist>
`
}

func TestPatchPlist(t *testing.T) {
	for _, keepAlive := range []string{"false", "true"} {
		t.Run(keepAlive, func(t *testing.T) {
			original := kardianosPlist(keepAlive)
			patched, changed, err := patchPlist(original)
			if err != nil || !changed {
				t.Fatalf("patchPlist = %v, %v", changed, err)
			}
			if !strings.Contains(patched, launchdKeepAlive) || strings.Count(patched, "<key>KeepAlive</key>") != 1 {
				t.Fatalf("patched plist:\n%s", patched)
			}
			if want := strings.Replace(original, "<key>KeepAlive</key>\n\t<"+keepAlive+"/>", launchdKeepAlive, 1); patched != want {
				t.Fatalf("patched plist:\n%s\nwant:\n%s", patched, want)
			}
			again, changed, err := patchPlist(patched)
			if err != nil || changed || again != patched {
				t.Fatalf("patching again = %v, %v", changed, err)
			}
		})
	}
}

func TestPatchPlistReplacesAnEarlierDict(t *testing.T) {
	earlier := strings.Replace(kardianosPlist("false"), "<false/>\n\t<key>Label</key>",
		"<dict>\n\t\t<key>Crashed</key>\n\t\t<true/>\n\t</dict>\n\t<key>ThrottleInterval</key>\n\t<integer>30</integer>\n\t<key>Label</key>", 1)
	patched, changed, err := patchPlist(earlier)
	if err != nil || !changed {
		t.Fatalf("patchPlist = %v, %v", changed, err)
	}
	if strings.Contains(patched, "Crashed") || strings.Count(patched, "ThrottleInterval") != 1 || !strings.Contains(patched, launchdKeepAlive) {
		t.Fatalf("patched plist:\n%s", patched)
	}
}

func TestPatchPlistWithoutKeepAlive(t *testing.T) {
	plist := strings.Replace(kardianosPlist("false"), "<key>KeepAlive</key>\n\t<false/>\n", "", 1)
	if _, changed, err := patchPlist(plist); !errors.Is(err, errNoKeepAlive) || changed {
		t.Fatalf("patchPlist = %v, %v, want %v", changed, err, errNoKeepAlive)
	}
}

func TestSystemdDropIn(t *testing.T) {
	for _, line := range []string{"[Unit]\nStartLimitIntervalSec=0\n", "[Service]\nRestart=on-failure\nRestartSec=1\nWatchdogSec=300\nNotifyAccess=main\n"} {
		if !strings.Contains(systemdDropIn, line) {
			t.Errorf("drop-in lacks %q:\n%s", line, systemdDropIn)
		}
	}
}
