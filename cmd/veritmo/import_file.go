package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"veritmo/internal/platform/runner"
	"veritmo/internal/platform/settings"
	"veritmo/internal/project/recipeimport"
	"veritmo/internal/server"
)

// isRecipeFile says an argument of `veritmo import` is a picture, a video, a song or a 3D model (to be opened for its recipe), not a dataset.
func isRecipeFile(arg string) bool {
	switch strings.ToLower(filepath.Ext(arg)) {
	case ".png", ".webp", ".mp4", ".mov", ".webm", ".mkv", ".mp3", ".wav", ".flac", ".ogg", ".opus", ".glb":
		return true
	}
	return false
}

// importFileArgs says whether the arguments of `veritmo import` name a file that can carry a recipe.
func importFileArgs(args []string) bool {
	for i, a := range args {
		if strings.HasPrefix(a, "-") {
			continue
		}
		if i > 0 && (args[i-1] == "-o" || args[i-1] == "--mode" || args[i-1] == "-mode") {
			continue
		}
		if isRecipeFile(a) {
			return true
		}
	}
	return false
}

// catalogLookup answers for a model file from the catalog this program embeds and the models folder it is given.
func catalogLookup(modelsDir string) recipeimport.Lookup {
	cat := server.Catalog()
	return func(file string) recipeimport.Info {
		for _, e := range cat {
			for _, f := range e.Files {
				if filepath.Base(f.Name) != file {
					continue
				}
				fi, err := os.Stat(filepath.Join(modelsDir, f.Name))
				return recipeimport.Info{Known: true, CatalogID: e.ID, Name: e.Name, Path: f.Name, Present: err == nil && fi.Mode().IsRegular(),
					Licence: e.LicenceID, Accepted: e.LicenceID == "" || settings.LicenceAccepted(e.LicenceID)}
			}
		}
		return recipeimport.Info{}
	}
}

// runImportFile implements `veritmo import <file.png|file.mp4>`: it opens the recipe a picture or a video carries (Veritmo's, or the graph of ComfyUI), lists
// the models it names with what this machine has of them, and with -o writes what makes it again (a scenes.yaml) or, with --as dataset, its dataset entry.
func runImportFile(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var outPath, as, modelsDir string
	var force, install, yes bool
	fs.StringVar(&outPath, "o", "", "Where to write the result (scenes.yaml, or the dataset with --as dataset); without it the recipe is only described")
	fs.StringVar(&as, "as", "again", "What to write with -o: again (a scenes.yaml that makes it again) or dataset (the entry of a dataset to import)")
	fs.StringVar(&modelsDir, "models-dir", "models", "The folder of the models, to say which of the file's models are installed")
	fs.BoolVar(&force, "force-overwrite", false, "Allow overwriting an existing output file")
	fs.BoolVar(&install, "install", false, "Show what the file needs that is missing here (models, LoRAs, programs) and install it, checking every file's hash")
	fs.BoolVar(&yes, "yes", false, "With --install: do not ask before installing; licences and addresses outside the catalog are always asked")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: veritmo import <file> [-o <out>] [--as again|dataset] [--install [--yes]] [flags]\n\nFlags:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(reorderFlags(args)); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintf(stderr, "fatal: import needs exactly one input file, got %d\n", fs.NArg())
		return 2
	}
	if as != "again" && as != "dataset" {
		fmt.Fprintf(stderr, "fatal: --as must be again or dataset, got %q\n", as)
		return 2
	}
	plan, err := recipeimport.Open(context.Background(), runner.NewExecRunner(), fs.Arg(0), catalogLookup(modelsDir))
	if err != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 1
	}
	describePlan(stdout, plan)
	if install {
		ip := planFor(plan, modelsDir)
		describeInstall(stdout, ip)
		if code := installPlan(context.Background(), ip, modelsDir, yes, os.Stdin, stdout, stderr); code != 0 {
			return code
		}
	}
	if outPath == "" {
		return 0
	}
	content, what := plan.Again, "scenes.yaml"
	if as == "dataset" {
		content, what = plan.Dataset, "dataset"
	}
	if content == "" {
		reason := plan.Refused
		if reason == "" {
			reason = "the file offers no " + what
		}
		fmt.Fprintf(stderr, "fatal: nothing written: %s\n", reason)
		return 1
	}
	if _, err := os.Stat(outPath); err == nil && !force {
		fmt.Fprintf(stderr, "fatal: %s exists; use --force-overwrite\n", outPath)
		return 1
	}
	if err := os.WriteFile(outPath, []byte(content+"\n"), 0o644); err != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote %s (%s)\n", outPath, what)
	return 0
}

// reorderFlags moves the file name after the flags, so that `veritmo import file.png -o x.yaml` reads the flags as well.
func reorderFlags(args []string) []string {
	var flags, rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case strings.HasPrefix(a, "-") && !strings.Contains(a, "=") && a != "--force-overwrite" && a != "-force-overwrite" && a != "--install" && a != "-install" && a != "--yes" && a != "-yes" && i+1 < len(args):
			flags = append(flags, a, args[i+1])
			i++
		case strings.HasPrefix(a, "-"):
			flags = append(flags, a)
		default:
			rest = append(rest, a)
		}
	}
	return append(flags, rest...)
}

func describePlan(w io.Writer, p *recipeimport.Plan) {
	fmt.Fprintf(w, "source: %s, kind: %s\n", p.Source, p.Kind)
	if p.Parameters != "" {
		fmt.Fprintf(w, "parameters: %s\n", strings.ReplaceAll(p.Parameters, "\n", " | "))
	}
	for _, m := range p.Models {
		line := fmt.Sprintf("  model %-48s %-8s", m.File, m.State)
		if m.CatalogID != "" {
			line += " catalog: " + m.CatalogID
		}
		if m.State == recipeimport.StateLicence {
			line += " (accept licence " + m.Licence + ")"
		}
		fmt.Fprintln(w, line)
	}
	for _, in := range p.Inputs {
		fmt.Fprintf(w, "  input %s %s: not in the file\n", in.Role, in.Name)
	}
	for _, r := range p.Report {
		fmt.Fprintf(w, "  note: %s\n", r)
	}
	if p.Refused != "" {
		fmt.Fprintf(w, "refused: %s\n", p.Refused)
	}
}
