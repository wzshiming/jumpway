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

func GetLocale() language.Tag {
	tag, err := locale.Detect()
	if err != nil {
		return language.English
	}
	return tag
}

func SystemProxy() string {
	return printer.Sprintf("System Proxy")
}

func TUN() string {
	return printer.Sprintf("TUN")
}

func TPROXY() string {
	return printer.Sprintf("TPROXY")
}

func Off() string {
	return printer.Sprintf("Off")
}

func ProxyMode() string {
	return printer.Sprintf("Proxy Mode")
}

func NoLocalRule() string {
	return printer.Sprintf("No enabled local rule")
}

func Running() string {
	return printer.Sprintf("Running")
}

func Retrying(attempt int) string {
	return printer.Sprintf("Retrying (%d)", attempt)
}

func Stopped() string {
	return printer.Sprintf("Stopped")
}

func Remote() string {
	return printer.Sprintf("Remote")
}

func OpenWebUI() string {
	return printer.Sprintf("Open Web UI")
}

func Rules() string {
	return printer.Sprintf("Rules")
}

func NoRules() string {
	return printer.Sprintf("No rules")
}

func RulesRunning(running, total int) string {
	return printer.Sprintf("%d/%d rules running", running, total)
}

func CopyProxyCommand() string {
	return printer.Sprintf("Copy Proxy Command")
}

func Settings() string {
	return printer.Sprintf("Settings")
}

func OpenConfigFolder() string {
	return printer.Sprintf("Open Config Folder")
}

func OpenLog() string {
	return printer.Sprintf("Open Log")
}

func LaunchAtStartup() string {
	return printer.Sprintf("Launch at Startup")
}

func EditConfig() string {
	return printer.Sprintf("Edit Config")
}

func ReloadConfig() string {
	return printer.Sprintf("Reload Config")
}

func WebUI() string {
	return printer.Sprintf("Web UI")
}

func About() string {
	return printer.Sprintf("About")
}

func Quit() string {
	return printer.Sprintf("Quit")
}

func RedirectLog() string {
	return printer.Sprintf("Redirect Log")
}

func InitConfig() string {
	return printer.Sprintf("Init Config")
}

func CrashedLastTime() string {
	return printer.Sprintf("Crashed Last Time")
}

func WriteClipboard() string {
	return printer.Sprintf("Write Clipboard")
}

func Args() string {
	return printer.Sprintf("Args")
}

func OpenFile() string {
	return printer.Sprintf("Open File")
}

func Connect() string {
	return printer.Sprintf("Connect")
}

func UseProxy() string {
	return printer.Sprintf("Use Proxy")
}

func Listen(address string) string {
	return printer.Sprintf("Listen %s", address)
}

func Alert(message string) string {
	return printer.Sprintf("Alert %s", message)
}

func TUNDenied() string {
	return printer.Sprintf("TUN denied; re-select it in the TUN menu or reload config to retry")
}

func TUNUnavailable() string {
	return printer.Sprintf("TUN unavailable; re-select it in the TUN menu or reload config to retry")
}

func TPROXYUnavailable() string {
	return printer.Sprintf("TPROXY unavailable; re-select it in the TPROXY menu or reload config to retry")
}

func TPROXYDenied() string {
	return printer.Sprintf("TPROXY denied; re-select it in the TPROXY menu or reload config to retry")
}

func TUNFailed() string {
	return printer.Sprintf("TUN failed; retrying")
}

func TPROXYFailed() string {
	return printer.Sprintf("TPROXY failed; retrying")
}
