package engine

import (
	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
)

// CopyCommands expands the copy commands of settings as Copy Proxy Command of the tray would for the local HTTP proxy
// rule called name, or, for an empty name, for the rule the system proxy is on, else the first such rule.
func (e *Engine) CopyCommands(settings config.SystemProxy, name string) api.CopyCommands {
	return e.Snapshot().copyCommands(settings, name)
}

// copyCommands is CopyCommands of s.
func (s Snapshot) copyCommands(settings config.SystemProxy, name string) api.CopyCommands {
	result := api.CopyCommands{Commands: []config.CopyCommand{}}
	if name == "" {
		name = s.SystemProxyRule
		if s.LocalProxyAddress(name) == "" {
			name = ""
			for _, rule := range s.Rules {
				if rule.LocalProxy() {
					name = rule.Name
					break
				}
			}
		}
	}
	address := s.LocalProxyAddress(name)
	if address == "" {
		return result
	}
	result.Rule, result.Address = name, address
	values := config.CopyValues{Address: address, NoProxy: s.NoProxy, PAC: settings.PAC}
	for _, command := range settings.CopyCommandsOrDefault() {
		result.Commands = append(result.Commands, config.CopyCommand{Name: command.Name, Command: command.Expand(values)})
	}
	return result
}
