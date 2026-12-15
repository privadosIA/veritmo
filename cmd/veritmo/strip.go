package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"veritmo/internal/platform/runner"
	"veritmo/internal/project/recipe"
)

// runStrip implements `veritmo strip <file>...`: it takes out of the files what says how they were made (the recipe Veritmo writes and the
// generation text of other tools), in place, so they can be shared. With --all every text of the file goes (title, author, description too). A file that is
// not a PNG, WebP, video, song or GLB is refused. It returns the process exit code.
func runStrip(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("strip", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var all bool
	fs.BoolVar(&all, "all", false, "Take out every text of the file too, not only what says how it was made")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: veritmo strip [--all] <file>...\n\nTakes the recipe out of the files, in place.\n\nFlags:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(stderr, "fatal: strip needs at least one file")
		fs.Usage()
		return 2
	}
	code := 0
	r := runner.NewExecRunner()
	for _, file := range fs.Args() {
		err := recipe.StripFile(context.Background(), r, file, all)
		if err != nil {
			if _, serr := os.Stat(file); serr != nil {
				err = serr
			}
			fmt.Fprintf(stderr, "%s: %v\n", file, err)
			code = 1
			continue
		}
		fmt.Fprintf(stdout, "%s: stripped\n", file)
	}
	return code
}
