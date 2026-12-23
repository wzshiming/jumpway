package plugin

import (
	"reflect"
	"slices"
	"testing"
)

func TestTailscaleIsOffByDefault(t *testing.T) {
	got, ok := Lookup("tailscale")
	if !ok || !reflect.DeepEqual(got, Tailscale) {
		t.Fatalf("Lookup(tailscale) = %+v, %v, want the plugin Tailscale", got, ok)
	}
	if names := Names(); !slices.Equal(names, []string{"tailscale"}) {
		t.Fatalf("Names() = %v, want [tailscale]", names)
	}
	for _, scenario := range []struct {
		name     string
		switches map[string]bool
		want     []string
	}{
		{name: "no switches"},
		{name: "on", switches: map[string]bool{"tailscale": true}, want: []string{"tailscale"}},
		{name: "off", switches: map[string]bool{"tailscale": false}},
		{name: "unknown names are skipped", switches: map[string]bool{"zerotier": true}},
	} {
		var names []string
		for _, p := range Enabled(scenario.switches) {
			names = append(names, p.Name)
		}
		if !slices.Equal(names, scenario.want) {
			t.Errorf("%s: Enabled = %v, want %v", scenario.name, names, scenario.want)
		}
	}
}

func TestTailscale(t *testing.T) {
	plugins := Enabled(map[string]bool{"tailscale": true})
	if got := TUNRules(plugins); !slices.Equal(got, []string{"pass->@tailscale"}) {
		t.Errorf("TUNRules = %v", got)
	}
	if got := TPROXYRules(plugins); len(got) != 0 {
		t.Errorf("TPROXYRules = %v", got)
	}
	if got := Sets(nil, plugins); !reflect.DeepEqual(got, map[string][]string{"tailscale": {"100.64.0.0/10", "fd7a:115c:a1e0::/48"}}) {
		t.Errorf("Sets = %v", got)
	}
}

func TestCheck(t *testing.T) {
	if err := Check(map[string]bool{"tailscale": false}); err != nil {
		t.Fatal(err)
	}
	err := Check(map[string]bool{"tailscale": true, "b": true, "a": false})
	if want := `"a" is unknown, the known ones are [tailscale]`; err == nil || err.Error() != want {
		t.Fatalf("Check = %v, want %s", err, want)
	}
}

func TestSets(t *testing.T) {
	a := Plugin{Name: "a", Sets: map[string][]string{"x": {"10.0.0.0/8"}, "y": {"10.1.0.0/16"}}}
	b := Plugin{Name: "b", Sets: map[string][]string{"y": {"10.2.0.0/16"}, "z": {"10.3.0.0/16"}}}
	own := map[string][]string{"x": {"192.0.2.0/24"}}
	got := Sets(own, []Plugin{a, b})
	want := map[string][]string{"x": {"192.0.2.0/24"}, "y": {"10.1.0.0/16"}, "z": {"10.3.0.0/16"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Sets = %v, want %v: own sets first, then the first plugin's", got, want)
	}
	if len(own) != 1 {
		t.Fatalf("Sets changed own to %v", own)
	}
	got["y"][0] = "changed"
	if a.Sets["y"][0] != "10.1.0.0/16" {
		t.Fatal("Sets shares the networks of a plugin")
	}
	if got := Sets(nil, nil); got != nil {
		t.Fatalf("Sets(nil, nil) = %v, want nil", got)
	}
}
