package configs

import (
	"errors"
)

// ModeSelection is the rule a proxy mode runs from.
type ModeSelection struct {
	// Rule names the rule; empty turns the mode off.
	Rule string `json:"rule"`
}

// UpdateMode makes the named rule the one the proxy mode, system-proxy or transparent-proxy, runs from, or turns the mode off for an empty rule, as the tray does: the transparent proxy is saved in the config with its mode, tun and tproxy select it with that mode, the system proxy is not saved; the status tells the modes
// #route:"PUT /modes/{mode}"#
func (s *ConfigsService) UpdateMode(mode string /* #name:"mode"# */, selection *ModeSelection) (err error) {
	if selection == nil {
		return errors.New("mode selection is nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runtime.SelectMode(mode, selection.Rule)
}

// LanguageSelection is the language the tray and the web UI show.
type LanguageSelection struct {
	// Language is en or zh; empty follows the system JumpWay runs on.
	Language string `json:"language"`
}

// UpdateLanguage makes the tray and the web UI show the language, en or zh, or that of the system for an empty one, saving it in the config; the status tells the language
// #route:"PUT /language"#
func (s *ConfigsService) UpdateLanguage(language *LanguageSelection) (err error) {
	if language == nil {
		return errors.New("language selection is nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runtime.SelectLanguage(language.Language)
}

// StartupSelection is whether JumpWay launches at startup.
type StartupSelection struct {
	// Enabled installs the OS service that launches JumpWay at startup; false removes it.
	Enabled bool `json:"enabled"`
}

// UpdateStartup installs the OS service that launches JumpWay at startup, a login item on macOS and a system service on Linux and Windows, or removes it, as the tray does; the status tells whether it is installed
// #route:"PUT /startup"#
func (s *ConfigsService) UpdateStartup(startup *StartupSelection) (err error) {
	if startup == nil {
		return errors.New("startup selection is nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runtime.SetStartup(startup.Enabled)
}
