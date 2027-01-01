package generation

import "testing"

// a 24 GB computer reports about 23.4 GB: what asks for 24 still fits it (the status of a model on this machine reads the memory the same way).
func TestMachineOf_TheMemoryIsTheOneSoldNotWhatTheSystemLeaves(t *testing.T) {
	for _, tc := range []struct {
		bytes int64
		gb    int
	}{{23962 << 20, 24}, {24 << 30, 24}, {15974 << 20, 16}, {20 << 30, 20}, {0, 0}} {
		if got := MachineOf(nil, tc.bytes).RAMGB; got != tc.gb {
			t.Errorf("%d bytes: %d GB, want %d", tc.bytes, got, tc.gb)
		}
	}
}
