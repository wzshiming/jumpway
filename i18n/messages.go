package i18n

import (
	locale "github.com/Xuanwo/go-locale"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	_ "golang.org/x/text/message/catalog"
)

//go:generate gotext -srclang=en update -out=catalog.go -lang=en,zh

var (
	fmt *message.Printer
)

func init() {
	fmt = message.NewPrinter(GetLocale())
}

func GetLocale() language.Tag {
	tag, err := locale.Detect()
	if err != nil {
		return language.English
	}
	return tag
}

func SystemProxy() string {
	return fmt.Sprintf("System Proxy")
}

func TUN() string {
	return fmt.Sprintf("TUN")
}

func TPROXY() string {
	return fmt.Sprintf("TPROXY")
}

func Off() string {
	return fmt.Sprintf("Off")
}

func ProxyMode() string {
	return fmt.Sprintf("Proxy Mode")
}

func NoLocalRule() string {
	return fmt.Sprintf("No enabled local rule")
}

func Running() string {
	return fmt.Sprintf("Running")
}

func Retrying(attempt int) string {
	return fmt.Sprintf("Retrying (%d)", attempt)
}

func Stopped() string {
	return fmt.Sprintf("Stopped")
}

func Remote() string {
	return fmt.Sprintf("Remote")
}

func OpenWebUI() string {
	return fmt.Sprintf("Open Web UI")
}

func Rules() string {
	return fmt.Sprintf("Rules")
}

func NoRules() string {
	return fmt.Sprintf("No rules")
}

func RulesRunning(running, total int) string {
	return fmt.Sprintf("%d/%d rules running", running, total)
}

func CopyProxyCommand() string {
	return fmt.Sprintf("Copy Proxy Command")
}

func Settings() string {
	return fmt.Sprintf("Settings")
}

func OpenConfigFolder() string {
	return fmt.Sprintf("Open Config Folder")
}

func OpenLog() string {
	return fmt.Sprintf("Open Log")
}

func LaunchAtStartup() string {
	return fmt.Sprintf("Launch at Startup")
}

func EditConfig() string {
	return fmt.Sprintf("Edit Config")
}

func ReloadConfig() string {
	return fmt.Sprintf("Reload Config")
}

func WebUI() string {
	return fmt.Sprintf("Web UI")
}

func About() string {
	return fmt.Sprintf("About")
}

func Quit() string {
	return fmt.Sprintf("Quit")
}

func RedirectLog() string {
	return fmt.Sprintf("Redirect Log")
}

func InitConfig() string {
	return fmt.Sprintf("Init Config")
}

func CrashedLastTime() string {
	return fmt.Sprintf("Crashed Last Time")
}

func WriteClipboard() string {
	return fmt.Sprintf("Write Clipboard")
}

func Args() string {
	return fmt.Sprintf("Args")
}

func OpenFile() string {
	return fmt.Sprintf("Open File")
}

func Connect() string {
	return fmt.Sprintf("Connect")
}

func UseProxy() string {
	return fmt.Sprintf("Use Proxy")
}

func Listen(address string) string {
	return fmt.Sprintf("Listen %s", address)
}

func Alert(message string) string {
	return fmt.Sprintf("Alert %s", message)
}

func TUNDenied() string {
	return fmt.Sprintf("TUN denied; re-select it in the TUN menu or reload config to retry")
}

func TUNUnavailable() string {
	return fmt.Sprintf("TUN unavailable; re-select it in the TUN menu or reload config to retry")
}

func TPROXYUnavailable() string {
	return fmt.Sprintf("TPROXY unavailable; re-select it in the TPROXY menu or reload config to retry")
}

func TPROXYDenied() string {
	return fmt.Sprintf("TPROXY denied; re-select it in the TPROXY menu or reload config to retry")
}

func TUNFailed() string {
	return fmt.Sprintf("TUN failed; retrying")
}

func TPROXYFailed() string {
	return fmt.Sprintf("TPROXY failed; retrying")
}
