package engine

import (
	"reflect"
	"testing"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/jumpway/engine/api"
)

func TestSnapshotCopyCommands(test *testing.T) {
	local := func(name, address string) Rule { return Rule{Name: name, Address: address, HTTP: true} }
	snapshot := Snapshot{
		Rules: []Rule{
			{Name: "remote", Address: "10.0.0.1:1080", HTTP: true, Remote: true},
			local("first", "127.0.0.1:1087"),
			local("second", "[::1]:8080"),
		},
		NoProxy: []string{"localhost", "10.0.0.0/8"},
	}
	settings := config.SystemProxy{
		PAC:          "http://{address}/proxy.pac",
		CopyCommands: []config.CopyCommand{{Name: "all", Command: "{address} {host} {port} {no_proxy} {pac}"}},
	}
	for _, scenario := range []struct {
		name, rule, selected string
		want                 api.CopyCommands
	}{
		{name: "first local rule", want: api.CopyCommands{Rule: "first", Address: "127.0.0.1:1087", Commands: []config.CopyCommand{
			{Name: "all", Command: "127.0.0.1:1087 127.0.0.1 1087 localhost,10.0.0.0/8 http://127.0.0.1:1087/proxy.pac"},
		}}},
		{name: "system proxy rule", selected: "second", want: api.CopyCommands{Rule: "second", Address: "[::1]:8080", Commands: []config.CopyCommand{
			{Name: "all", Command: "[::1]:8080 ::1 8080 localhost,10.0.0.0/8 http://[::1]:8080/proxy.pac"},
		}}},
		{name: "named rule", rule: "second", selected: "first", want: api.CopyCommands{Rule: "second", Address: "[::1]:8080", Commands: []config.CopyCommand{
			{Name: "all", Command: "[::1]:8080 ::1 8080 localhost,10.0.0.0/8 http://[::1]:8080/proxy.pac"},
		}}},
		{name: "not a local rule", rule: "remote", want: api.CopyCommands{Commands: []config.CopyCommand{}}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			snapshot := snapshot
			snapshot.SystemProxyRule = scenario.selected
			if got := snapshot.copyCommands(settings, scenario.rule); !reflect.DeepEqual(got, scenario.want) {
				test.Fatalf("copyCommands = %+v, want %+v", got, scenario.want)
			}
		})
	}
	got := Snapshot{Rules: []Rule{local("only", "127.0.0.1:1")}}.copyCommands(config.SystemProxy{}, "")
	if len(got.Commands) != len(config.DefaultCopyCommands) || got.Commands[0].Name != config.DefaultCopyCommands[0].Name {
		test.Fatalf("default commands = %+v", got.Commands)
	}
}
