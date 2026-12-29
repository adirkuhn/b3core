package mt5

import (
	"slices"
	"testing"
)

// The bridge runs isolated, so that a file planted next to it or a PYTHON
// variable cannot load code into the process that sends orders.
func TestBridgeArgsIsolatePython(t *testing.T) {
	if got := bridgeArgs("bridge/mt5bridge.py", false, ""); !slices.Equal(got, []string{"-I", "bridge/mt5bridge.py"}) {
		t.Errorf("args = %v", got)
	}
	if got := bridgeArgs("b.py", true, ""); !slices.Equal(got, []string{"-I", "b.py", "--live"}) {
		t.Errorf("live args = %v", got)
	}
	terminal := `C:\Program Files\MetaTrader 5\terminal64.exe`
	if got := bridgeArgs("b.py", false, terminal); !slices.Equal(got, []string{"-I", "b.py", "--terminal", terminal}) {
		t.Errorf("terminal args = %v", got)
	}
}
