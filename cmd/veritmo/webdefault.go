package main

import (
	"os"
	"path/filepath"
)

// bundledWebDir is the front end that travels with a release: web/dashboard-full next to the binary (the only dashboard the release carries,
// built from the commit in web/DASHBOARD_COMMIT; see web/README.md). It returns "" when there is none, as there is none when the server runs
// from a source tree or a package that does not ship it, so the root stays the plain note it always was. exe is the path of the binary.
func bundledWebDir(exe string) string {
	if exe == "" {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real // a link to the binary (a package manager's) still finds the folder of the release
	}
	dir := filepath.Join(filepath.Dir(exe), "web", "dashboard-full")
	if fi, err := os.Stat(filepath.Join(dir, "index.html")); err == nil && fi.Mode().IsRegular() {
		return dir
	}
	return ""
}

// releaseFrontEnd is the front end the server serves when neither --web-dir nor VERITMO_WEB_DIR names one: the dashboard that travels with the release
// (see bundledWebDir), or none when noWeb is set (--no-web: an install of the server only, which leaves it out even if it is there).
func releaseFrontEnd(exe string, noWeb bool) string {
	if noWeb {
		return ""
	}
	return bundledWebDir(exe)
}
