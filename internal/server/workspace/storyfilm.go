package workspace

// storyfilm.go: the project of a film made from a story (change add-story-to-film) is made in place, in the video project that holds the story: its scenes,
// the pictures of the cast, the dialogue as subtitles and the score are written to it as one step that is checked first and undone when it is refused.

import (
	"fmt"
	"os"
	"path/filepath"

	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
)

// StoryFilm is the film a project is made into.
type StoryFilm struct {
	ID string
	// YAML is the new scenes.yaml of the project.
	YAML []byte
	// Files are texts or pictures to write into the project's sources folder, by name; Copies are files to copy into it, by name, from an absolute path.
	Files  map[string][]byte
	Copies map[string]string
}

// ApplyStoryFilm checks the film and, unless dryRun, makes it the project: the files go to the sources folder, the definition is replaced (the one before is
// kept as a version, with the reason "story") and the folder is written again. A film the project's validation refuses changes nothing: the files that were
// not there are taken away. The status is the one to answer when it fails.
func (h *Handler) ApplyStoryFilm(f StoryFilm, dryRun bool) (status int, err error) {
	if !h.ProjectExists(f.ID) {
		return 404, fmt.Errorf("project %q does not exist", f.ID)
	}
	if runID, busy := h.ProjectBusy(f.ID); busy {
		return 409, fmt.Errorf("project %q has an active or queued run (%s)", f.ID, runID)
	}
	cfg, err := config.LoadBytes(f.YAML)
	if err != nil {
		return 422, err
	}
	if cfg.Output.Mode != config.ModeVideo {
		return 422, fmt.Errorf("a film is a video project")
	}
	if dryRun {
		return h.checkStoryFilm(f, cfg)
	}
	dst := filepath.Join(h.ProjectDir(f.ID), config.SourcesSubdir)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return 500, err
	}
	var made []string
	undo := func() {
		for _, p := range made {
			_ = os.Remove(p)
		}
	}
	put := func(name string, write func(path string) error) error {
		p := filepath.Join(dst, name)
		_, statErr := os.Stat(p)
		if err := write(p); err != nil {
			return err
		}
		if statErr != nil {
			made = append(made, p)
		}
		return nil
	}
	for name, data := range f.Files {
		data := data
		if err := put(name, func(p string) error { return os.WriteFile(p, data, 0o644) }); err != nil {
			undo()
			return 500, err
		}
	}
	for name, src := range f.Copies {
		src := src
		if err := put(name, func(p string) error { return export.CopyFile(src, p) }); err != nil {
			undo()
			return 500, fmt.Errorf("cannot copy %s: %w", name, err)
		}
	}
	if err := h.validateInDir(cfg, h.ProjectDir(f.ID)); err != nil {
		undo()
		return 422, err
	}
	if err := h.SaveProjectDefinition(f.ID, f.YAML, "story"); err != nil {
		undo()
		return 500, err
	}
	if err := h.MaterializeProject(f.ID); err != nil {
		return 500, err
	}
	return 200, nil
}

// checkStoryFilm is ApplyStoryFilm without making anything: the same checks with the files of the film in a folder that is thrown away.
func (h *Handler) checkStoryFilm(f StoryFilm, cfg *config.Config) (int, error) {
	dir, err := os.MkdirTemp("", "storyfilm-check-")
	if err != nil {
		return 500, err
	}
	defer os.RemoveAll(dir)
	sources := filepath.Join(dir, config.SourcesSubdir)
	if err := os.MkdirAll(sources, 0o755); err != nil {
		return 500, err
	}
	for name := range f.Files {
		if err := os.WriteFile(filepath.Join(sources, name), nil, 0o644); err != nil {
			return 500, err
		}
	}
	for name := range f.Copies {
		if err := os.WriteFile(filepath.Join(sources, name), nil, 0o644); err != nil {
			return 500, err
		}
	}
	h.linkSharedAssets(dir)
	if err := h.validateInDir(cfg, dir); err != nil {
		return 422, err
	}
	return 200, nil
}

// CreateProjectFromYAML makes a project from a definition: the id must be free and the definition must pass the project's validation in its folder. It is what
// the score of a film is made into (a music project of one track). The status is the one to answer when it fails.
func (h *Handler) CreateProjectFromYAML(id string, definition []byte) (status int, err error) {
	if h.ProjectExists(id) || dirExists(h.ProjectDir(id)) {
		return 409, fmt.Errorf("project %q already exists", id)
	}
	cfg, err := config.LoadBytes(definition)
	if err != nil {
		return 422, err
	}
	if err := h.materializeProject(id, definition); err != nil {
		return 500, err
	}
	if err := h.validateInDir(cfg, h.ProjectDir(id)); err != nil {
		_ = h.removeProjectFiles(id)
		return 422, err
	}
	return 201, nil
}
