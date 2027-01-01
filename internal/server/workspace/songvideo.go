package workspace

// songvideo.go creates the video project of a chopped song: the same as a videoclip (the song is its soundtrack) plus the files the project's
// scenes and subtitles name (clips of the user's, the lyrics file).

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"veritmo/internal/platform/fsutil"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
)

// SongVideo is a video project made from a song of a music project.
type SongVideo struct {
	// ID is the new project and YAML its scenes.yaml, which names the song as its soundtrack (bgm.file).
	ID   string
	YAML []byte
	// Source is the music project and Song its song.
	Source string
	Song   export.MusicEntry
	// Clips are files of the source project's sources folder (names) to copy into the new project's.
	Clips []string
	// Files are texts to write into the new project's sources folder, by name (the lyrics ASS).
	Files map[string]string
}

// SourceClip is the path of a file of the sources folder of a project, when it is a clip that exists.
func (h *Handler) SourceClip(project, name string) (string, bool) {
	if !config.ValidClipName(name) {
		return "", false
	}
	p := filepath.Join(h.ProjectDir(project), config.SourcesSubdir, name)
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return "", false
	}
	return p, true
}

// parseSongVideo is what the project of a song video must be before anything is looked for on disk: a video project whose soundtrack is the song. The
// creation and the trial of it (CheckSongVideo) both start here, so they cannot disagree.
func parseSongVideo(v SongVideo) (*config.Config, int, error) {
	cfg, err := config.LoadBytes(v.YAML)
	if err != nil {
		return nil, 422, err
	}
	if cfg.Output.Mode != config.ModeVideo || cfg.BGM == nil || cfg.BGM.File == "" {
		return nil, 422, fmt.Errorf("the videoclip must be a video project whose soundtrack (bgm.file) is the song")
	}
	if ext := strings.ToLower(filepath.Ext(cfg.BGM.File)); ext != strings.ToLower(filepath.Ext(v.Song.File)) {
		return nil, 422, fmt.Errorf("bgm.file %q must have the song's extension %s", cfg.BGM.File, filepath.Ext(v.Song.File))
	}
	return cfg, 0, nil
}

// CheckSongVideo answers what CreateSongVideo would, without making anything: the same checks, with the files the project would have in a folder that is
// thrown away (the song and the lyrics as empty files, the clips linked to the ones they are, the shared models and voices). The status is the one to answer.
func (h *Handler) CheckSongVideo(v SongVideo) (status int, err error) {
	if v.ID != "" && (h.ProjectExists(v.ID) || dirExists(h.ProjectDir(v.ID))) {
		return 409, fmt.Errorf("project %q already exists", v.ID)
	}
	cfg, status, err := parseSongVideo(v)
	if err != nil {
		return status, err
	}
	dir, err := os.MkdirTemp("", "songvideo-check-")
	if err != nil {
		return 500, err
	}
	defer os.RemoveAll(dir)
	sources := filepath.Join(dir, config.SourcesSubdir)
	if err := os.MkdirAll(sources, 0o755); err != nil {
		return 500, err
	}
	write := func(name string) error { return os.WriteFile(filepath.Join(sources, name), nil, 0o644) }
	if err := write(cfg.BGM.File); err != nil {
		return 500, err
	}
	for name := range v.Files {
		if err := write(name); err != nil {
			return 500, err
		}
	}
	for _, name := range v.Clips {
		src, ok := h.SourceClip(v.Source, name)
		if !ok {
			return 422, fmt.Errorf("the clip %q is not in the sources of project %q", name, v.Source)
		}
		dst := filepath.Join(sources, name)
		if err := os.Symlink(src, dst); err != nil { // a network folder (SMB) takes no links: the clip is copied
			if err := fsutil.CopyFile(src, dst); err != nil {
				return 500, err
			}
		}
	}
	h.linkSharedAssets(dir)
	if err := h.validateInDir(cfg, dir); err != nil {
		return 422, err
	}
	return 200, nil
}

// CreateSongVideo makes the project. Anything that goes wrong after the project was kept removes it again; the returned status is the one to answer.
func (h *Handler) CreateSongVideo(v SongVideo) (status int, err error) {
	if h.ProjectExists(v.ID) || dirExists(h.ProjectDir(v.ID)) {
		return 409, fmt.Errorf("project %q already exists", v.ID)
	}
	cfg, status, err := parseSongVideo(v)
	if err != nil {
		return status, err
	}
	if err := h.materializeProject(v.ID, v.YAML); err != nil {
		return 500, err
	}
	fail := func(status int, err error) (int, error) {
		_ = h.removeProjectFiles(v.ID)
		return status, err
	}
	dst := filepath.Join(h.ProjectDir(v.ID), config.SourcesSubdir)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return fail(500, err)
	}
	if err := export.CopyFile(filepath.Join(h.ProjectDir(v.Source), v.Song.File), filepath.Join(dst, cfg.BGM.File)); err != nil {
		return fail(500, fmt.Errorf("cannot copy the song: %w", err))
	}
	for _, name := range v.Clips {
		src, ok := h.SourceClip(v.Source, name)
		if !ok {
			return fail(422, fmt.Errorf("the clip %q is not in the sources of project %q", name, v.Source))
		}
		if err := export.CopyFile(src, filepath.Join(dst, name)); err != nil {
			return fail(500, fmt.Errorf("cannot copy the clip %q: %w", name, err))
		}
	}
	for name, text := range v.Files {
		if err := os.WriteFile(filepath.Join(dst, name), []byte(text), 0o644); err != nil {
			return fail(500, err)
		}
	}
	if err := h.validateInDir(cfg, h.ProjectDir(v.ID)); err != nil {
		return fail(422, err)
	}
	return 201, nil
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// SetSubtitles makes the subtitles of a video project the file `name` of its sources with the text `ass` (an .ass file), or takes them away when ass is
// empty (the block goes and so does the file). Nothing else of the definition changes, so the clips already made stay valid and a run only draws the
// words again. The previous definition is kept as a version (reason "lyrics"). The returned status is the one to answer when it fails.
func (h *Handler) SetSubtitles(id, name, ass string) (status int, err error) {
	if !config.ValidSubtitleName(name) {
		return 422, fmt.Errorf("%q is not the name of an .ass file", name)
	}
	definition, err := h.ProjectDefinition(id)
	if err != nil {
		return 500, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(definition, &doc); err != nil || doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return 409, fmt.Errorf("the definition of the project is not valid, so its subtitles cannot be changed: fix it with PUT /api/projects/{id}/config")
	}
	m := doc.Content[0]
	if ass == "" {
		removeNode(m, "subtitles")
	} else {
		setSubtitlesNode(m, name)
	}
	text, err := yaml.Marshal(&doc)
	if err != nil {
		return 500, err
	}
	cfg, err := config.LoadBytes(text)
	if err != nil {
		return 422, err
	}
	dir := h.ProjectDir(id)
	path := filepath.Join(dir, config.SourcesSubdir, name)
	old, hadOld := []byte(nil), false
	if ass != "" {
		if b, err := os.ReadFile(path); err == nil {
			old, hadOld = b, true
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return 500, err
		}
		if err := os.WriteFile(path, []byte(ass), 0o644); err != nil {
			return 500, err
		}
	}
	restore := func() {
		switch {
		case ass == "":
		case hadOld:
			_ = os.WriteFile(path, old, 0o644)
		default:
			_ = os.Remove(path)
		}
	}
	if err := h.validateInDir(cfg, dir); err != nil {
		restore()
		return 422, err
	}
	if err := h.SaveProjectDefinition(id, text, "lyrics"); err != nil {
		restore()
		return 500, err
	}
	if ass == "" {
		_ = os.Remove(path)
	}
	return 200, nil
}

// setSubtitlesNode makes `subtitles: {file: name}` the subtitles of a definition.
func setSubtitlesNode(m *yaml.Node, name string) {
	block := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "file"},
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: name},
	}}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == "subtitles" {
			m.Content[i+1] = block
			return
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "subtitles"}, block)
}
