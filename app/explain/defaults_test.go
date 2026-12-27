package explain

import (
	"reflect"
	"runtime"
	"slices"
	"testing"

	"github.com/wzshiming/bored"
	boredconfig "github.com/wzshiming/bored/config"
	"github.com/wzshiming/jumpway/app/translate"
	"github.com/wzshiming/jumpway/settings/config"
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
		if want := (config.FakeIP{Ranges: boredconfig.Default().DNS.FakeIP.Ranges, Filter: boredconfig.Default().DNS.FakeIP.Filter}); !reflect.DeepEqual(got.FakeIP, want) {
			test.Errorf("%s: fake IP defaults = %+v, want %+v", goos, got.FakeIP, want)
		}
		if got.IP != (config.IP{}) {
			test.Errorf("%s: ip defaults = %+v, want both families", goos, got.IP)
		}
		if got.TPROXY.Backend != tproxy.DefaultBackend || !slices.Equal(got.TPROXY.Rules, config.TPROXYDefaultRules("", config.IP{}, nil)) || got.TPROXY.Sets != nil {
			test.Errorf("%s: tproxy defaults = %+v, want the platform's backend and the default rules", goos, got.TPROXY)
		}
		wantName := translate.TUNName(goos)
		if goos == "darwin" {
			wantName = ""
		}
		var addresses []string
		for _, address := range device.Addresses {
			addresses = append(addresses, address.String())
		}
		want := config.TUN{Name: wantName, Addresses: addresses, MTU: 9000, Rules: config.TUNDefaultRules("", nil), Stack: "system"}
		if !reflect.DeepEqual(got.TUN, want) {
			test.Errorf("%s: tun defaults = %+v, want %+v", goos, got.TUN, want)
		}
		// The defaults of auto leave the UDP but the DNS to the TUN.
		if got := defaults(goos, config.CaptureAuto, config.IP{}, nil).TPROXY.Rules; !slices.Equal(got, config.TPROXYDefaultRules(config.CaptureAuto, config.IP{}, nil)) {
			test.Errorf("%s: tproxy defaults of auto = %v", goos, got)
		}
		// The defaults, stored, open the same device as none.
		stored := boredconfig.TUN{Name: translate.TUNName(runtime.GOOS), Addresses: got.TUN.Addresses, MTU: got.TUN.MTU, Rules: got.TUN.Rules, Stack: got.TUN.Stack}
		device := bored.TUNPlanOf(stored, bored.CaptureFacts{}).Device
		if absent := bored.TUNPlanOf(boredconfig.TUN{Name: stored.Name}, bored.CaptureFacts{}).Device; !reflect.DeepEqual(device, absent) {
			test.Errorf("%s: the stored defaults open %+v, want %+v", goos, device, absent)
		}
	}
}
