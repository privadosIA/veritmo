package pipeline

// recipe_music.go: the recipe of a song a run makes (change embed-generation-recipe, phase 2). The exported MP3 or WAV carries the settings its engine was
// given, so the song can be made again on another installation, and the dataset entry of its track.

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/project/recipe"
)

// songRecipe is the recipe of one variant of a song, from what the run recorded of it. The engine is the generator the project uses (ace-step, heartmula or
// diffrhythm2); the weights are listed by name, the way a picture's are.
func songRecipe(cfg *config.Config, track config.Track, entry export.MusicEntry) *recipe.Recipe {
	m := cfg.Defaults.Music
	r := recipeBase(cfg, "song", nil)
	r.Project.Track = track.ID
	r.Engine = songEngine(m)
	s := map[string]any{
		"caption": entry.Caption, "seed": entry.EffectiveSeed, "variant": entry.Variant, "instrumental": entry.Instrumental,
	}
	put := func(k string, v any, ok bool) {
		if ok {
			s[k] = v
		}
	}
	put("lyrics", entry.LyricsSung, entry.LyricsSung != "")
	put("bpm", entry.BPM, entry.BPM > 0)
	put("duration_seconds", entry.DurationSeconds, entry.DurationSeconds > 0)
	put("keyscale", entry.KeyScale, entry.KeyScale != "")
	put("timesignature", entry.TimeSignature, entry.TimeSignature != "")
	put("vocal_language", entry.VocalLanguage, entry.VocalLanguage != "")
	put("use_lm", entry.UseLM, entry.UseLM)
	put("lm_seed", entry.LMSeed, entry.UseLM)
	put("params", entry.Params, len(entry.Params) > 0)
	put("reference", entry.Reference, entry.Reference != "")
	// what makes the song again: the track as the project wrote it, with the seed it was made with, and the generator's settings
	again := track
	seed := int(entry.EffectiveSeed)
	again.Seed, again.Variants = &seed, nil
	s["track"] = toMap(again)
	if m != nil {
		mm := *m
		mm.ModelsDir = "" // where a machine keeps its weights is not part of the song
		s["music"] = toMap(mm)
	}
	r.Settings = map[string]any{"song": s}
	if entry.SynthModel != "" {
		r.Model = &recipe.File{File: filepath.Base(entry.SynthModel), Role: "music_model"}
		withFiles(r, recipe.File{File: entry.SynthModel, Role: "music_model"})
	}
	if entry.LMModel != "" {
		withFiles(r, recipe.File{File: entry.LMModel, Role: "language_model"})
	}
	recipe.Redact1(r)
	return r
}

func songEngine(m *config.Music) string {
	switch {
	case m.UsesHeartMuLa():
		return "heartmula"
	case m.UsesDiffRhythm2():
		return "diffrhythm2"
	case m.UsesAudioCpp():
		return m.ResolvedGenerator()
	}
	return "ace-step"
}

// trackDataset is the dataset entry of one track, as `veritmo export` writes it (nil when the track has none to give).
func trackDataset(cfg *config.Config, track config.Track) json.RawMessage {
	one := *cfg
	one.Tracks = []config.Track{track}
	return datasetOf(&one)
}

// stampSong gives the exported song its recipe (MP3 ID3 frames, WAV chunk, FLAC and Ogg Vorbis comments). It runs before the file is hashed, so the hash in the
// manifest is the one of the file as delivered.
func stampSong(ctx context.Context, r runner.CommandRunner, emitter *events.Emitter, cfg *config.Config, track config.Track, entry export.MusicEntry, base string) {
	if !stampRecipes || track.IsOwn() {
		return
	}
	level := metadataLevel(cfg)
	if err := recipe.StampFile(ctx, r, joinDir(base, entry.File), level, songRecipe(cfg, track, entry), "", trackDataset(cfg, track)); err != nil {
		emitter.Warn(track.ID, fmt.Sprintf("the song could not be given its recipe: %v", err))
	}
}
