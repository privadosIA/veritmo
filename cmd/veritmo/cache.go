package main

// cache.go: `veritmo cache clean`, the way the cache of the projects is emptied. The cache lives in cache/ of each project and no run deletes it (a render
// that changes one scene must find the others made); this gives the space back, for one project or for all, all of it or only what the project's current
// definition no longer uses. It never touches out/, sources/ or the definition.

import (
	"flag"
	"fmt"
	"io"

	"veritmo/internal/project/config"
	"veritmo/internal/project/pipeline"
)

const cacheUsage = `Usage:
  veritmo cache clean --project <id> [--unused] [--dry-run]
  veritmo cache clean --all [--unused] [--dry-run]

Empties the cache of a project (cache/ and tmp/ of its folder): every file, or with --unused only the artifacts of scenes the project's current
definition no longer has (what it still uses stays). Never out/, sources/ or the definition. Without --project or --all nothing is done.
The server answers the same with POST /api/projects/{id}/cache/clean and POST /api/cache/clean, which also leave alone a project with a run in progress.

Flags: --project, --all, --unused, --dry-run, --force, --projects-dir, --db`

func runCache(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "clean" {
		fmt.Fprintln(stderr, cacheUsage)
		return 2
	}
	fs := flag.NewFlagSet("cache clean", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var p projectArgs
	fs.StringVar(&p.ID, "project", "", "Clean the cache of this project")
	fs.StringVar(&p.ProjectsDir, "projects-dir", "projects", "Folder whose subfolders are the directories of the projects")
	fs.StringVar(&p.DBPath, "db", defaultDB, "SQLite file of the database (used when no other database is saved in Settings)")
	all := fs.Bool("all", false, "Clean the cache of every project")
	unused := fs.Bool("unused", false, "Remove only what the current scenes.yaml of the project no longer uses")
	dry := fs.Bool("dry-run", false, "Only say what would be removed")
	force := fs.Bool("force", false, "Clean even if a server seems to be running (a run in progress would lose its files; the API skips those projects)")
	fs.Usage = func() { fmt.Fprintln(stderr, cacheUsage); fs.PrintDefaults() }
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	switch {
	case p.ID != "" && *all:
		fmt.Fprintln(stderr, "fatal: give --project or --all, not both")
		return 2
	case p.ID == "" && !*all:
		fmt.Fprintln(stderr, "fatal: give --project <id> or --all: a cache is never emptied without saying which")
		return 2
	case fs.NArg() != 0:
		fmt.Fprintf(stderr, "fatal: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if !*dry && !*force {
		if pid := runningServer(); pid != 0 {
			fmt.Fprintf(stderr, "fatal: the server seems to be running (pid %d) and a run in progress would lose its files: use POST /api/cache/clean (it leaves alone the projects with a run), stop the server (./serve.sh --stop), or use --force\n", pid)
			return 1
		}
	}
	access, st, err := openProjectStore(p.DBPath, p.ProjectsDir)
	if err != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 1
	}
	defer func() { _ = st.Close() }()
	ids := []string{p.ID}
	if *all {
		if ids, err = access.IDs(); err != nil {
			fmt.Fprintf(stderr, "fatal: %v\n", err)
			return 1
		}
	} else if !access.Exists(p.ID) {
		fmt.Fprintf(stderr, "fatal: the project %q is not in the database\n", p.ID)
		return 1
	}
	var files int
	var freed int64
	for _, id := range ids {
		used := map[string]bool{}
		if def, err := access.Definition(id); err == nil {
			if cfg, err := config.LoadBytes(def); err == nil {
				used = pipeline.SceneIDs(cfg.Scenes)
			}
		}
		dir := access.Dir(id)
		var res pipeline.CacheClean
		if *dry {
			res = pipeline.CountCache(dir, used, *unused)
		} else {
			res = pipeline.CleanCache(dir, used, *unused)
			if res.Files > 0 {
				if err := access.Remeasure(id); err != nil {
					fmt.Fprintf(stderr, "warning: the size of %s could not be kept: %v\n", id, err)
				}
			}
		}
		if res.Files > 0 || p.ID != "" {
			fmt.Fprintf(stdout, "%s: %s\n", id, describeClean(res, *dry))
		}
		files += res.Files
		freed += res.FreedBytes
	}
	if *all {
		fmt.Fprintf(stdout, "%d project(s): %s\n", len(ids), describeClean(pipeline.CacheClean{Files: files, FreedBytes: freed}, *dry))
	}
	return 0
}

func describeClean(r pipeline.CacheClean, dry bool) string {
	verb := "removed"
	if dry {
		verb = "would remove"
	}
	return fmt.Sprintf("%s %d file(s), %.1f MB", verb, r.Files, float64(r.FreedBytes)/1e6)
}
