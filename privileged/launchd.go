package privileged

import (
	"strings"
)

// launchdLabel is the label of the privileged service's job in launchd.
const launchdLabel = serviceName

// launchdPlist is the plist of the launch daemon of the privileged service, which runs exe for user on the socket launchd
// listens on, socket, from when it loads the job: launchd starts the service when JumpWay connects to the socket, and not
// at load nor again after it exits, as it stops itself once idle. Everyone may connect: the broker lets in only the user
// it starts helpers for. Its output goes to logDir, unless it is empty.
func launchdPlist(exe, user, socket, logDir string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + plistEscape(launchdLabel) + `</string>
	<key>ProgramArguments</key>
	<array>
`)
	for _, arg := range append([]string{exe}, serviceArguments(user)...) {
		b.WriteString("\t\t<string>" + plistEscape(arg) + "</string>\n")
	}
	b.WriteString(`	</array>
	<key>Sockets</key>
	<dict>
		<key>` + launchdSocketName + `</key>
		<dict>
			<key>SockPathName</key>
			<string>` + plistEscape(socket) + `</string>
			<key>SockPathMode</key>
			<integer>438</integer>
		</dict>
	</dict>
	<key>ThrottleInterval</key>
	<integer>1</integer>
`)
	if logDir != "" {
		b.WriteString("\t<key>StandardOutPath</key>\n\t<string>" + plistEscape(logDir+"/"+serviceName+".out.log") + "</string>\n")
		b.WriteString("\t<key>StandardErrorPath</key>\n\t<string>" + plistEscape(logDir+"/"+serviceName+".err.log") + "</string>\n")
	}
	b.WriteString("</dict>\n</plist>\n")
	return b.String()
}

// launchdSocketName is the name of the socket in the plist, under which the service asks launchd for it.
const launchdSocketName = "Listeners"

// plistEscape escapes s for the text of a plist element.
var plistEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;", "'", "&#39;").Replace
