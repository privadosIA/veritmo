package server

// core_folders.go: the media and models directories at the start (specs media-directory and container-web-setup). One that is not there does not stop
// the server: it starts, says it, starts no run or download until it is back, and writes nothing in its place.

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"veritmo/internal/assets3d"
	"veritmo/internal/music/hyperframes"
	"veritmo/internal/platform/folders"
	"veritmo/internal/platform/media"
	"veritmo/internal/platform/settings"
	"veritmo/internal/server/api"
)

func openFolders(cfg *Config, fm *folders.Manager) error {
	state := filepath.Join(filepath.Dir(cfg.DBPath), "folders.json")
	var links []media.Link
	if cfg.ModelsDir != "" {
		abs, err := filepath.Abs(cfg.ModelsDir)
		if err != nil {
			return fmt.Errorf("models directory %s: %w", cfg.ModelsDir, err)
		}
		cfg.ModelsDir = abs
		problems := media.Watch(state, abs)
		for dir, err := range problems {
			slog.Error("the models directory is not available: nothing is downloaded and no run starts until it is back", "dir", dir, "error", err)
		}
		if len(problems) == 0 {
			links = append(links, media.Link{Local: "models", Target: abs}, media.Link{Local: "voices", Target: filepath.Join(abs, "voices")})
		}
	}
	if cfg.MediaDir != "" {
		abs, err := filepath.Abs(cfg.MediaDir)
		if err != nil {
			return fmt.Errorf("media directory %s: %w", cfg.MediaDir, err)
		}
		cfg.MediaDir = abs
		// a folder that was never used is created; one that was is only waited for
		if !media.Known(state, abs) {
			if _, err := media.Check(abs); err != nil {
				slog.Error("the media directory cannot be used: no run starts until it can", "error", err)
			}
		}
		problems := media.Watch(state, abs)
		for dir, err := range problems {
			slog.Error("the media directory is not available: no run starts until it is back", "dir", dir, "error", err)
		}
		if len(problems) == 0 {
			links = append(links, libraryLinks(abs, cfg.ModelsDir)...)
			network := media.IsNetwork(abs)
			media.UseLocalTemporaries(network)
			if network {
				slog.Info("the media directory is a network folder: temporary files stay on this disk", "dir", abs)
				sweepTemporaries(cfg.ProjectsDir)
			}
		}
		for _, id := range media.Projects(cfg.ProjectsDir) {
			if p := media.Pending(filepath.Join(cfg.ProjectsDir, id), abs, id); len(p) > 0 {
				slog.Warn("a project still keeps files outside the media directory: run `veritmo media migrate`", "project", id, "files", strings.Join(p, ", "))
			}
		}
	}
	if cfg.LinkFolders {
		for _, n := range fm.ReconcileAtStart(links) {
			slog.Warn("folders: " + n)
		}
		kept, err := media.LinkFolders(links)
		if err != nil {
			slog.Error("some folders could not be put in the media or models directory", "error", err)
		}
		if len(kept) > 0 {
			slog.Info("these folders have files and stay on this disk", "folders", strings.Join(kept, ", "))
		}
	}
	if cfg.ModelsDir != "" {
		if st := media.CheckModels(".", cfg.ModelsDir); !st.Available || !st.Linked {
			slog.Warn("models directory", "dir", cfg.ModelsDir, "reason", st.Reason)
		}
	}
	return nil
}

// libraryLinks are the folders of what belongs to no project. The settings directory has some of them: what the server makes, not the settings.
func libraryLinks(mediaDir, modelsDir string) []media.Link {
	lib := filepath.Join(mediaDir, media.LibraryDir)
	at := func(local, name string) media.Link { return media.Link{Local: local, Target: filepath.Join(lib, name)} }
	links := []media.Link{
		at("music-kits", "music-kits"),
		at("chatbox-voices", "chatbox-voices"),
		at(filepath.Join(settings.Dir(), "motions"), "motions"),
		at(filepath.Join(settings.Dir(), "references"), "references"),
		at(filepath.Join(settings.Dir(), "music-motion", "part-drafts"), "part-drafts"),
	}
	if os.Getenv(assets3d.DirEnv) == "" {
		links = append(links, at(assets3d.DefaultDir, "models3d"))
	}
	if os.Getenv(hyperframes.DirEnv) == "" {
		links = append(links, at(hyperframes.DefaultDir, "hyperframes"))
	}
	if modelsDir == "" {
		links = append(links, at("voices", "voices"))
	}
	return links
}

// sweepTemporaries removes what a run that was cut left in the local tmp/ of the projects (a tmp that is a link is left alone).
func sweepTemporaries(projectsDir string) {
	for _, id := range media.Projects(projectsDir) {
		tmp := filepath.Join(projectsDir, id, "tmp")
		if fi, err := os.Lstat(tmp); err == nil && fi.IsDir() {
			if err := media.RemoveTree(tmp); err != nil {
				slog.Warn("could not remove the temporaries of a run that was cut", "project", id, "error", err)
			}
		}
	}
}

// downloadsInto are the requests that put models or files into the models or media directories without being a run (runs are refused where they are
// launched). A "*" is one part of the path.
var downloadsInto = []string{
	"/api/downloads", "/api/import/file", "/api/import/install", "/api/import/drop", "/api/import/confirm", "/api/import/package/confirm",
	"/api/models3d/packs/import", "/api/models3d/packs/*/install", "/api/models3d/engines/*/install", "/api/music/engines/*/install",
}

// refusedWithoutFolders answers 503 to a request that would download or import while a configured folder is not there, and says so.
func (s *Server) refusedWithoutFolders(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost || s.workspace == nil {
		return false
	}
	for _, p := range downloadsInto {
		if ok, _ := path.Match(p, r.URL.Path); ok {
			if err := s.workspace.FoldersIssue(); err != nil {
				api.WriteError(w, http.StatusServiceUnavailable, api.CodeInternal, err.Error())
				return true
			}
			return false
		}
	}
	return false
}
