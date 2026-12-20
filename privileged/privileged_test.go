package privileged

import (
	"slices"
	"testing"
)

func TestServiceConfigRunsTheBrokerForUser(t *testing.T) {
	c := serviceConfig("/opt/jumpway", "1000")
	if c.Name != serviceName || c.Executable != "/opt/jumpway" {
		t.Errorf("config = %q %q, want %q /opt/jumpway", c.Name, c.Executable, serviceName)
	}
	if want := []string{Command, "run", "-user", "1000"}; !slices.Equal(c.Arguments, want) {
		t.Errorf("arguments = %q, want %q", c.Arguments, want)
	}
	if c.Option["UserService"] != false {
		t.Error("the service must be a system service, with administrator privileges")
	}
}

func TestMainRejectsUnknownCommands(t *testing.T) {
	for _, args := range [][]string{nil, {"bogus"}, {"run", "-bogus"}} {
		if code := Main(args); code != 2 {
			t.Errorf("Main(%q) = %d, want 2", args, code)
		}
	}
}

func TestRunWithoutUserFails(t *testing.T) {
	if code := Main([]string{"run"}); code != 1 {
		t.Errorf("Main(run) = %d, want 1", code)
	}
}

func TestHelperCommandsAreTheCaptureHelpers(t *testing.T) {
	if !slices.Contains(helperCommands, "tun-helper") || !slices.Contains(helperCommands, "tproxy-elevated") || len(helperCommands) != 2 {
		t.Errorf("helperCommands = %q, want tun-helper and tproxy-elevated alone", helperCommands)
	}
}
