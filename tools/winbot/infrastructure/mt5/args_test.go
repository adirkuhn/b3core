package mt5

import (
	"slices"
	"testing"
)

// The bridge runs isolated, so that a file planted next to it or a PYTHON
// variable cannot load code into the process that sends orders.
func TestBridgeArgsIsolatePython(t *testing.T) {
	if got := bridgeArgs("bridge/mt5bridge.py", false); !slices.Equal(got, []string{"-I", "bridge/mt5bridge.py"}) {
		t.Errorf("args = %v", got)
	}
	if got := bridgeArgs("b.py", true); !slices.Equal(got, []string{"-I", "b.py", "--live"}) {
		t.Errorf("live args = %v", got)
	}
}
