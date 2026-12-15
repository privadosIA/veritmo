//go:build !private

package compress

import (
	"context"

	"veritmo/internal/assistant/llm"
)

// none is the compressor of the public build: it holds no text, makes no request and answers at once.
type none struct{}

func (none) Prepare(_ context.Context, req llm.Request) llm.Request { return req }

func (none) CompressHTML(_ context.Context, text, _ string) string { return text }

func def() Compressor { return none{} }

// install does nothing in the public build: no preparer is set, so no request is touched.
func install(Compressor) {}
