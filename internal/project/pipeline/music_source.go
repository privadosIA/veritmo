package pipeline

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path"

	"veritmo/internal/music/audiomeasure"
	"veritmo/internal/music/music"
	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/video/assemble"
)

// measureSeconds is how much of a source the tempo and the key are measured on: the start of a song says both, and a long file
// would only make the measure slow.
const measureSeconds = 300

// TaskPrep is what a track with a task needs before its song is made: the audio its synthesis reads and, for the tasks that add
// to a song, the tempo and key of that audio.
type TaskPrep struct {
	Src *music.SourceAudio
	BPM int    // 0 when the tempo of the source is not known
	Key string // "" when the key of the source is not known or measured sure
}

// PrepareTask finds the audio a track's synthesis reads. A file is in the project's sources folder; a song is the exported file
// of that track; a mix is rendered (render true) to a WAV in the cache by the same renderer the mixes use, and used again while
// the mix does not change. With render false a mix that is not rendered yet is an error, which is what the cache report wants:
// it must not start ffmpeg to build what it only reports on.
//
// For add and complete the engine is given the tempo and the key of the source, so it plays in time and in tune with it. The
// tempo is only what is known: the track's own bpm, or that of the song it reads (its track in the project, or the manifest of
// its last run). It is never measured, because the measure of a tempo is often a half, a double or a third off (82 for a song
// made at 125, with a confidence that looked fine) and a wrong tempo misleads the engine. The key is the song's the same way,
// else measured, and only when the measure is sure of it. The track's own bpm and keyscale win over all of it.
func PrepareTask(ctx context.Context, r runner.CommandRunner, cfg *config.Config, base string, t config.Track, render bool) (TaskPrep, error) {
	if t.Task == "" {
		return TaskPrep{Src: music.SourceOf(t)}, nil
	}
	ref, err := config.ParseSource(t.Source)
	if err != nil {
		return TaskPrep{}, err
	}
	var p TaskPrep
	switch ref.Kind {
	case config.SourceSong:
		variant := ref.Variant
		if variant == 0 {
			variant = songBest(cfg, ref.Name)
		}
		rel, ok := cfg.TrackFile(ref.Name, variant)
		if !ok {
			return p, fmt.Errorf("the source song %q (variant %d) does not exist in the project", ref.Name, variant)
		}
		// The song as the engine made it, in the cache: the exported file is tagged again at every run, so its hash changes every time
		// and a track that read it would be stale at every run. An own song has no cache file and is exported as it came.
		if cached := cachedSong(cfg, ref.Name, variant); cached != "" && isFile(joinDir(base, cached)) {
			rel = cached
		}
		if !isFile(joinDir(base, rel)) {
			return p, fmt.Errorf("the source song %q has no exported file yet (%s): generate it first", ref.Name, rel)
		}
		p.Src = &music.SourceAudio{Path: rel}
		if t.Task == config.TaskCoverNoFSQ {
			p.Src.Ref = rel
		}
		p.BPM, p.Key = knownTempoKey(cfg, base, ref.Name, variant, rel)
	case config.SourceMix:
		rel, err := mixSource(ctx, r, cfg, base, ref.Name, render)
		if err != nil {
			return p, err
		}
		p.Src = &music.SourceAudio{Path: rel}
		if t.Task == config.TaskCoverNoFSQ {
			p.Src.Ref = rel
		}
	default:
		p.Src = music.SourceOf(t)
	}
	if (t.Task == config.TaskAdd || t.Task == config.TaskComplete) && p.Key == "" {
		p.Key = measureKey(ctx, r, p.Src.Path)
	}
	return p, nil
}

// Apply gives the request the tempo and key that were measured, unless the track names its own.
func (p TaskPrep) Apply(req *music.Request, t config.Track) {
	if t.BPM == nil && p.BPM > 0 {
		req.BPM = p.BPM
	}
	if t.KeyScale == "" && p.Key != "" {
		req.KeyScale = p.Key
	}
}

// mixSource renders the mix with the id to a WAV of the cache and returns its project-relative path. The file's hash is kept
// next to it, so a mix that did not change is not rendered again.
func mixSource(ctx context.Context, r runner.CommandRunner, cfg *config.Config, base, id string, render bool) (string, error) {
	var mix *config.Mix
	for i := range cfg.Mixes {
		if cfg.Mixes[i].ID == id {
			mix = &cfg.Mixes[i]
		}
	}
	if mix == nil {
		return "", fmt.Errorf("the source mix %q does not exist in the project", id)
	}
	clips, err := resolveMixInputs(cfg, base, mix.WithSolo())
	if err != nil {
		return "", fmt.Errorf("the source mix %q cannot be read: %w", id, err)
	}
	hash, _, err := mixHash(base, *mix, clips, config.MusicFormatWAV)
	if err != nil {
		return "", fmt.Errorf("the source mix %q cannot be read: %w", id, err)
	}
	rel := path.Join(cache.Dir, "mix-source", id+"."+config.MusicFormatWAV)
	sidecar := joinDir(base, rel+".hash")
	if b, err := os.ReadFile(sidecar); err == nil && string(b) == hash && isFile(joinDir(base, rel)) {
		return rel, nil
	}
	if !render {
		return "", fmt.Errorf("the source mix %q is not rendered yet", id)
	}
	if _, err := renderMix(ctx, r, base, rel, config.MusicFormatWAV, clips, assemble.Master{Gain: mix.ResolvedGain(), Normalize: mix.Normalize}); err != nil {
		return "", fmt.Errorf("the source mix %q could not be rendered: %w", id, err)
	}
	if err := os.WriteFile(sidecar, []byte(hash), 0o644); err != nil {
		return "", err
	}
	return rel, nil
}

// songBest is the best take of a track (the first when none is marked): what a source that names no variant reads.
func songBest(cfg *config.Config, trackID string) int {
	for _, t := range cfg.Tracks {
		if t.ID == trackID {
			return t.BestVariant()
		}
	}
	return 1
}

// cachedSong is the project-relative path of the cached synthesis of a variant (1-based) of a track, "" when the track is unknown.
func cachedSong(cfg *config.Config, trackID string, variant int) string {
	for _, t := range cfg.Tracks {
		if t.ID == trackID {
			_, audio := cache.MusicPaths(cache.VariantKey(t.ID, t.EffectiveVariants(), variant-1), cfg.Defaults.Music.ResolvedOutputFormat())
			return audio
		}
	}
	return ""
}

// knownTempoKey is the tempo and key a song of the project is known to have: the ones its track asks for, else the ones its
// last run recorded (the language model chose them then), but only when that record is of the very file about to be read: a
// song made again since says nothing of the new one. 0 and "" when nothing says.
func knownTempoKey(cfg *config.Config, base, trackID string, variant int, rel string) (int, string) {
	bpm, key := 0, ""
	for _, tr := range cfg.Tracks {
		if tr.ID == trackID {
			if tr.BPM != nil {
				bpm = *tr.BPM
			}
			key = tr.KeyScale
		}
	}
	if bpm > 0 && key != "" {
		return bpm, key
	}
	m, err := export.ReadMusicManifest(joinDir(base, path.Join(cfg.ExportDir(), "manifest.json")))
	if err != nil {
		return bpm, key
	}
	sum, err := cache.FileSHA256(joinDir(base, rel))
	if err != nil {
		return bpm, key
	}
	for _, e := range m.Tracks {
		if e.TrackID != trackID || e.Variant != variant-1 || e.SynthSHA256 != sum {
			continue
		}
		if bpm == 0 {
			bpm = e.BPM
		}
		if key == "" {
			key = e.KeyScale
		}
	}
	return bpm, key
}

// minKeyConfidence is how sure the measure of a key must be to be given to the engine: the keys it found with 0.8 or more were
// right in the songs tried, and the doubtful ones are better left to the engine.
const minKeyConfidence = 0.5

// measureKey reads the start of the file and estimates its key; "" when ffmpeg cannot read it or the key is not clear: a measure
// never fails a song.
func measureKey(ctx context.Context, r runner.CommandRunner, rel string) string {
	raw, err := r.Run(ctx, "ffmpeg", []string{"-v", "error", "-t", fmt.Sprint(measureSeconds), "-i", rel, "-vn", "-ac", "1", "-ar", fmt.Sprint(audiomeasure.Rate), "-f", "f32le", "-"})
	if err != nil || len(raw) < 4*audiomeasure.Rate {
		return ""
	}
	samples := make([]float32, len(raw)/4)
	for i := range samples {
		samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	res := audiomeasure.Measure(samples)
	if res.Key == nil || res.KeyConfidence < minKeyConfidence {
		return ""
	}
	return *res.Key
}
