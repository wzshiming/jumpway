package tray

import (
	"reflect"
	"testing"

	"github.com/wzshiming/jumpway/app/api"
	"github.com/wzshiming/jumpway/app/control"
)

func TestCopyAddress(test *testing.T) {
	written := captureClipboard(test)
	app := ttMenuApp(&ttState{Snapshot: control.Snapshot{Rules: []api.Rule{
		{Name: "alpha", Address: "127.0.0.1:1097", HTTP: true},
		{Name: "remote", Address: "example.com:2097", Remote: true},
	}}})
	for _, name := range []string{"alpha", "remote", "missing"} {
		app.copyAddress(name)
	}
	if want := []string{"127.0.0.1:1097", "example.com:2097"}; !reflect.DeepEqual(*written, want) {
		test.Fatalf("clipboard = %q, want %q", *written, want)
	}
}
