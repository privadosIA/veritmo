package server

// core_folders_host.go: what the manager of the folders gets from the server (spec folder-choice): what is going on, what to stop, where the settings are, how
// the process restarts, and the gate that holds the writes while a folder is changed.

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"veritmo/internal/platform/folders"
	"veritmo/internal/platform/media"
	"veritmo/internal/platform/settings"
	"veritmo/internal/server/api"
)

// foldersResolved is what the folders are: what `serve` resolved, or, where a test or an embedder gave only the directories, those.
func foldersResolved(cfg Config) folders.Resolved {
	res := cfg.Folders
	if res.Models.Dir == "" && cfg.ModelsDir != "" {
		res.Models = folders.FolderSetting{Dir: cfg.ModelsDir, Source: folders.FromFlag}
	}
	if res.Media.Dir == "" && cfg.MediaDir != "" && res.ProjectsDir == "" {
		res.Media = folders.FolderSetting{Dir: cfg.MediaDir, Source: folders.FromFlag, Layout: folders.LayoutLinks}
	}
	return res
}

// newFoldersManager is the manager with what is known before the server is built; bindFolders gives it the rest.
func newFoldersManager(cfg Config) *folders.Manager {
	here, err := os.Getwd()
	if err != nil {
		here = "."
	}
	host, _ := os.Hostname()
	res := foldersResolved(cfg)
	m := folders.NewManager(folders.Host{DBPath: cfg.DBPath, InstallDir: here, Hostname: host, Resolved: res, ProjectsDir: cfg.ProjectsDir})
	m.Applied(res) // a change that waited for the restart is done now, before the links are made from it
	return m
}

// FoldersHostInputs is what the hooks of the folders manager that do not depend on a running server need.
type FoldersHostInputs struct {
	// ModelsDir is the models folder in use ("" while it is inside the install).
	ModelsDir string
	// DB gives the database to look in for paths into the old folder, and a function that closes it; nil or a nil database means there is none to look in.
	DB func() (*gorm.DB, func())
}

// FillFoldersHost sets in h what the server and the command line share, so that both copy and look at the same things: the projects, the folders of what
// belongs to no project (references, movements, kits, voices, 3D, HyperFrames), the digests of the catalog, the settings and the database where a path into
// the old folder may be written. The server adds what only it knows (what is running, the engines, how it restarts).
func FillFoldersHost(h *folders.Host, in FoldersHostInputs) {
	h.Projects = func() []string { return media.Projects(h.ProjectsDir) }
	h.ScanRoots = func() []string { return []string{settings.Dir()} }
	h.ScanDB = func(needles []string) []folders.Reference {
		if in.DB == nil {
			return nil
		}
		db, closeDB := in.DB()
		if db == nil {
			return nil
		}
		if closeDB != nil {
			defer closeDB()
		}
		return scanDatabasePaths(db, needles)
	}
	h.CatalogSHA = catalogSHA
	h.LocalLibrary = func() map[string]string {
		out := map[string]string{}
		for _, l := range libraryLinks("", in.ModelsDir) {
			if l.Local != "voices" {
				out[filepath.Base(l.Target)] = l.Local
			}
		}
		return out
	}
}

// catalogSHA is the digest the catalog gives for the model file at rel (in the models folder) when its name and its size are the catalog's: a file of the
// person's with the same name and other content has no digest to be held to.
func catalogSHA(rel string, size int64) string {
	name := rel
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	for _, e := range catalog {
		for _, f := range e.Files {
			fn := f.Name
			if i := strings.LastIndexByte(fn, '/'); i >= 0 {
				fn = fn[i+1:]
			}
			if fn == name && f.SHA256 != "" && f.Size == size {
				return strings.ToLower(f.SHA256)
			}
		}
	}
	return ""
}

// bindFolders gives the manager what only exists when the server is built.
func (s *Server) bindFolders() {
	s.workspace.SetFolderInfo(func(role string) (string, bool) {
		res := foldersResolved(s.cfg)
		if role == "models" {
			return string(res.Models.Source), res.Locked
		}
		return string(res.Media.Source), res.Locked
	})
	s.folders.Bind(func(h *folders.Host) {
		FillFoldersHost(h, FoldersHostInputs{ModelsDir: s.cfg.ModelsDir, DB: func() (*gorm.DB, func()) {
			if s.store == nil || s.store.DB == nil {
				return nil, nil
			}
			return s.store.DB, nil
		}})
		h.Busy = s.foldersBusy
		h.StopEngines = func(ctx context.Context) []string {
			return append(s.music.StopEngines(ctx), s.models3d.StopEngines(ctx)...)
		}
		h.Restart = func() folders.Restart {
			if s.cfg.InApp {
				return foldersRestartInApp()
			}
			return foldersRestart()
		}
		h.Exit = s.cfg.ExitWith
	})
}

// foldersBusy is what has to end before a folder is changed.
func (s *Server) foldersBusy() []folders.Busy {
	var out []folders.Busy
	if s.workspace != nil {
		if id, busy := s.workspace.AnyBusy(); busy {
			out = append(out, folders.Busy{Kind: "run", ID: id})
		}
	}
	if s.models != nil {
		for _, name := range s.models.ActiveDownloads() {
			out = append(out, folders.Busy{Kind: "download", ID: name})
		}
	}
	if s.music != nil {
		for _, dir := range s.music.Busy() {
			out = append(out, folders.Busy{Kind: "generation", ID: filepath.Base(dir)})
		}
	}
	return out
}

// foldersRestartInApp is what a change of folder asks of the person inside the desktop app: the app starts the server and stops it when it closes, so it is the
// app that has to be closed and opened again. There is no command: the person has no terminal at hand, and `veritmo serve` by hand would start a second server.
func foldersRestartInApp() folders.Restart {
	return folders.Restart{How: "manual", Text: &folders.Text{
		ES: "Cierra la app y vuelve a abrirla para aplicar el cambio; hasta entonces no se escribe en las carpetas.",
		EN: "Close the app and open it again to apply the change; until then nothing is written in the folders."}}
}

// foldersRestart says how the server comes back: a service of systemd starts it again when it ends with a failure status (the unit says Restart=on-failure),
// so the process asks to end with 75; anywhere else a person has to start it.
func foldersRestart() folders.Restart {
	if os.Getenv("INVOCATION_ID") != "" && unitRestartsOnFailure() {
		return folders.Restart{How: "automatic", Text: &folders.Text{
			ES: "El servidor se reinicia solo en unos segundos y vuelve con las carpetas nuevas.",
			EN: "The server restarts itself in a few seconds and comes back with the new folders."}}
	}
	if kind := folders.ContainerKind(); kind == "docker" {
		host, _ := os.Hostname()
		return folders.Restart{How: "manual", Command: "docker restart " + host, Text: &folders.Text{
			ES: "Reinicia el contenedor para aplicarlo: hay que hacerlo desde fuera.",
			EN: "Restart the container to apply it: it has to be done from outside."}}
	}
	return folders.Restart{How: "manual", Command: "veritmo serve", Text: &folders.Text{
		ES: "Cierra el servidor y vuelve a abrirlo para aplicar el cambio; hasta entonces no se escribe en las carpetas.",
		EN: "Stop the server and start it again to apply the change; until then nothing is written in the folders."}}
}

// unitRestartsOnFailure asks systemd whether the unit this process runs in starts it again when it ends with a failure status: ours does
// (Restart=on-failure), a unit somebody wrote may not, and then the person has to start it.
func unitRestartsOnFailure() bool {
	b, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return false
	}
	unit, user := serviceUnitOf(string(b))
	if unit == "" {
		return false
	}
	args := []string{"show", "-p", "Restart", "--value", unit}
	if user {
		args = append([]string{"--user"}, args...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", args...).Output()
	if err != nil {
		return false
	}
	switch strings.TrimSpace(string(out)) {
	case "on-failure", "always":
		return true
	}
	return false
}

// serviceUnitOf finds the service unit in the cgroup of a process, and whether it is a unit of a user.
func serviceUnitOf(cgroup string) (unit string, user bool) {
	for _, line := range strings.Split(cgroup, "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 {
			continue
		}
		segs := strings.Split(parts[2], "/")
		for i := len(segs) - 1; i >= 0; i-- {
			if strings.HasSuffix(segs[i], ".service") && !strings.HasPrefix(segs[i], "user@") {
				return segs[i], strings.Contains(parts[2], "/user.slice/user-") && strings.Contains(parts[2], "user@")
			}
		}
	}
	return "", false
}

// scanDatabasePaths looks in every text column of the database for the old folder written as a path.
func scanDatabasePaths(db *gorm.DB, needles []string) []folders.Reference {
	if db == nil || len(needles) == 0 {
		return nil
	}
	tables, err := db.Migrator().GetTables()
	if err != nil {
		return nil
	}
	var out []folders.Reference
	deadline := time.Now().Add(15 * time.Second)
	for _, table := range tables {
		cols, err := db.Migrator().ColumnTypes(table)
		if err != nil {
			continue
		}
		for _, c := range cols {
			if time.Now().After(deadline) {
				return out
			}
			t := strings.ToUpper(c.DatabaseTypeName())
			if !strings.Contains(t, "CHAR") && !strings.Contains(t, "TEXT") && !strings.Contains(t, "JSON") && !strings.Contains(t, "CLOB") {
				continue
			}
			if ref, ok := scanColumn(db, table, c.Name(), needles); ok {
				out = append(out, ref)
			}
		}
	}
	return out
}

func scanColumn(db *gorm.DB, table, col string, needles []string) (folders.Reference, bool) {
	q := db.Table(table).Select(col)
	cond := db.Session(&gorm.Session{NewDB: true}).Table(table)
	for i, n := range needles {
		like := "%" + strings.NewReplacer("%", `\%`, "_", `\_`).Replace(n) + "%"
		if i == 0 {
			cond = cond.Where(clauseQuote(db, col)+" LIKE ? ESCAPE '\\'", like)
		} else {
			cond = cond.Or(clauseQuote(db, col)+" LIKE ? ESCAPE '\\'", like)
		}
	}
	var values []*string
	if err := q.Where(cond).Limit(500).Scan(&values).Error; err != nil {
		return folders.Reference{}, false
	}
	count, example := 0, ""
	for _, v := range values {
		if v == nil {
			continue
		}
		n, ex := folders.CountRefs(folders.GOOS(), *v, needles)
		count += n
		if example == "" {
			example = ex
		}
	}
	if count == 0 {
		return folders.Reference{}, false
	}
	return folders.Reference{Where: "database: " + table + "." + col, Count: count, Example: example}, true
}

func clauseQuote(db *gorm.DB, name string) string {
	var sb strings.Builder
	db.Statement.QuoteTo(&sb, clause.Column{Name: name})
	return sb.String()
}

// ---- the gate ----

// foldersGateOpen is what stays open while a folder is changed: the folders themselves, the access, the settings and the estimates.
var foldersGateOpen = []string{"/api/folders", "/api/folders/*", "/api/auth/*", "/api/settings", "/api/settings/*", "/api/estimate", "/api/estimate/*"}

// gateStaysOpen says whether a route is one of those that stay open while a folder is changed. path.Match's * does not cross a slash, so /api/folders/job/cancel
// (what stops the change itself) needs the whole of /api/folders/ said by its prefix.
func gateStaysOpen(route string) bool {
	if route == "/api/folders" || strings.HasPrefix(route, "/api/folders/") {
		return true
	}
	for _, p := range foldersGateOpen {
		if m, _ := path.Match(p, route); m {
			return true
		}
	}
	return false
}

// holdWrites answers 409 folders_busy to the request that would write while a change of folder copies or waits for the restart. Reading goes on.
func (s *Server) holdWrites(pattern string, h http.HandlerFunc) http.HandlerFunc {
	method, route, ok := strings.Cut(pattern, " ")
	if !ok || method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
		return h
	}
	if gateStaysOpen(route) {
		return h
	}
	downloads := false
	for _, p := range downloadsInto {
		if m, _ := path.Match(p, route); m {
			downloads = true
		}
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if g := s.folders.Gate(); g.Projects || (g.Models && downloads) {
			body := map[string]any{"error": map[string]string{"code": api.CodeConflict, "reason": "folders_busy", "message": fmt.Sprintf("nothing can be written now: %s", g.Reason)}}
			api.WriteJSON(w, http.StatusConflict, body)
			return
		}
		h(w, r)
	}
}
