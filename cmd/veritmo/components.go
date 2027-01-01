package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"veritmo/internal/capability"
	"veritmo/internal/components"
	"veritmo/internal/music/hyperframes"
)

const componentsUsage = `Usage: veritmo components <command>

Commands (what the components workflow runs; see docs/COMPONENTS.md):
  assemble --release components-YYYY.MM.N --repo owner/name --fragments <dir> --out <file> [--source <file>] [--base-url http://127.0.0.1:PORT]
        the manifest of a release: the source manifest (the embedded one by default) with the URL, SHA-256 and size of every archive
        that was built, read from the *.fragment.json files under <dir>
  verify-upstream <manifest>
        downloads every pinned program of another project and checks its SHA-256; fails naming the one that changed
  check <manifest> [--source] [--allow-missing-engines a,b]
        the manifest is valid (a release manifest, or with --source a source one) and agrees with the capability table
`

// runComponents implements `veritmo components ...`.
func runComponents(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, componentsUsage)
		return 2
	}
	switch args[0] {
	case "assemble":
		return componentsAssemble(args[1:], stdout, stderr)
	case "verify-upstream":
		return componentsVerify(args[1:], stdout, stderr)
	case "check":
		return componentsCheck(args[1:], stdout, stderr)
	}
	fmt.Fprint(stderr, componentsUsage)
	return 2
}

func readManifest(path string) (components.Manifest, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return components.Manifest{}, err
	}
	return components.Parse(b)
}

func componentsAssemble(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("components assemble", flag.ContinueOnError)
	fs.SetOutput(stderr)
	release := fs.String("release", "", "the tag of the release, components-YYYY.MM.N")
	repo := fs.String("repo", "", "owner/name of the repository whose release holds the archives")
	frags := fs.String("fragments", "", "the folder of the *.fragment.json files of the archives")
	out := fs.String("out", "", "where to write components.json")
	source := fs.String("source", "", "the source manifest (default: the one embedded in this program)")
	base := fs.String("base-url", "", "where the archives are served from instead of the release on GitHub (http://127.0.0.1:PORT, to try a build before it is published; --repo is then not needed)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *release == "" || (*repo == "" && *base == "") || *frags == "" || *out == "" || fs.NArg() > 0 {
		fmt.Fprint(stderr, componentsUsage)
		return 2
	}
	var (
		src components.Manifest
		err error
	)
	if *source != "" {
		src, err = readManifest(*source)
		if err == nil {
			err = components.Validate(src, components.Source)
		}
	} else {
		src, err = components.LoadSource()
	}
	if err != nil {
		fmt.Fprintf(stderr, "components assemble: %v\n", err)
		return 1
	}
	fr, err := components.ReadFragments(*frags)
	if err != nil {
		fmt.Fprintf(stderr, "components assemble: %v\n", err)
		return 1
	}
	var m components.Manifest
	if *base != "" {
		m, err = components.AssembleAt(src, fr, *release, *base)
	} else {
		m, err = components.Assemble(src, fr, *release, *repo)
	}
	if err != nil {
		fmt.Fprintf(stderr, "components assemble: %v\n", err)
		return 1
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
		fmt.Fprintf(stderr, "components assemble: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "components assemble: %s, %d entries -> %s\n", m.Release, len(m.Components), *out)
	return 0
}

func componentsVerify(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprint(stderr, componentsUsage)
		return 2
	}
	m, err := readManifest(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "components verify-upstream: %v\n", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	// the libraries of the HyperFrames blocks are listed in the program (libs.txt), not in the manifest: each is downloaded from where it is pinned
	var libs []components.Pin
	for _, l := range hyperframes.Manifest() {
		libs = append(libs, components.Pin{Key: l.URL, URL: l.Source, SHA256: l.SHA256})
	}
	if err := components.VerifyUpstreamWith(ctx, m, nil, map[string][]components.Pin{components.ListHyperframesLibs: libs}); err != nil {
		fmt.Fprintf(stderr, "components verify-upstream: %v\n", err)
		return 1
	}
	n := 0
	for _, e := range m.Components {
		if e.Origin == components.OriginUpstream {
			n++
		}
	}
	fmt.Fprintf(stdout, "components verify-upstream: %d pinned programs match their SHA-256.\n", n)
	return 0
}

func componentsCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("components check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asSource := fs.Bool("source", false, "the manifest is a source one (archives not built yet), not a release")
	allow := fs.String("allow-missing-engines", "", "engines of the capability table that need no entry yet, comma-separated")
	// the manifest comes first, the flags after it
	var path string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		path, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if path == "" && fs.NArg() == 1 {
		path = fs.Arg(0)
	}
	if path == "" {
		fmt.Fprint(stderr, componentsUsage)
		return 2
	}
	m, err := readManifest(path)
	if err != nil {
		fmt.Fprintf(stderr, "components check: %v\n", err)
		return 1
	}
	mode := components.Release
	if *asSource {
		mode = components.Source
	}
	if err := components.Validate(m, mode); err != nil {
		fmt.Fprintf(stderr, "components check: %v\n", err)
		return 1
	}
	table, err := capability.Load()
	if err != nil {
		fmt.Fprintf(stderr, "components check: %v\n", err)
		return 1
	}
	var skip []string
	if *allow != "" {
		skip = strings.Split(*allow, ",")
	}
	if err := components.CheckAgainstTable(m, table, skip...); err != nil {
		fmt.Fprintf(stderr, "components check: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "components check: %s is valid and agrees with the capability table (%d entries).\n", path, len(m.Components))
	return 0
}
