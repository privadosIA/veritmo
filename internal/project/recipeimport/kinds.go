package recipeimport

// kinds.go: making again what is not a picture or a clip (change embed-generation-recipe, phase 2): a song, a 3D model, a clip a page or Blender draws, a
// final video from its parts. Each recipe carries what makes its item again (the track, the entry, the scene); this turns it into a project of one item.

import (
	"encoding/json"
	"fmt"
	"strings"

	"veritmo/internal/project/config"
	"veritmo/internal/project/recipe"
)

func songConfig(r *recipe.Recipe) (*config.Config, []string) {
	var track config.Track
	var music config.Music
	holder := struct {
		Track *config.Track `json:"track"`
		Music *config.Music `json:"music"`
	}{&track, &music}
	if !asParams(r.Settings, "song", &holder) || track.ID == "" {
		return nil, nil
	}
	cfg := baseConfig(r, config.ModeMusic)
	cfg.Output.File = ""
	cfg.Defaults.Music = &music
	cfg.Tracks = []config.Track{track}
	var notes []string
	switch {
	case track.Task != "":
		notes = append(notes, fmt.Sprintf("the song was made from another one (%s): put that song in the project's sources as %q to make it again", track.Task, track.Source))
	case track.Reference != "":
		notes = append(notes, fmt.Sprintf("the song took its timbre from a reference: put it in the project's sources as %q", track.Reference))
	}
	if track.Adapter != "" {
		notes = append(notes, fmt.Sprintf("the song used the adapter %q: it has to be installed", track.Adapter))
	}
	return cfg, notes
}

func modelConfig(r *recipe.Recipe) (*config.Config, []string) {
	var holder struct {
		Entry *config.ModelEntry `json:"entry"`
	}
	var entry config.ModelEntry
	holder.Entry = &entry
	if !asParams(r.Settings, "model3d", &holder) || entry.ID == "" {
		return nil, nil
	}
	cfg := baseConfig(r, config.ModeModels3D)
	cfg.Output.File = ""
	cfg.Models = []config.ModelEntry{entry}
	var notes []string
	if entry.Image != "" {
		notes = append(notes, fmt.Sprintf("the model was made from a picture of the sources (%q): put it there to make the model again", entry.Image))
	}
	return cfg, notes
}

func graphicConfig(r *recipe.Recipe) (*config.Config, []string) {
	var sc config.Scene
	if !asParams(r.Settings, "scene", &sc) || sc.ID == "" {
		return nil, nil
	}
	cfg := baseConfig(r, config.ModeVideo)
	var out struct {
		Resolution string `json:"resolution"`
		FPS        int    `json:"fps"`
	}
	asParams(r.Settings, "output", &out)
	cfg.Defaults.Resolution, cfg.Defaults.FPS = out.Resolution, out.FPS
	cfg.Scenes = []config.Scene{sc}
	notes := []string{"the pages of the graphic are written again from its description: the result follows it but is not the same drawing"}
	if sc.IsBlender() {
		notes = []string{"the scene is built in Blender from a description that is a file of the project's sources: put it there to make the scene again"}
	}
	return cfg, notes
}

// videoConfig is a final video made again from the recipes of its parts: one scene for each picture, clip or graphic. The parts share the project's defaults,
// the first part's; when another part used different ones the notes say so.
func videoConfig(r *recipe.Recipe) (*config.Config, []string) {
	var cfg *config.Config
	var notes []string
	var first []byte
	differs := false
	for _, raw := range r.Parts {
		var part recipe.Recipe
		if json.Unmarshal(raw, &part) != nil {
			continue
		}
		sub, _ := configOf(&part)
		if sub == nil || len(sub.Scenes) == 0 {
			continue
		}
		if cfg == nil {
			cfg = baseConfig(r, config.ModeVideo)
			cfg.Defaults = sub.Defaults
			first, _ = json.Marshal(sub.Defaults)
		} else if now, _ := json.Marshal(sub.Defaults); string(now) != string(first) {
			differs = true
		}
		cfg.Scenes = append(cfg.Scenes, sub.Scenes...)
	}
	if cfg == nil {
		return nil, nil
	}
	if differs {
		notes = append(notes, "the scenes of the video were made with different settings: the project uses the first scene's, so the others may come out different")
	}
	if len(cfg.Scenes) < len(r.Parts) {
		notes = append(notes, "the video had parts that are not made again (the person's own pictures and clips): add them to the project")
	}
	notes = append(notes, "the voice, the music and the finishing of the video are not in the file: set them in the project")
	seen := map[string]int{}
	for i := range cfg.Scenes { // the ids of the parts may repeat (each came from a project of its own)
		id := cfg.Scenes[i].ID
		if n := seen[id]; n > 0 {
			cfg.Scenes[i].ID = fmt.Sprintf("%s-%d", id, n+1)
		}
		seen[id]++
	}
	return cfg, notes
}

// pieceRefusal says why a piece of a chopped song is not made again by itself.
func pieceRefusal(r *recipe.Recipe) string {
	var song string
	for _, ref := range r.References {
		if ref.Role == "song" {
			song = ref.SHA256
		}
	}
	return "a piece of a chopped song is made again by chopping the song: bring the song (" + strings.TrimSpace(short(song)) + ") and cut it as the piece says"
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}
