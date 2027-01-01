package main

// import_install.go: `veritmo import <file> --install [--yes]` (change embed-generation-recipe, design D3b): prints the plan of what the file needs and is missing,
// asks, and downloads it into the models folder checking every file's SHA-256. A licence is accepted only by the person typing its id (never by --yes), and
// an address outside the catalog only after its host and file were shown and agreed to.

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"veritmo/internal/platform/edition"
	"veritmo/internal/platform/licence"
	"veritmo/internal/platform/settings"
	"veritmo/internal/project/installplan"
	"veritmo/internal/project/recipeimport"
	"veritmo/internal/server"
	"veritmo/internal/server/workspace"
)

// planFor is the install plan of a file's plan on this machine, with the models folder it is given.
func planFor(plan *recipeimport.Plan, modelsDir string) installplan.Plan {
	env := installplan.Env{
		Entries: workspace.EntriesOf(server.Catalog()),
		Installed: func(name string) bool {
			fi, err := os.Stat(filepath.Join(modelsDir, filepath.FromSlash(name)))
			return err == nil && fi.Mode().IsRegular()
		},
		AllowedHosts:     settings.ImportHosts(),
		CivitaiDownloads: edition.CivitaiEnabled(),
		LicenceAccepted:  settings.LicenceAccepted,
		LicenceTerms:     func(id string) (licence.Terms, bool) { return workspace.LicenceTermsOf(server.Catalog(), id) },
		Tokens:           map[string]bool{"huggingface": server.DownloadKey("huggingface") != "", "civitai": server.DownloadKey("civitai") != ""},
	}
	return installplan.Resolve(recipeimport.NeedsOf(plan), env)
}

func human(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d B", n)
}

func describeInstall(w io.Writer, p installplan.Plan) {
	if len(p.Install) == 0 && len(p.Unresolved) == 0 {
		fmt.Fprintln(w, "install: nothing to install, everything the file needs is here")
		return
	}
	for _, it := range p.Install {
		line := fmt.Sprintf("  %s %-40s %8s", it.Action, it.Name, human(it.Size))
		if it.Outside {
			line += " from " + it.Host
		}
		if it.Licence != "" {
			line += " (licence " + it.Licence + ")"
		}
		if it.Token != "" {
			line += " (needs a " + it.Token + " key)"
		}
		if it.Unverified {
			line += " (cannot be verified: no hash)"
		}
		fmt.Fprintln(w, line)
	}
	fmt.Fprintf(w, "install: %s in all", human(p.DiskBytes))
	if p.FreeBytes > 0 {
		fmt.Fprintf(w, ", %s free", human(p.FreeBytes))
	}
	fmt.Fprintln(w)
	for _, u := range p.Unresolved {
		fmt.Fprintf(w, "  cannot install %s: %s\n", u.File, u.Reason)
	}
	for _, n := range p.Notes {
		fmt.Fprintf(w, "  note: %s\n", n)
	}
}

// installPlan asks and downloads. yes answers the questions that need no licence and no address outside the catalog; those are always asked.
func installPlan(ctx context.Context, p installplan.Plan, modelsDir string, yes bool, in io.Reader, stdout, stderr io.Writer) int {
	if len(p.Install) == 0 {
		return 0
	}
	if !p.Fits {
		fmt.Fprintln(stderr, "fatal: the plan does not fit in the free space of the models folder")
		return 1
	}
	rd := bufio.NewReader(in)
	ask := func(q string) string {
		fmt.Fprint(stdout, q)
		line, _ := rd.ReadString('\n')
		return strings.TrimSpace(line)
	}
	if !yes && !strings.EqualFold(ask("Install this? [y/N] "), "y") {
		fmt.Fprintln(stdout, "nothing installed")
		return 0
	}
	var accepted, confirmed []string
	for _, l := range p.Licences {
		fmt.Fprintf(stdout, "The licence %s (%s) covers %s.\n", l.ID, l.Terms.Name, strings.Join(l.Items, ", "))
		for _, line := range []string{l.Terms.Summary, l.Terms.Territory, l.Terms.URL} {
			if line != "" {
				fmt.Fprintf(stdout, "  %s\n", line)
			}
		}
		if ask(fmt.Sprintf("Type %q to accept it, anything else to skip it: ", l.ID)) == l.ID {
			accepted = append(accepted, l.ID)
		}
	}
	for _, it := range p.Install {
		if it.Outside {
			f := it.Files[0]
			if strings.EqualFold(ask(fmt.Sprintf("Download %s from %s (%s)? [y/N] ", f.Name, it.Host, f.URL)), "y") {
				confirmed = append(confirmed, f.URL)
			}
		}
	}
	tokens := map[string]bool{"huggingface": server.DownloadKey("huggingface") != "", "civitai": server.DownloadKey("civitai") != ""}
	run, skipped := p.Runnable(accepted, confirmed, tokens)
	client := &http.Client{Timeout: 6 * time.Hour}
	for _, it := range run {
		if it.Kind != installplan.KindModel {
			skipped = append(skipped, installplan.Skipped{Item: it.Name, Reason: "a program is installed with `veritmo setup`"})
			continue
		}
		for _, f := range it.Files {
			fmt.Fprintf(stdout, "downloading %s (%s)...\n", f.Name, human(f.Size))
			if f.Convert != "" {
				skipped = append(skipped, installplan.Skipped{Item: f.Name, Reason: "it has to be converted after the download: install it from the server (the models page)"})
				continue
			}
			if f.URL == "" {
				skipped = append(skipped, installplan.Skipped{Item: f.Name, Reason: "the catalog gives no address for it"})
				continue
			}
			token := ""
			if it.Token != "" {
				token = server.DownloadKey(it.Token)
			}
			if err := installplan.Fetch(ctx, client, f, it.Outside, settings.ImportHosts(), filepath.Join(modelsDir, filepath.FromSlash(f.Name)), token, 0); err != nil {
				fmt.Fprintf(stderr, "fatal: %s: %v\n", f.Name, err)
				return 1
			}
		}
		fmt.Fprintf(stdout, "installed %s\n", it.Name)
	}
	for _, s := range skipped {
		fmt.Fprintf(stdout, "skipped %s: %s\n", s.Item, s.Reason)
	}
	return 0
}
