package i18n

import (
	locale "github.com/Xuanwo/go-locale"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	_ "golang.org/x/text/message/catalog"
)

//go:generate gotext -srclang=en update -out=catalog.go -lang=en,zh

// printer translates the messages into the language of the system.
var printer *message.Printer

func init() {
	printer = message.NewPrinter(GetLocale())
}

// GetLocale returns the language of the system, or English when it cannot be detected.
func GetLocale() language.Tag {
	tag, err := locale.Detect()
	if err != nil {
		return language.English
	}
	return tag
}

// Tray labels: the proxy modes and the rules offered for them.

// SystemProxy names the system proxy mode, in the tray and its tooltip.
func SystemProxy() string {
	return printer.Sprintf("System Proxy")
}

// TUN names the TUN capture mode, in the tray, its tooltip and the log.
func TUN() string {
	return printer.Sprintf("TUN")
}

// TPROXY names the TPROXY capture mode, in the tray, its tooltip and the log.
func TPROXY() string {
	return printer.Sprintf("TPROXY")
}

// Off is the choice that turns a proxy mode off, and the state of a mode that is off.
func Off() string {
	return printer.Sprintf("Off")
}

// ProxyMode is the log context of a change of the system proxy.
func ProxyMode() string {
	return printer.Sprintf("Proxy Mode")
}

// NoLocalRule stands in a menu of rules, and is the error of a copy, when no local rule is enabled.
func NoLocalRule() string {
	return printer.Sprintf("No enabled local rule")
}

// Rule states, shown next to each rule in the tray.

// Running is the state of a rule that serves.
func Running() string {
	return printer.Sprintf("Running")
}

// Retrying is the state of a rule that failed and is started again; attempt counts the tries.
func Retrying(attempt int) string {
	return printer.Sprintf("Retrying (%d)", attempt)
}

// Stopped is the state of a rule that does not run.
func Stopped() string {
	return printer.Sprintf("Stopped")
}

// Remote marks a rule that listens on a remote host, reached through its way.
func Remote() string {
	return printer.Sprintf("Remote")
}

// Tray labels: the menu entries. Each is also the log context of a failure of its action.

// OpenWebUI is the entry that opens the Web UI in the browser.
func OpenWebUI() string {
	return printer.Sprintf("Open Web UI")
}

// Rules is the submenu of the rules.
func Rules() string {
	return printer.Sprintf("Rules")
}

// NoRules stands in the rules submenu, and the header of the menu, when there are no rules.
func NoRules() string {
	return printer.Sprintf("No rules")
}

// RulesRunning sums up, in the header of the menu, how many of the rules run.
func RulesRunning(running, total int) string {
	return printer.Sprintf("%d/%d rules running", running, total)
}

// CopyProxyCommand is the submenu that copies to the clipboard a command that sets a rule as the proxy.
func CopyProxyCommand() string {
	return printer.Sprintf("Copy Proxy Command")
}

// Settings is the settings submenu.
func Settings() string {
	return printer.Sprintf("Settings")
}

// OpenConfigFolder is the entry that opens the folder of the config.
func OpenConfigFolder() string {
	return printer.Sprintf("Open Config Folder")
}

// OpenLog is the entry that opens the log file.
func OpenLog() string {
	return printer.Sprintf("Open Log")
}

// LaunchAtStartup is the checkbox that installs JumpWay as a service started with the system.
func LaunchAtStartup() string {
	return printer.Sprintf("Launch at Startup")
}

// EditConfig is the entry that opens the config in an editor.
func EditConfig() string {
	return printer.Sprintf("Edit Config")
}

// ReloadConfig is the entry that reloads the config, and the log context of a reload.
func ReloadConfig() string {
	return printer.Sprintf("Reload Config")
}

// WebUI names the Web UI where it cannot be opened, and is the context of its errors.
func WebUI() string {
	return printer.Sprintf("Web UI")
}

// About is the entry that opens the project page.
func About() string {
	return printer.Sprintf("About")
}

// Quit is the entry that quits JumpWay.
func Quit() string {
	return printer.Sprintf("Quit")
}

// Log and alert contexts: what JumpWay was doing when it logged or alerted.

// RedirectLog is the context of a failure to log to the log file.
func RedirectLog() string {
	return printer.Sprintf("Redirect Log")
}

// InitConfig is the context of a failure to load or create the config.
func InitConfig() string {
	return printer.Sprintf("Init Config")
}

// CrashedLastTime is the alert that the run before crashed.
func CrashedLastTime() string {
	return printer.Sprintf("Crashed Last Time")
}

// WriteClipboard is the context of a failure to copy to the clipboard.
func WriteClipboard() string {
	return printer.Sprintf("Write Clipboard")
}

// Args is the log context of the command-line arguments at start.
func Args() string {
	return printer.Sprintf("Args")
}

// OpenFile is the context of a failure to read a file the config names.
func OpenFile() string {
	return printer.Sprintf("Open File")
}

// Connect is the log context of a connection that a rule makes, through its proxy or not.
func Connect() string {
	return printer.Sprintf("Connect")
}

// UseProxy is the log context of a rule dialing the first proxy of its forward chain.
func UseProxy() string {
	return printer.Sprintf("Use Proxy")
}

// Listen is the log context of a rule or the Web UI listening on address.
func Listen(address string) string {
	return printer.Sprintf("Listen %s", address)
}

// Alert is the log context of a failure to show the desktop alert of message.
func Alert(message string) string {
	return printer.Sprintf("Alert %s", message)
}

// Capture retry messages: why a TUN or TPROXY capture is not on, and whether it is retried.

// TUNDenied tells that the privileges TUN needs were denied; it is not retried.
func TUNDenied() string {
	return printer.Sprintf("TUN denied; re-select it in the TUN menu or reload config to retry")
}

// TUNUnavailable tells that TUN could not start, for a cause that a retry would not fix.
func TUNUnavailable() string {
	return printer.Sprintf("TUN unavailable; re-select it in the TUN menu or reload config to retry")
}

// TPROXYUnavailable tells that TPROXY could not start, for a cause that a retry would not fix.
func TPROXYUnavailable() string {
	return printer.Sprintf("TPROXY unavailable; re-select it in the TPROXY menu or reload config to retry")
}

// TPROXYDenied tells that the privileges TPROXY needs were denied; it is not retried.
func TPROXYDenied() string {
	return printer.Sprintf("TPROXY denied; re-select it in the TPROXY menu or reload config to retry")
}

// TUNFailed tells that TUN failed and is retried.
func TUNFailed() string {
	return printer.Sprintf("TUN failed; retrying")
}

// TPROXYFailed tells that TPROXY failed and is retried.
func TPROXYFailed() string {
	return printer.Sprintf("TPROXY failed; retrying")
}
