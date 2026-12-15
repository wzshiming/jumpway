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

func Daemon() string {
	return fmt.Sprintf("Daemon")
}

func KeepAuthorization() string {
	return fmt.Sprintf("Keep Administrator Authorization")
}

func ManualProxy() string {
	return fmt.Sprintf("Manual Proxy")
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

func TUNOff() string {
	return fmt.Sprintf("Off")
}

func ProxyMode() string {
	return fmt.Sprintf("Proxy Mode")
}

func ExportCommand() string {
	return fmt.Sprintf("Export Command")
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

func Config() string {
	return fmt.Sprintf("Config")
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

func Log() string {
	return fmt.Sprintf("Log")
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
