package settings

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
	command := CopyCommand{Command: "{address} {host} {port} %h %p {other} no_proxy={no_proxy} pac={pac}"}
	values := CopyValues{NoProxy: []string{"localhost", "10.0.0.0/8"}, PAC: "http://{host}:8080/{port}.pac"}
	for address, want := range map[string]string{
		"127.0.0.1:1087": "127.0.0.1:1087 127.0.0.1 1087 %h %p {other} no_proxy=localhost,10.0.0.0/8 pac=http://127.0.0.1:8080/1087.pac",
		"[::1]:1087":     "[::1]:1087 ::1 1087 %h %p {other} no_proxy=localhost,10.0.0.0/8 pac=http://::1:8080/1087.pac",
	} {
		values.Address = address
		if got := command.Expand(values); got != want {
			test.Errorf("Expand(%q) = %q, want %q", address, got, want)
		}
	}
	if got := (CopyCommand{Command: "[{no_proxy}][{pac}]"}).Expand(CopyValues{Address: "127.0.0.1:1"}); got != "[][]" {
		test.Errorf("empty values expand to %q", got)
	}
	if got := (SystemProxy{PAC: "http://{address}/proxy.pac"}).ExpandPAC("127.0.0.1:1087"); got != "http://127.0.0.1:1087/proxy.pac" {
		test.Errorf("ExpandPAC = %q", got)
	}
}

func TestValidateSystemProxy(test *testing.T) {
	for _, scenario := range []struct {
		settings SystemProxy
		err      string
	}{
		{settings: SystemProxy{}},
		{settings: SystemProxy{Protocols: []string{"http", "https", "socks", "ftp"}, Bypass: true, CopyCommands: DefaultCopyCommands}},
		{settings: SystemProxy{PAC: "http://{address}/proxy.pac", AutoDetect: true, Exclusive: true}},
		{settings: SystemProxy{PAC: "file:///etc/proxy.pac"}},
		{settings: SystemProxy{PAC: "proxy.pac"}, err: `system_proxy.pac "proxy.pac" has no scheme`},
		{settings: SystemProxy{PAC: "http:///proxy.pac"}, err: `system_proxy.pac "http:///proxy.pac" has no host`},
		{settings: SystemProxy{Protocols: []string{"gopher"}}, err: `system_proxy.protocols[0] "gopher" is unknown`},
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
