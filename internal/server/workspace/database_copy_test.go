package workspace

import (
	"path/filepath"
	"testing"
	"time"

	"veritmo/internal/platform/settings"
	"veritmo/internal/platform/store"
)

// Copying the history again adds nothing, also in the tables whose rows have only a number of their own; what was written since the last copy is added.
func TestCopyingTheHistoryAgainAddsNothing(t *testing.T) {
	open := func(name string) *store.Store {
		reg := store.NewRegistry()
		RegisterStore(reg)
		st, err := store.Open(filepath.Join(t.TempDir(), name), settings.Database{}, reg)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Migrate(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.Close() })
		return st
	}
	src, dst := open("src.db"), open("dst.db")
	at := time.Date(2026, 10, 5, 12, 0, 0, 123456789, time.UTC)
	add := func(rows ...any) {
		for _, r := range rows {
			if err := src.DB.Create(r).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	add(&Run{ID: "a", State: StateSucceeded, CreatedAt: at})
	add(&RunSample{RunID: "a", TS: at, GPU: 0, VRAMUsedMB: 1}, &RunSample{RunID: "a", TS: at, GPU: 1, VRAMUsedMB: 2})
	add(&CalibrationSample{RunID: "a", Server: "estudio", GPU: "RTX", Kind: "render", Expected: 1, Actual: 2, Ratio: 2, At: at})

	copyNow := func(samples, calibration int) {
		t.Helper()
		out, err := copyStores(src, dst, "estudio")
		if err != nil {
			t.Fatal(err)
		}
		if out.Copied["run_samples"] != samples || out.Copied["calibration_samples"] != calibration {
			t.Errorf("copied %d samples and %d calibration rows, want %d and %d (%+v)",
				out.Copied["run_samples"], out.Copied["calibration_samples"], samples, calibration, out)
		}
	}
	count := func(model any) int64 {
		var n int64
		if err := dst.DB.Model(model).Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		return n
	}
	copyNow(2, 1)
	copyNow(0, 0)
	if s, c := count(&RunSample{}), count(&CalibrationSample{}); s != 2 || c != 1 {
		t.Errorf("after two copies: %d samples and %d calibration rows, want 2 and 1", s, c)
	}
	add(&RunSample{RunID: "a", TS: at.Add(time.Second), GPU: 0, VRAMUsedMB: 3})
	copyNow(1, 0)
	if s := count(&RunSample{}); s != 3 {
		t.Errorf("a reading taken since the last copy is added: %d, want 3", s)
	}
}
