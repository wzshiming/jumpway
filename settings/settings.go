// Package settings is the configuration of the app: config.yaml, which holds that of the runtime, package
// config, beside what the user interfaces and the system integration are set to (App), its checks, and the
// Store that reads and writes it under ~/.jumpway (store.go).
package settings

import (
	"errors"
	"fmt"

	"github.com/wzshiming/jumpway/i18n"
	"github.com/wzshiming/jumpway/settings/config"
	"gopkg.in/yaml.v3"
)

// Settings is the whole of config.yaml: the settings of the app and the configuration of the runtime, side by side.
type Settings struct {
	App
	config.Config
}

// App are the settings of the app itself, which the runtime knows nothing of.
type App struct {
	// WebUI is where the web UI listens.
	WebUI config.Address `yaml:"web_ui" json:"web_ui"`
	// SystemProxy is how the system proxy is set to a rule, and what Copy Proxy Command copies, see SystemProxy.
	SystemProxy SystemProxy `yaml:"system_proxy,omitempty" json:"system_proxy,omitempty,omitzero"`
	// Language is the language of the tray and the web UI, en or zh; absent, they show the language of the system
	// JumpWay runs on. Either of them changes it, and the other follows.
	Language string `yaml:"language,omitempty" json:"language,omitempty"`
	// Tray tells whether JumpWay shows its tray; absent, it does. With false it runs headless: the rules, the capture
	// and the web UI alone. It takes effect at the next start. The system service of Linux and Windows, with no
	// desktop, runs headless whatever it is.
	Tray *bool `yaml:"tray,omitempty" json:"tray,omitempty"`
}

// UnmarshalYAML reads both parts from the one mapping.
func (s *Settings) UnmarshalYAML(value *yaml.Node) error {
	if err := value.Decode(&s.App); err != nil {
		return err
	}
	return value.Decode(&s.Config)
}

// MarshalYAML writes both parts as one mapping. The inline fields alone would not do: package yaml leaves out those of
// a type that unmarshals itself, as config.Config does.
func (s Settings) MarshalYAML() (any, error) {
	var node, runtime yaml.Node
	if err := node.Encode(s.App); err != nil {
		return nil, err
	}
	if err := runtime.Encode(s.Config); err != nil {
		return nil, err
	}
	node.Content = append(node.Content, runtime.Content...)
	return &node, nil
}

// ShowTray tells whether JumpWay shows its tray, see Tray.
func (a *App) ShowTray() bool { return a.Tray == nil || *a.Tray }

// Validate checks conf as a whole, returning the first problem found. The messages name the offending field, as
// rules[0].listen.port, and are shown to the user.
func Validate(conf *Settings) error {
	if conf == nil {
		return errors.New("config is nil")
	}
	if err := config.CheckPortRange("web_ui.port", conf.WebUI.Port); err != nil {
		return err
	}
	if err := config.CheckEnum("language", conf.Language, append([]string{""}, i18n.Languages...)...); err != nil {
		return err
	}
	if err := validateSystemProxy("system_proxy", conf.SystemProxy); err != nil {
		return err
	}
	if err := config.Validate(&conf.Config); err != nil {
		return err
	}
	if conf.WebUI.Port != 0 && conf.WebUI.String() == conf.Metrics.String() {
		return fmt.Errorf("metrics address %s is already used by web_ui", conf.Metrics)
	}
	return conf.CheckAddressFree("web_ui", conf.WebUI)
}
