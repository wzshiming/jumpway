package privileged

import (
	"strings"
	"testing"
)

func TestSystemdUnitsStartTheServiceOnItsSocket(t *testing.T) {
	socket, err := systemdSocket("/run/jumpway-helper.sock")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[Socket]\n", "ListenStream=/run/jumpway-helper.sock\n", "SocketMode=0666\n", "WantedBy=sockets.target\n"} {
		if !strings.Contains(socket, want) {
			t.Errorf("socket unit lacks %q:\n%s", want, socket)
		}
	}
	svc, err := systemdService("/usr/local/libexec/jumpway-helper/jumpway", "1000")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Requires=" + systemdSocketUnit + "\n",
		"ExecStart=/usr/local/libexec/jumpway-helper/jumpway privileged-service run -user 1000\n",
	} {
		if !strings.Contains(svc, want) {
			t.Errorf("service unit lacks %q:\n%s", want, svc)
		}
	}
	// Started by its socket alone, at no boot, and never again after it stops itself.
	for _, unwanted := range []string{"[Install]", "Restart="} {
		if strings.Contains(svc, unwanted) {
			t.Errorf("service unit has %q:\n%s", unwanted, svc)
		}
	}
}

func TestSystemdUnitsRefuseWhatSystemdWouldReadOtherwise(t *testing.T) {
	for _, user := range []string{"", "1000\nExecStartPre=/bin/sh", "a b", "50%", `"x"`} {
		if _, err := systemdService("/opt/jumpway", user); err == nil {
			t.Errorf("systemdService(user %q) succeeded", user)
		}
	}
	if _, err := systemdSocket("/run/a b.sock"); err == nil {
		t.Error("systemdSocket with a space succeeded")
	}
}

func TestLaunchdPlistStartsTheServiceOnItsSocket(t *testing.T) {
	plist := launchdPlist("/Library/PrivilegedHelperTools/JumpWayHelper/jumpway", "501", "/Library/PrivilegedHelperTools/JumpWayHelper/helper.sock", "/var/log")
	for _, want := range []string{
		"<key>Label</key>\n\t<string>JumpWayHelper</string>",
		"<string>/Library/PrivilegedHelperTools/JumpWayHelper/jumpway</string>\n\t\t<string>privileged-service</string>\n\t\t<string>run</string>\n\t\t<string>-user</string>\n\t\t<string>501</string>\n",
		"<key>Sockets</key>\n\t<dict>\n\t\t<key>" + launchdSocketName + "</key>",
		"<key>SockPathName</key>\n\t\t\t<string>/Library/PrivilegedHelperTools/JumpWayHelper/helper.sock</string>",
		"<key>SockPathMode</key>\n\t\t\t<integer>438</integer>",
		"<string>/var/log/JumpWayHelper.err.log</string>",
	} {
		if !strings.Contains(plist, want) {
			t.Errorf("plist lacks %q:\n%s", want, plist)
		}
	}
	// launchd starts it for a connection alone: not at load, nor again after it stops itself.
	for _, unwanted := range []string{"RunAtLoad", "KeepAlive"} {
		if strings.Contains(plist, unwanted) {
			t.Errorf("plist has %s:\n%s", unwanted, plist)
		}
	}
	if plist := launchdPlist("/a&b<c>", "1", "/s", ""); !strings.Contains(plist, "<string>/a&amp;b&lt;c&gt;</string>") || strings.Contains(plist, "StandardOutPath") {
		t.Errorf("plist does not escape, or names a log without a directory:\n%s", plist)
	}
}
