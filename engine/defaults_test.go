package engine

import (
	"cmp"
	"reflect"
	"slices"
	"testing"

	"github.com/wzshiming/jumpway/config"
	"github.com/wzshiming/tproxy"
	"github.com/wzshiming/tun"
)

func TestDefaultsAreWhatTheEntriesApply(test *testing.T) {
	device := tun.DefaultConfig()
	for _, goos := range []string{"linux", "windows", "darwin"} {
		got := defaults(goos, "", config.IP{}, nil)
		if got.UDP != (config.UDP{Idle: 60}) {
			test.Errorf("%s: udp defaults = %+v, want only the idle", goos, got.UDP)
		}
		if want := (config.FakeIP{Ranges: config.DefaultFakeIPRanges, Filter: config.DefaultFakeIPFilter}); !reflect.DeepEqual(got.FakeIP, want) {
			test.Errorf("%s: fake IP defaults = %+v, want %+v", goos, got.FakeIP, want)
		}
		if got.IP != (config.IP{}) {
			test.Errorf("%s: ip defaults = %+v, want both families", goos, got.IP)
		}
		if got.TPROXY.Backend != tproxy.DefaultBackend || !slices.Equal(got.TPROXY.Rules, config.TPROXYDefaultRules("", config.IP{}, nil)) || got.TPROXY.Sets != nil {
			test.Errorf("%s: tproxy defaults = %+v, want the platform's backend and the default rules", goos, got.TPROXY)
		}
		wantName := tunName()
		if goos == "darwin" {
			wantName = ""
		}
		var addresses []string
		for _, address := range device.Addresses {
			addresses = append(addresses, address.String())
		}
		want := config.TUN{Name: wantName, Addresses: addresses, MTU: 9000, Rules: config.TUNDefaultRules("", nil), Stack: config.TUNStackGVisor}
		if !reflect.DeepEqual(got.TUN, want) {
			test.Errorf("%s: tun defaults = %+v, want %+v", goos, got.TUN, want)
		}
		// The defaults of auto leave the UDP but the DNS to the TUN.
		if got := defaults(goos, config.CaptureAuto, config.IP{}, nil).TPROXY.Rules; !slices.Equal(got, config.TPROXYDefaultRules(config.CaptureAuto, config.IP{}, nil)) {
			test.Errorf("%s: tproxy defaults of auto = %v", goos, got)
		}
		// The defaults, stored, open the same device as none.
		stored := got.TUN
		stored.Name = cmp.Or(stored.Name, tunName())
		if !reflect.DeepEqual(tunConfig(nil, stored), tunConfig(nil, config.TUN{})) {
			test.Errorf("%s: the stored defaults open %+v, want the default device", goos, tunConfig(nil, stored))
		}
	}
}

// TestDefaultTUNAddressesAreTheDevices checks that the config, which keeps the fake addresses out of the TUN's subnets,
// knows the addresses of a TUN of no addresses.
func TestDefaultTUNAddressesAreTheDevices(test *testing.T) {
	var addresses []string
	for _, address := range tun.DefaultConfig().Addresses {
		addresses = append(addresses, address.String())
	}
	if !slices.Equal(addresses, config.DefaultTUNAddresses) {
		test.Errorf("config.DefaultTUNAddresses = %v, want the device's %v", config.DefaultTUNAddresses, addresses)
	}
}
