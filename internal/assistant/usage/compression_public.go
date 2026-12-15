//go:build !private

package usage

// compression_public.go: the public build has no compressor, so it keeps no compression, has no table for them and its report has no block about them
// (the private twin is compression_private.go).

import (
	"gorm.io/gorm"

	"veritmo/internal/assistant/llm"
	"veritmo/internal/platform/store"
)

func registerCompression(*store.Registry) {}

func (s *Store) keepCompressions(*gorm.DB, llm.Call, []llm.Compression, *Row) error { return nil }

func (s *Store) forgetCompressions(string) error { return nil }

func (s *Store) fillCompression(*Report, Filter) error { return nil }

// RecordCompression keeps nothing (llm.Recorder): nothing is compressed in this build.
func (s *Store) RecordCompression(llm.Compression) {}
