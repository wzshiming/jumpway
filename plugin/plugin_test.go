package plugin

import (
	"net"
	"reflect"
	"slices"
	"testing"
)

func TestTailscaleIsRegisteredAndOffByDefault(t *testing.T) {
	got, ok := Lookup("tailscale")
	// Funcs are not comparable: the plugin is told by its name, rules and sets.
	if !ok || got.Name != Tailscale.Name || !reflect.DeepEqual(got.TUNRules, Tailscale.TUNRules) || !reflect.DeepEqual(got.Sets, Tailscale.Sets) || got.Tunnel == nil {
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
	if !slices.Equal(Tunnels(plugins), []string{"tailscale"}) || Tunnels(nil) != nil {
		t.Errorf("Tunnels = %v, want [tailscale]", Tunnels(plugins))
	}
	keepalive := make([]byte, 32)
	keepalive[0] = 4
	if tunnel := Tunnel(plugins); tunnel == nil || !tunnel(keepalive, nil) || tunnel([]byte("plain"), nil) {
		t.Error("Tunnel does not tell the datagrams of the plugin tailscale")
	}
	if Tunnel(nil) != nil || Tunnel([]Plugin{{Name: "a"}}) != nil {
		t.Error("Tunnel of plugins without one is not nil")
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

func TestRegister(t *testing.T) {
	for _, p := range []Plugin{{}, Tailscale} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Register(%+v) did not panic", p)
				}
			}()
			Register(p)
		}()
	}
}

func TestTunnelOfSeveralPlugins(t *testing.T) {
	is := func(want string) func([]byte, net.Addr) bool {
		return func(b []byte, _ net.Addr) bool { return string(b) == want }
	}
	tunnel := Tunnel([]Plugin{{Name: "a", Tunnel: is("a")}, {Name: "b"}, {Name: "c", Tunnel: is("c")}})
	for b, want := range map[string]bool{"a": true, "b": false, "c": true} {
		if got := tunnel([]byte(b), nil); got != want {
			t.Errorf("Tunnel(%q) = %v, want %v", b, got, want)
		}
	}
}

func TestIsTailscaleDatagram(t *testing.T) {
	wireGuard := func(kind byte, size int) []byte {
		b := make([]byte, size)
		b[0] = kind
		for i := 4; i < size; i++ {
			b[i] = 0xa5
		}
		return b
	}
	for _, scenario := range []struct {
		name string
		b    []byte
		want bool
	}{
		{"handshake initiation", wireGuard(1, 148), true},
		{"handshake response", wireGuard(2, 92), true},
		{"cookie reply", wireGuard(3, 64), true},
		{"keepalive", wireGuard(4, 32), true},
		{"transport data", wireGuard(4, 16+1280+16), true},
		{"disco", append([]byte("TS\xf0\x9f\x92\xac"), make([]byte, 40)...), true},
		{"initiation of another length", wireGuard(1, 149), false},
		{"transport data not padded", wireGuard(4, 33), false},
		{"type 5", wireGuard(5, 32), false},
		{"reserved bytes set", append([]byte{4, 0, 1, 0}, make([]byte, 28)...), false},
		{"QUIC initial", append([]byte{0xc0, 0, 0, 0, 1}, make([]byte, 1195)...), false},
		{"STUN binding request", append([]byte{0, 1, 0, 0, 0x21, 0x12, 0xa4, 0x42}, make([]byte, 12)...), false},
		{"empty", nil, false},
	} {
		if got := IsTailscaleDatagram(scenario.b, &net.UDPAddr{}); got != scenario.want {
			t.Errorf("%s: IsTailscaleDatagram = %v, want %v", scenario.name, got, scenario.want)
		}
		if got := IsWireGuardMessage(scenario.b); got != (scenario.want && scenario.name != "disco") {
			t.Errorf("%s: IsWireGuardMessage = %v", scenario.name, got)
		}
	}
}
