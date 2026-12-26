package control

import (
	"github.com/wzshiming/jumpway/app/appapi"
	"github.com/wzshiming/jumpway/settings"
)

// CopyCommands expands the copy commands of conf as Copy Proxy Command of the tray would for the local HTTP proxy
// rule called name, or, for an empty name, for the rule the system proxy is on, else the first such rule.
func (c *Controller) CopyCommands(conf settings.SystemProxy, name string) appapi.CopyCommands {
	return c.Snapshot().copyCommands(conf, name)
}

// copyCommands is CopyCommands of s.
func (s Snapshot) copyCommands(conf settings.SystemProxy, name string) appapi.CopyCommands {
	result := appapi.CopyCommands{Commands: []settings.CopyCommand{}}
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
	values := settings.CopyValues{Address: address, NoProxy: s.NoProxy, PAC: conf.PAC}
	for _, command := range conf.CopyCommandsOrDefault() {
		result.Commands = append(result.Commands, settings.CopyCommand{Name: command.Name, Command: command.Expand(values)})
	}
	return result
}
