package keepalive

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// launchdThrottle is the least time launchd lets pass between two starts of the job, in seconds.
const launchdThrottle = int(RestartDelay / time.Second)

// launchdKeepAlive is the part of a launchd plist that Apply writes.
var launchdKeepAlive = "<key>KeepAlive</key>\n" +
	"\t<dict>\n" +
	"\t\t<key>SuccessfulExit</key>\n" +
	"\t\t<false/>\n" +
	"\t</dict>\n" +
	"\t<key>ThrottleInterval</key>\n" +
	"\t<integer>" + strconv.Itoa(launchdThrottle) + "</integer>"

// plistKeepAlive matches the KeepAlive of a plist, with the ThrottleInterval that follows it if any.
var plistKeepAlive = regexp.MustCompile(`<key>KeepAlive</key>\s*(?:<true/>|<false/>|<dict>[\s\S]*?</dict>)` +
	`(?:\s*<key>ThrottleInterval</key>\s*<integer>\d+</integer>)?`)

var errNoKeepAlive = errors.New("no KeepAlive key in the launchd plist")

// patchPlist returns plist with its KeepAlive replaced by launchdKeepAlive, and whether that changed it.
func patchPlist(plist string) (string, bool, error) {
	if strings.Contains(plist, launchdKeepAlive) {
		return plist, false, nil
	}
	loc := plistKeepAlive.FindStringIndex(plist)
	if loc == nil {
		return plist, false, errNoKeepAlive
	}
	return plist[:loc[0]] + launchdKeepAlive + plist[loc[1]:], true, nil
}
