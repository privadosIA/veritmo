//go:build !private

package usage

import (
	"testing"

	"veritmo/internal/assistant/llm"
)

// extraModels are the tables only the private build has: none.
func extraModels() []any { return nil }

// The public report has no block about compression, and nothing is recorded as one.
func TestThePublicReportHasNoCompressionBlock(t *testing.T) {
	s := newStore(t)
	s.RecordCompression(llm.Compression{Result: llm.CompressionDown})
	rep, err := s.Report(Filter{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Compression != nil {
		t.Errorf("compression = %+v", rep.Compression)
	}
	if s.db.Migrator().HasTable("ctx" + "press_" + "usage") {
		t.Error("the public build created the compression table")
	}
}
