package pipeline

// age.go: the files of a run go through the gate of internal/platform/agegate before an engine reads them (openspec change check-age-of-uploads). Names
// are relative to the project's folder, as the engines see them.

import (
	"context"

	"veritmo/internal/platform/agegate"
)

// ageFiles lets the files of the project through, or says which one does not pass.
func ageFiles(ctx context.Context, base string, files ...string) (agegate.Cleared, error) {
	full := make([]string, 0, len(files))
	for _, f := range files {
		if f != "" {
			full = append(full, joinDir(base, f))
		}
	}
	return agegate.Current().Files(ctx, full...)
}

// ageProduced keeps an output as the program's own when everything it was made from is.
func ageProduced(cleared agegate.Cleared, base, output string, inputs ...string) {
	agegate.Current().Produced(cleared, joinDir(base, output), inputs...)
}

// ageSame says that dst is src fitted, joined or cut, with no engine that draws.
func ageSame(base, src, dst string) {
	agegate.Current().Same(joinDir(base, src), joinDir(base, dst))
}

// ageRewritten keeps what is known of a file over a step that changes its bytes and not who is in it (the recipe written in it, its colours).
func ageRewritten(base, file string, rewrite func()) {
	full := joinDir(base, file)
	before, err := agegate.SumFile(full)
	rewrite()
	if err == nil {
		agegate.Current().Inherit(before, full)
	}
}
