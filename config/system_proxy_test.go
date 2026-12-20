package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestSystemProxyDefaults(test *testing.T) {
	var settings SystemProxy
	if got := settings.ProtocolsOrDefault(); !reflect.DeepEqual(got, []string{"http", "https"}) {
		test.Fatalf("default protocols = %q", got)
	}
	if got := settings.CopyCommandsOrDefault(); !reflect.DeepEqual(got, DefaultCopyCommands) {
		test.Fatalf("default commands = %+v", got)
	}
	settings = SystemProxy{Protocols: []string{"socks"}, CopyCommands: []CopyCommand{{Name: "a", Command: "b"}}}
	if got := settings.ProtocolsOrDefault(); !reflect.DeepEqual(got, []string{"socks"}) {
		test.Fatalf("protocols = %q", got)
	}
	if got := settings.CopyCommandsOrDefault(); len(got) != 1 || got[0].Name != "a" {
		test.Fatalf("commands = %+v", got)
	}
}

func TestCopyCommandExpand(test *testing.T) {
	command := CopyCommand{Command: "{address} {host} {port} %h %p {other}"}
	for address, want := range map[string]string{
		"127.0.0.1:1087": "127.0.0.1:1087 127.0.0.1 1087 %h %p {other}",
		"[::1]:1087":     "[::1]:1087 ::1 1087 %h %p {other}",
	} {
		if got := command.Expand(address); got != want {
			test.Errorf("Expand(%q) = %q, want %q", address, got, want)
		}
	}
}

func TestValidateSystemProxy(test *testing.T) {
	for _, scenario := range []struct {
		settings SystemProxy
		err      string
	}{
		{settings: SystemProxy{}},
		{settings: SystemProxy{Protocols: []string{"http", "https", "socks"}, Bypass: true, CopyCommands: DefaultCopyCommands}},
		{settings: SystemProxy{Protocols: []string{"ftp"}}, err: `system_proxy.protocols[0] "ftp" is unknown`},
		{settings: SystemProxy{Protocols: []string{"http", "http"}}, err: `system_proxy.protocols[1] "http" is listed twice`},
		{settings: SystemProxy{CopyCommands: []CopyCommand{{Command: "x"}}}, err: "system_proxy.copy_commands[0].name is empty"},
		{settings: SystemProxy{CopyCommands: []CopyCommand{{Name: "a"}}}, err: "system_proxy.copy_commands[0].command is empty"},
		{settings: SystemProxy{CopyCommands: []CopyCommand{{Name: "a", Command: "x"}, {Name: " a ", Command: "y"}}}, err: `system_proxy.copy_commands[1].name "a" is used twice`},
	} {
		err := validateSystemProxy("system_proxy", scenario.settings)
		if (err == nil) != (scenario.err == "") || (err != nil && !strings.Contains(err.Error(), scenario.err)) {
			test.Errorf("validateSystemProxy(%+v) = %v, want %q", scenario.settings, err, scenario.err)
		}
	}
}
