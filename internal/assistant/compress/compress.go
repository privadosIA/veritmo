// Package compress is the seam between the program and the optional compression of long prompts and pages. The callers (the assistant's language-model
// calls, the motion writers) ask for compression through the Compressor that the build provides and never check the edition: the public build provides
// one that does nothing, the private build one that talks to a compression service.
package compress

import (
	"context"

	"veritmo/internal/assistant/llm"
)

// Compressor shrinks the text that goes to a language model. It never makes a call fail: when it cannot help, the text goes as it was.
type Compressor interface {
	// Prepare is the llm.Preparer: it rewrites the user message of a request just before it is sent.
	llm.Preparer
	// CompressHTML shrinks a page or a style sheet that is only read as context (kind "html" or "css"); it returns the text unchanged when it cannot help.
	CompressHTML(ctx context.Context, text, kind string) string
}

// Default is the compressor of this build. It is the same value on every call.
func Default() Compressor { return def() }

// Install makes every language-model call go through the compressor of the build. It is called once at start-up.
func Install() Compressor {
	c := Default()
	install(c)
	return c
}
