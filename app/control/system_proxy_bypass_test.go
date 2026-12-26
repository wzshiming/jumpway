package control

import (
	"reflect"
	"strconv"
	"testing"
)

func TestSystemBypass(test *testing.T) {
	noProxy := []string{"127.0.0.0/8", "::1", "localhost", "*.local", ".corp.example", "10.0.0.0/8", "172.16.0.0/12",
		"192.168.0.0/16", "169.254.0.0/16", "192.168.1.0/24", "10.1.2.3/32", "fe80::/10", "fc00::/7", "*"}
	list, skipped := systemBypass(noProxy, "linux")
	if !reflect.DeepEqual(list, noProxy) || skipped != nil {
		test.Fatalf("linux = %q, skipped %q; want the list as it is", list, skipped)
	}
	list, skipped = systemBypass(noProxy, "windows")
	want := []string{"127.*", "::1", "localhost", "*.localhost", "*.local", "*.corp.example", "10.*"}
	for octet := 16; octet <= 31; octet++ {
		want = append(want, "172."+strconv.Itoa(octet)+".*")
	}
	want = append(want, "192.168.*", "169.254.*", "192.168.1.*", "10.1.2.3", "*", "<local>")
	if !reflect.DeepEqual(list, want) {
		test.Fatalf("windows = %q, want %q", list, want)
	}
	if want := []string{"fe80::/10", "fc00::/7"}; !reflect.DeepEqual(skipped, want) {
		test.Fatalf("windows skipped %q, want %q", skipped, want)
	}
	// A network that would take more than 16 wildcards, or covers less than an octet, is left out.
	if list, skipped := systemBypass([]string{"100.64.0.0/10", "0.0.0.0/0", "10.0.0.0/7"}, "windows"); !reflect.DeepEqual(list, []string{"<local>"}) || len(skipped) != 3 {
		test.Fatalf("wide windows networks = %q, skipped %q", list, skipped)
	}
	if list, _ := systemBypass(nil, "windows"); !reflect.DeepEqual(list, []string{"<local>"}) {
		test.Fatalf("empty windows list = %q", list)
	}
}
