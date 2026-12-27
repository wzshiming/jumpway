package api

import (
	"errors"
	"reflect"
	"testing"
)

func TestSnapshot(t *testing.T) {
	snapshot := Snapshot{TPROXYRule: "alpha", Rules: []Rule{
		{Name: "alpha", ListenAddress: "0.0.0.0:0", Address: "0.0.0.0:1097", HTTP: true, Running: true},
		{Name: "beta", ListenAddress: ":1098", HTTP: true, Attempt: 2, Err: errors.New("busy")},
		{Name: "remote", Address: "0.0.0.0:1099", Remote: true, HTTP: true},
		{Name: "database", Address: "127.0.0.1:5432", Target: "10.0.0.5:5432"},
	}}
	for name, want := range map[string]string{"alpha": "127.0.0.1:1097", "beta": ":1098", "remote": "", "database": "", "none": ""} {
		if got := snapshot.LocalProxyAddress(name); got != want {
			t.Errorf("LocalProxyAddress(%q) = %q, want %q", name, got, want)
		}
	}
	want := Status{
		TransparentProxy: Mode{Supported: TUNSupported || TPROXYSupported, Rule: "alpha", Rules: []string{"alpha", "beta"}},
		Rules: []RuleStatus{
			{Name: "alpha", Address: "0.0.0.0:1097", Running: true},
			{Name: "beta", Attempt: 2, Error: "busy"},
			{Name: "remote", Address: "0.0.0.0:1099", Remote: true},
			{Name: "database", Address: "127.0.0.1:5432", Target: "10.0.0.5:5432"},
		},
	}
	if got := snapshot.Status(); !reflect.DeepEqual(got, want) {
		t.Errorf("Status = %+v, want %+v", got, want)
	}
}
