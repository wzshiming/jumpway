// Package appapi holds what the app reports and the interface the user interfaces drive it through, so that the web UI
// services and the tray depend on it rather than on each other or on package control, which implements it. What it
// tells of the runtime is that of package api.
package appapi

import (
	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/settings"
)

// Status is what the user interfaces show about the running app: the web UI listener, the language, the launch at
// startup, the proxy modes and every enabled rule. The tray and the web UI show the same.
type Status struct {
	Address string `json:"address"`
	Running bool   `json:"running"`
	Error   string `json:"error,omitempty"`
	// OS is the system JumpWay runs on, as Go names it: linux, darwin, windows and so on.
	OS string `json:"os"`
	// Language is the language the tray and the web UI show.
	Language Language `json:"language"`
	// Startup is whether JumpWay launches at startup.
	Startup Startup `json:"startup"`
	// Modes are the proxy modes, as the tray offers them.
	Modes Modes            `json:"modes"`
	Rules []api.RuleStatus `json:"rules"`
}

// Language is the language the tray and the web UI show: the one the config sets, or that of the system JumpWay runs
// on when it sets none.
type Language struct {
	// Current is the language they show, en or zh.
	Current string `json:"current"`
	// Setting is the language the config sets; empty follows the system's.
	Setting string `json:"setting,omitempty"`
	// System is the language of the system, en or zh, which an empty Setting follows.
	System string `json:"system"`
}

// Startup is whether JumpWay launches at startup: whether the OS service that launches it, a login item of the user on
// macOS and a system service on Linux and Windows, is installed.
type Startup struct {
	// Supported tells that this system has a service manager to install the service with.
	Supported bool `json:"supported"`
	// Enabled tells that the service is installed.
	Enabled bool `json:"enabled"`
}

// The proxy modes, as SelectMode names them. ModeTUN and ModeTPROXY are the transparent proxy with the preset of
// that name, see config.Capture.Mode.
const (
	ModeSystemProxy      = "system-proxy"
	ModeTransparentProxy = "transparent-proxy"
	ModeTUN              = "tun"
	ModeTPROXY           = "tproxy"
)

// Modes are the proxy modes: the system proxy, which points the HTTP proxy of the system at a rule, and the
// transparent proxy, which captures the traffic of this machine through a rule with the TUN, the TPROXY entry or both,
// as its share of the traffic says, see config.Capture.
type Modes struct {
	SystemProxy      api.Mode `json:"system_proxy"`
	TransparentProxy api.Mode `json:"transparent_proxy"`
}

// Control is the app the user interfaces drive: its settings, applied, and the runtime they are applied to.
type Control interface {
	api.Inspector

	// Check reports why the settings are not to be saved: they are not valid, or the runtime would refuse them.
	Check(conf *settings.Settings) error
	// Reload applies the stored settings.
	Reload() error
	Status() Status
	// SelectMode makes the named rule the one the mode, ModeSystemProxy or ModeTransparentProxy, runs from, or turns
	// the mode off for an empty name, as the tray does, and returns once it applied; ModeTUN and ModeTPROXY select the
	// transparent proxy with that preset. The transparent proxy is saved in the config; the system proxy is not.
	SelectMode(mode, name string) error
	// SelectLanguage makes the tray and the web UI show the language of code, en or zh, or that of the system for an
	// empty code, as the tray does, saving it in the config, and returns once it applied.
	SelectLanguage(code string) error
	// CopyCommands expands the copy commands of settings as Copy Proxy Command of the tray would for the local HTTP
	// proxy rule called name, or, for an empty name, for the rule the system proxy is on, else the first such rule:
	// with its address, the no_proxy list as it runs and the PAC of settings.
	CopyCommands(settings settings.SystemProxy, name string) CopyCommands
	// SetStartup installs the OS service that launches JumpWay at startup, or removes it, as the tray does, and
	// returns once it applied, with the error of the service manager.
	SetStartup(enabled bool) error
}

// CopyCommands are the copy commands of Copy Proxy Command as the tray would copy them for a rule.
type CopyCommands struct {
	// Rule names the local HTTP proxy rule they were expanded for; empty when there is none, which leaves Commands
	// empty.
	Rule string `json:"rule,omitempty"`
	// Address is the address of the rule.
	Address string `json:"address,omitempty"`
	// Commands are the commands, expanded, in the order of the settings.
	Commands []settings.CopyCommand `json:"commands"`
}
