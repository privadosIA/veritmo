package workspace

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"veritmo/internal/project/importer"
)

// hasStoryOnDisk says whether the folder of a project holds the story of a film.
func (h *Handler) hasStoryOnDisk(id string) bool {
	_, err := os.Stat(filepath.Join(h.ProjectDir(id), importer.StoryDir, importer.StoryFile))
	return err == nil
}

// SyncStory makes the database say what the folder of a project holds: a story or none. The routes of the story call it when they end and the
// import of a package when it makes the project, so the kind `story` of the listings is true exactly while the project has one. The database
// is what the listings read; the folder is the truth, so nothing else needs to know how a story was written or thrown away.
func (h *Handler) SyncStory(id string) {
	if !h.ProjectExists(id) {
		return
	}
	if err := h.projects.SetHasStory(id, h.hasStoryOnDisk(id)); err != nil {
		slog.Warn("cannot record whether the project has a story", "project", id, "error", err)
	}
}

// syncStories is SyncStory for every ordinary video project, once, when the server starts: it fills the column for the projects that had a story
// before it existed and fixes a folder changed by hand. It says how many it changed.
func (h *Handler) syncStories() {
	var rows []ProjectRow
	if err := h.projects.db.DB.Model(&ProjectRow{}).Select("id", "has_story").Where("kind = ? AND mode = ?", kindProject, "video").Find(&rows).Error; err != nil {
		slog.Warn("cannot check which projects have a story", "error", err)
		return
	}
	changed := 0
	for _, row := range rows {
		if has := h.hasStoryOnDisk(row.ID); has != row.HasStory {
			if err := h.projects.SetHasStory(row.ID, has); err != nil {
				slog.Warn("cannot record whether the project has a story", "project", row.ID, "error", err)
				continue
			}
			changed++
		}
	}
	if changed > 0 {
		slog.Info("projects with a story brought up to date", "changed", changed)
	}
}

// WithStorySync wraps a route that can change the story of a project: when it ends, the project's record says whether it has one.
func (h *Handler) WithStorySync(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		next(w, r)
		if r.Method != http.MethodGet {
			h.SyncStory(r.PathValue("id"))
		}
	}
}
