package privileged

import "testing"

func TestDispatchLeavesOtherCommandsAlone(t *testing.T) {
	for _, args := range [][]string{nil, {"start"}, {"install"}} {
		if _, ok := Dispatch(args, nil); ok {
			t.Errorf("Dispatch(%q) ran it", args)
		}
	}
}
