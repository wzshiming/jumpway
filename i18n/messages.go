package i18n

import (
	"slices"
	"sync"
	"sync/atomic"

	locale "github.com/Xuanwo/go-locale"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	_ "golang.org/x/text/message/catalog"
)

//go:generate gotext -srclang=en update -out=catalog.go -lang=en,zh

// The languages JumpWay shows, by their codes.
const (
	English = "en"
	Chinese = "zh"
)

// Languages are the codes of the languages JumpWay shows, English first.
var Languages = []string{English, Chinese}

// current is the printer of the language the messages read in, with its code; SetLanguage replaces it.
var current atomic.Pointer[translation]

// translation is a language the messages read in: its code, its printer, and the messages with no arguments it has
// translated already, by their English text, so that a message logged for each connection is translated once.
type translation struct {
	code    string
	printer *message.Printer
	// constants holds the translated messages with no arguments, by their English text, as strings.
	constants sync.Map
}

func init() {
	SetLanguage("")
}

// printer translates the messages into the current language.
func printer() *message.Printer {
	return current.Load().printer
}

// cached is the message of English text key in the current language, as translate gives it the first time and the
// translation keeps it for the next. Translate reads the printer itself, so that gotext finds the literal text in it;
// what it gives is kept only while the language it was read in is still the current one, so that a SetLanguage
// meanwhile does not leave a message of the language before in the translation after.
func cached(key string, translate func() string) string {
	t := current.Load()
	if text, ok := t.constants.Load(key); ok {
		return text.(string)
	}
	text := translate()
	if current.Load() == t {
		t.constants.Store(key, text)
	}
	return text
}

// GetLocale returns the language of the system, or English when it cannot be detected.
func GetLocale() language.Tag {
	tag, err := locale.Detect()
	if err != nil {
		return language.English
	}
	return tag
}

// SystemLanguage is the code of the language of the system among Languages; English when it is none of them.
func SystemLanguage() string {
	return match(GetLocale())
}

// SetLanguage makes the messages read in the language of code, one of Languages; empty, or any other, is the
// language of the system.
func SetLanguage(code string) {
	if !slices.Contains(Languages, code) {
		code = SystemLanguage()
	}
	if previous := current.Load(); previous != nil && previous.code == code {
		return
	}
	current.Store(&translation{code: code, printer: message.NewPrinter(language.Make(code))})
}

// CurrentLanguage is the code of the language the messages read in, one of Languages.
func CurrentLanguage() string {
	return current.Load().code
}

// LanguageName is the name of the language of code in that language, as a choice of languages shows it.
func LanguageName(code string) string {
	switch code {
	case Chinese:
		return "中文"
	case English:
		return "English"
	}
	return code
}

// match is the code of the language of Languages the catalog shows for tag; English when it has none of them.
func match(tag language.Tag) string {
	matched, _, confidence := message.DefaultCatalog.Matcher().Match(tag)
	if confidence == language.No {
		return English
	}
	base, _ := matched.Base()
	if code := base.String(); slices.Contains(Languages, code) {
		return code
	}
	return English
}

// Tray labels: the proxy modes and the rules offered for them.

// SystemProxy names the system proxy mode, in the tray and its tooltip.
func SystemProxy() string {
	return cached("System Proxy", func() string {
		return printer().Sprintf("System Proxy")
	})
}

// TUN names the TUN capture mode, in the tray, its tooltip and the log.
func TUN() string {
	return cached("TUN", func() string {
		return printer().Sprintf("TUN")
	})
}

// TPROXY names the TPROXY capture mode, in the tray, its tooltip and the log.
func TPROXY() string {
	return cached("TPROXY", func() string {
		return printer().Sprintf("TPROXY")
	})
}

// TransparentProxy names the transparent proxy mode, which captures the traffic of the machine through the TUN, the
// TPROXY entry or both, in the tray, its tooltip and the log.
func TransparentProxy() string {
	return cached("Transparent Proxy", func() string {
		return printer().Sprintf("Transparent Proxy")
	})
}

// Off is the choice that turns a proxy mode off, and the state of a mode that is off.
func Off() string {
	return cached("Off", func() string {
		return printer().Sprintf("Off")
	})
}

// ProxyMode is the log context of a change of the system proxy.
func ProxyMode() string {
	return cached("Proxy Mode", func() string {
		return printer().Sprintf("Proxy Mode")
	})
}

// NoLocalRule stands in a menu of rules, and is the error of a copy, when no local rule is enabled.
func NoLocalRule() string {
	return cached("No enabled local rule", func() string {
		return printer().Sprintf("No enabled local rule")
	})
}

// Rule states, shown next to each rule in the tray.

// Running is the state of a rule that serves.
func Running() string {
	return cached("Running", func() string {
		return printer().Sprintf("Running")
	})
}

// Retrying is the state of a rule that failed and is started again; attempt counts the tries.
func Retrying(attempt int) string {
	return printer().Sprintf("Retrying (%d)", attempt)
}

// Stopped is the state of a rule that does not run.
func Stopped() string {
	return cached("Stopped", func() string {
		return printer().Sprintf("Stopped")
	})
}

// Remote marks a rule that listens on a remote host, reached through its way.
func Remote() string {
	return cached("Remote", func() string {
		return printer().Sprintf("Remote")
	})
}

// Tray labels: the menu entries. Each is also the log context of a failure of its action.

// OpenWebUI is the entry that opens the Web UI in the browser.
func OpenWebUI() string {
	return cached("Open Web UI", func() string {
		return printer().Sprintf("Open Web UI")
	})
}

// Rules is the submenu of the rules.
func Rules() string {
	return cached("Rules", func() string {
		return printer().Sprintf("Rules")
	})
}

// NoRules stands in the rules submenu, and the header of the menu, when there are no rules.
func NoRules() string {
	return cached("No rules", func() string {
		return printer().Sprintf("No rules")
	})
}

// RulesRunning sums up, in the header of the menu, how many of the rules run.
func RulesRunning(running, total int) string {
	return printer().Sprintf("%d/%d rules running", running, total)
}

// CopyProxyCommand is the submenu that copies to the clipboard a command that sets a rule as the proxy.
func CopyProxyCommand() string {
	return cached("Copy Proxy Command", func() string {
		return printer().Sprintf("Copy Proxy Command")
	})
}

// Settings is the settings submenu.
func Settings() string {
	return cached("Settings", func() string {
		return printer().Sprintf("Settings")
	})
}

// Language is the submenu of the languages of the tray and the web UI.
func Language() string {
	return cached("Language", func() string {
		return printer().Sprintf("Language")
	})
}

// FollowSystem is the choice of the language of the system, in the language submenu.
func FollowSystem() string {
	return cached("Follow System", func() string {
		return printer().Sprintf("Follow System")
	})
}

// OpenConfigFolder is the entry that opens the folder of the config.
func OpenConfigFolder() string {
	return cached("Open Config Folder", func() string {
		return printer().Sprintf("Open Config Folder")
	})
}

// OpenLog is the entry that opens the log file.
func OpenLog() string {
	return cached("Open Log", func() string {
		return printer().Sprintf("Open Log")
	})
}

// LaunchAtStartup is the checkbox that installs JumpWay as a service started with the system.
func LaunchAtStartup() string {
	return cached("Launch at Startup", func() string {
		return printer().Sprintf("Launch at Startup")
	})
}

// EditConfig is the entry that opens the config in an editor.
func EditConfig() string {
	return cached("Edit Config", func() string {
		return printer().Sprintf("Edit Config")
	})
}

// ReloadConfig is the entry that reloads the config, and the log context of a reload.
func ReloadConfig() string {
	return cached("Reload Config", func() string {
		return printer().Sprintf("Reload Config")
	})
}

// WebUI names the Web UI where it cannot be opened, and is the context of its errors.
func WebUI() string {
	return cached("Web UI", func() string {
		return printer().Sprintf("Web UI")
	})
}

// About is the entry that opens the project page.
func About() string {
	return cached("About", func() string {
		return printer().Sprintf("About")
	})
}

// Quit is the entry that quits JumpWay.
func Quit() string {
	return cached("Quit", func() string {
		return printer().Sprintf("Quit")
	})
}

// Log and alert contexts: what JumpWay was doing when it logged or alerted.

// RedirectLog is the context of a failure to log to the log file.
func RedirectLog() string {
	return cached("Redirect Log", func() string {
		return printer().Sprintf("Redirect Log")
	})
}

// InitConfig is the context of a failure to load or create the config.
func InitConfig() string {
	return cached("Init Config", func() string {
		return printer().Sprintf("Init Config")
	})
}

// CrashedLastTime is the alert that the run before crashed.
func CrashedLastTime() string {
	return cached("Crashed Last Time", func() string {
		return printer().Sprintf("Crashed Last Time")
	})
}

// WriteClipboard is the context of a failure to copy to the clipboard.
func WriteClipboard() string {
	return cached("Write Clipboard", func() string {
		return printer().Sprintf("Write Clipboard")
	})
}

// Args is the log context of the command-line arguments at start.
func Args() string {
	return cached("Args", func() string {
		return printer().Sprintf("Args")
	})
}

// OpenFile is the context of a failure to read a file the config names.
func OpenFile() string {
	return cached("Open File", func() string {
		return printer().Sprintf("Open File")
	})
}

// Connect is the log context of a connection that a rule makes, through its proxy or not.
func Connect() string {
	return cached("Connect", func() string {
		return printer().Sprintf("Connect")
	})
}

// UseProxy is the log context of a rule dialing the first proxy of its forward chain.
func UseProxy() string {
	return cached("Use Proxy", func() string {
		return printer().Sprintf("Use Proxy")
	})
}

// Route is the log context of a connection that a route of a rule sends another way than the rule's own.
func Route() string {
	return cached("Route", func() string {
		return printer().Sprintf("Route")
	})
}

// List is the log context of a list of the routes being read or downloaded.
func List() string {
	return cached("List", func() string {
		return printer().Sprintf("List")
	})
}

// Listen is the log context of a rule or the Web UI listening on address.
func Listen(address string) string {
	return printer().Sprintf("Listen %s", address)
}

// Alert is the log context of a failure to show the desktop alert of message.
func Alert(message string) string {
	return printer().Sprintf("Alert %s", message)
}

// Capture retry messages: why a TUN or TPROXY capture is not on, and whether it is retried.

// TUNDenied tells that the privileges TUN needs were denied; it is not retried.
func TUNDenied() string {
	return cached("TUN denied; re-select it in the Transparent Proxy menu or reload config to retry", func() string {
		return printer().Sprintf("TUN denied; re-select it in the Transparent Proxy menu or reload config to retry")
	})
}

// TUNUnavailable tells that TUN could not start, for a cause that a retry would not fix.
func TUNUnavailable() string {
	return cached("TUN unavailable; re-select it in the Transparent Proxy menu or reload config to retry", func() string {
		return printer().Sprintf("TUN unavailable; re-select it in the Transparent Proxy menu or reload config to retry")
	})
}

// TPROXYUnavailable tells that TPROXY could not start, for a cause that a retry would not fix.
func TPROXYUnavailable() string {
	return cached("TPROXY unavailable; re-select it in the Transparent Proxy menu or reload config to retry", func() string {
		return printer().Sprintf("TPROXY unavailable; re-select it in the Transparent Proxy menu or reload config to retry")
	})
}

// TPROXYDenied tells that the privileges TPROXY needs were denied; it is not retried.
func TPROXYDenied() string {
	return cached("TPROXY denied; re-select it in the Transparent Proxy menu or reload config to retry", func() string {
		return printer().Sprintf("TPROXY denied; re-select it in the Transparent Proxy menu or reload config to retry")
	})
}

// TUNFailed tells that TUN failed and is retried.
func TUNFailed() string {
	return cached("TUN failed; retrying", func() string {
		return printer().Sprintf("TUN failed; retrying")
	})
}

// TPROXYFailed tells that TPROXY failed and is retried.
func TPROXYFailed() string {
	return cached("TPROXY failed; retrying", func() string {
		return printer().Sprintf("TPROXY failed; retrying")
	})
}
