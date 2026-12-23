package workspace

// partscancel.go: what a run of parts leaves to be put right when it ends (openspec add-song-parts): a cancelled one takes out of the definition the parts it did not
// make (design D12), and a take that came out with a warning does not become the current one (D11).

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/project/pipeline"
)

func (h *Handler) dropUnmadeParts(project, only string) {
	if only == "" || !h.projects.Exists(project) { // a generation of the whole project is not a split, an add or a change
		return
	}
	cfg, err := h.ProjectConfig(project)
	if err != nil || cfg.Output.Mode != config.ModeMusic {
		return
	}
	dir := h.ProjectDir(project)
	manifest, _ := export.ReadMusicManifest(filepath.Join(dir, cfg.ExportDir(), "manifest.json"))
	made := map[string]bool{}
	for _, e := range manifest.Tracks {
		if _, err := os.Stat(filepath.Join(dir, e.File)); err == nil && e.File != "" {
			made[e.TrackID] = true
		}
	}
	filter := cache.NewOnlyFilter(only)
	unmade := map[string][]string{} // song -> part tracks to take out
	for _, t := range cfg.Tracks {
		if t.PartOf != "" && !t.PartRaw && filter.ShouldProcess(t.ID) && !made[t.ID] {
			unmade[t.PartOf] = append(unmade[t.PartOf], t.ID)
		}
	}
	// an intermediate output is only there to be read: it goes when nothing that stays reads it
	for _, raw := range cfg.Tracks {
		if !raw.PartRaw || !filter.ShouldProcess(raw.ID) {
			continue
		}
		read := slices.ContainsFunc(cfg.Tracks, func(t config.Track) bool {
			ref, err := config.ParseSource(t.Source)
			return err == nil && ref.Kind == config.SourceSong && ref.Name == raw.ID && !slices.Contains(unmade[raw.PartOf], t.ID)
		})
		if !read {
			unmade[raw.PartOf] = append(unmade[raw.PartOf], raw.ID)
		}
	}
	songs := make([]string, 0, len(unmade))
	for song := range unmade {
		songs = append(songs, song)
	}
	sort.Strings(songs)
	for _, song := range songs {
		_, lerr := h.EditDefinition(project, "cancelled parts removed", func(def []byte) ([]byte, error) {
			r, err := config.RemoveUnmadeTakes(def, song, unmade[song])
			if err != nil {
				return nil, err
			}
			return r.Definition, nil
		})
		if lerr != nil {
			slog.Warn("cannot take out the parts a cancelled run did not make", "project", project, "song", song, "err", lerr.Msg)
			continue
		}
		if err := h.MaterializeProject(project); err != nil {
			slog.Warn("cannot write the project after a cancelled run", "project", project, "err", err)
			continue
		}
		// the parts that did finish are heard together
		if now, err := h.ProjectConfig(project); err == nil && slices.ContainsFunc(now.Mixes, func(m config.Mix) bool { return m.ID == config.PartsMixID(song) }) {
			if _, err := pipeline.RenderMixNow(context.Background(), runner.NewExecRunner(), now, dir, config.PartsMixID(song)); err != nil {
				slog.Warn("cannot mix the parts a cancelled run left", "project", project, "err", err)
			}
		}
	}
}

// keepWarnedTakesAside puts the parts mix back to the take before it for every take of the run that came out with a warning; a part with no earlier take is muted.
func (h *Handler) keepWarnedTakesAside(project, only string) {
	if only == "" || !h.projects.Exists(project) {
		return
	}
	cfg, err := h.ProjectConfig(project)
	if err != nil || cfg.Output.Mode != config.ModeMusic {
		return
	}
	dir := h.ProjectDir(project)
	manifest, err := export.ReadMusicManifest(filepath.Join(dir, cfg.ExportDir(), "manifest.json"))
	if err != nil {
		return
	}
	warned := map[string]bool{}
	for _, e := range manifest.Tracks {
		if e.Warning != "" {
			warned[e.TrackID] = true
		}
	}
	filter := cache.NewOnlyFilter(only)
	for _, t := range cfg.Tracks {
		if t.PartOf == "" || t.PartRaw || !warned[t.ID] || !filter.ShouldProcess(t.ID) || cfg.PartTakeOf(t.PartOf, t.PartName()) != t.ID {
			continue
		}
		song, part := t.PartOf, t.PartName()
		previous := 0
		for _, tk := range cfg.PartTakes(song, part) {
			if tk.Track.ID != t.ID && !warned[tk.Track.ID] {
				previous = tk.N
			}
		}
		mute := true
		_, lerr := h.EditDefinition(project, "take with a warning set aside", func(def []byte) ([]byte, error) {
			if previous > 0 {
				return config.SetPartCurrent(def, song, part, previous)
			}
			return config.SetPartsMix(def, song, map[string]config.PartMix{part: {Mute: &mute}})
		})
		if lerr != nil {
			slog.Warn("cannot set aside a take with a warning", "project", project, "track", t.ID, "err", lerr.Msg)
			continue
		}
		if err := h.MaterializeProject(project); err != nil {
			slog.Warn("cannot write the project after setting a take aside", "project", project, "err", err)
			continue
		}
		if now, err := h.ProjectConfig(project); err == nil {
			if _, err := pipeline.RenderMixNow(context.Background(), runner.NewExecRunner(), now, dir, config.PartsMixID(song)); err != nil {
				slog.Warn("cannot mix the parts again", "project", project, "err", err)
			}
		}
	}
}
