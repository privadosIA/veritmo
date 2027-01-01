package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"veritmo/internal/music/diffrhythm2"
	"veritmo/internal/music/heartmula"
	"veritmo/internal/music/music"
	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/musicsvc"
	"veritmo/internal/platform/runner"
	"veritmo/internal/platform/sched"
	"veritmo/internal/platform/settings"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
)

// runMusic drives the music-mode pipeline: per track, compose (only when the
// track uses the language model) → synth (one engine run per variant) →
// export, then the global manifest write. It returns the manifest path for
// the pipeline_end event. base is the project directory for Go-side file
// access; engine arguments, cache entries and event artifacts stay
// project-relative.
func runMusic(ctx context.Context, cfg *config.Config, emitter *events.Emitter, execRunner runner.CommandRunner, manifest *cache.Manifest, onlyFilter cache.OnlyFilter, force bool, env []string, rng func() int64, base string, gpus []string, budget *sched.Budget, noStart bool, services *musicsvc.ServiceHost) (string, error) {
	exportDir := cfg.ExportDir()
	ws := music.Workspace{Base: base}
	m := cfg.Defaults.Music
	modelsDir := m.ResolvedModelsDir()
	format := m.ResolvedOutputFormat()
	synthModel, lmModel := m.ResolvedSynth(), m.ResolvedLM()
	adaptersDir := m.AdaptersDir()
	encoder := music.FindSupport(ws, modelsDir, config.MusicTextEncoderGlob)
	vae := music.FindSupport(ws, modelsDir, config.MusicVAEGlob)
	heartMuLa := m.UsesService() // HeartMuLa or DiffRhythm2: a service in a container with its own weights
	audioCpp := m.UsesAudioCpp() // ACE Music, YuE2 or Stable Audio 3: audiocpp_cli, one process per song, with weights of their own
	if audioCpp {
		synthModel, lmModel, encoder, vae = "", "", "", "" // the model file is picked per track, by its length
	}
	preferGPU := ""
	if heartMuLa {
		// The service has its own weights: none of ACE-Step's models are part of these songs.
		synthModel, lmModel, encoder, vae = serviceSynthModel(m), "", "", ""
		preferGPU = heartMulaPrefer(gpus)
		gpus, budget = heartMulaGPU(gpus), nil
	}

	// The engine is built only when a song has to be made: a run whose tracks are all songs the person brought copies them and starts nothing.
	var engine music.Engine
	if runNeedsMusicEngine(cfg, onlyFilter) {
		engine = newMusicEngine(cfg, execRunner, base, preferGPU, noStart, services)
		defer func() { _ = engine.Close() }()
		if engine.Resident() {
			budget = nil // a resident server holds its memory for the whole run: nothing to reserve per phase
		}
	}
	// The parts of the songs of another generator are made by ACE-Step, with an engine of their own.
	var partEngine music.Engine
	if (heartMuLa || audioCpp) && runMakesParts(cfg, onlyFilter) {
		partEngine = newACEEngine(cfg.ForTrack(config.Track{PartOf: "song"}), execRunner, base)
		defer func() { _ = partEngine.Close() }()
	}
	st := &runState{emitter: emitter, manifest: manifest, budget: budget}
	// Each engine program is its own process, so the language model and the
	// synthesis model are reserved separately.
	composeBytes := sched.Estimate(modelBytes(base, filepath.Join(modelsDir, lmModel)))
	synthModelBytes := modelBytes(base, filepath.Join(modelsDir, synthModel), filepath.Join(modelsDir, encoder), filepath.Join(modelsDir, vae))

	// Random seeds are drawn in project order before any track starts, so
	// the same random source gives the same seeds however the tracks are
	// scheduled.
	seedsBy := make([][]int64, len(cfg.Tracks))
	for i, t := range cfg.Tracks {
		if onlyFilter.ShouldProcess(t.ID) && t.NeedsEngine() {
			seedsBy[i] = music.VariantSeeds(t, t.EffectiveVariants(), rng)
		}
	}
	entriesBy := make([][]export.MusicEntry, len(cfg.Tracks))
	knownChecks := previousChecks(base, exportDir)

	// A track that reads a song made in this run (a part of a song, change add-song-parts) waits for it.
	gate := newSongGate(cfg, onlyFilter)
	err := runItems(ctx, len(cfg.Tracks), gpus, env, func(ctx context.Context, idx int, env []string) (err error) {
		track := cfg.Tracks[idx]
		if !onlyFilter.ShouldProcess(track.ID) {
			return nil
		}
		gate.begin(track.ID)
		defer func() { gate.finish(track.ID, err == nil) }()
		if dep := gate.wait(ctx, cfg, track, idx); dep != "" {
			msg := fmt.Sprintf("the song %q did not finish, so %q cannot be made from it", dep, track.ID)
			emitter.Error(track.ID, msg)
			return fmt.Errorf("%s", msg)
		}
		if track.IsOwn() {
			entry, err := exportOwnSong(ctx, execRunner, emitter, ws, cfg, track, knownChecks, func(msg string) error { return st.fail(track.ID, msg) })
			if err != nil {
				return err
			}
			entriesBy[idx] = append(entriesBy[idx], entry)
			return nil
		}
		if track.Task == config.TaskSeparate { // cut out of the song by demucs: no engine
			entry, err := separatePart(ctx, st, cfg, execRunner, emitter, base, manifest, track, force)
			if errors.Is(err, errAbsentPart) {
				return nil
			}
			if err != nil {
				return st.fail(track.ID, fmt.Sprintf("separate failed: %v", err), err)
			}
			entriesBy[idx] = append(entriesBy[idx], entry)
			return nil
		}
		// The part of a song has its own settings (ACE-Step with a model that extracts), whatever made the song: from here the run reads those.
		cfg, m, engine := cfg, m, engine
		synthModel, lmModel, vae, synthModelBytes, composeBytes := synthModel, lmModel, vae, synthModelBytes, composeBytes
		heartMuLa, audioCpp := heartMuLa, audioCpp
		if tcfg := cfg.ForTrack(track); tcfg != cfg {
			if partEngine != nil {
				engine, heartMuLa, audioCpp = partEngine, false, false
			}
			cfg, m = tcfg, tcfg.Defaults.Music
			synthModel, lmModel = m.ResolvedSynth(), m.ResolvedLM()
			partEncoder := music.FindSupport(ws, modelsDir, config.MusicTextEncoderGlob)
			vae = music.FindSupport(ws, modelsDir, config.MusicVAEGlob)
			composeBytes = sched.Estimate(modelBytes(base, filepath.Join(modelsDir, lmModel)))
			synthModelBytes = modelBytes(base, filepath.Join(modelsDir, synthModel), filepath.Join(modelsDir, partEncoder), filepath.Join(modelsDir, vae))
		}
		n := track.EffectiveVariants()
		// The variants a run makes: all of them, or only the best take of a track that keeps just that one (the others were deleted on purpose).
		var wanted []int
		for i := 0; i < n; i++ {
			if track.Wants(i) {
				wanted = append(wanted, i)
			}
		}
		last := wanted[len(wanted)-1]
		useLM := track.EffectiveUseLM() && !heartMuLa && !audioCpp
		if heartMuLa && track.Tags == "" {
			return st.fail(track.ID, fmt.Sprintf("synth failed: the %s generator needs tags (style words such as piano,happy): write them in the track", m.ResolvedGenerator()))
		}
		if m.UsesDiffRhythm2() {
			if lang := dr2Language(m, track); lang != "en" {
				return st.fail(track.ID, fmt.Sprintf("synth failed: the diffrhythm2 generator reads English lyrics only, and these look %s: use another generator for this track", lang))
			}
		}

		keys := make([]string, n)
		reqs := make([]music.Request, n)
		composePaths := make([]string, n)
		audioPaths := make([]string, n)
		enriched := make([][]byte, n)
		trackModel, trackModelBytes := synthModel, synthModelBytes
		if audioCpp {
			var err error
			if trackModel, trackModelBytes, err = audioCppModelOf(ws, base, m, track); err != nil {
				return st.fail(track.ID, fmt.Sprintf("synth failed: %v", err), err)
			}
		}
		// A track with a task reads a song: a file, a song or a mix of the project (a mix is rendered first), whose tempo and key an
		// add or a complete is played in.
		prep, err := PrepareTask(ctx, execRunner, cfg, base, track, true)
		if err != nil {
			return st.fail(track.ID, fmt.Sprintf("synth failed: %v", err), err)
		}
		for _, i := range wanted {
			keys[i] = cache.VariantKey(track.ID, n, i)
			reqs[i] = music.BuildRequest(cfg, track, seedsBy[idx][i])
			prep.Apply(&reqs[i], track)
			if audioCpp {
				reqs[i].SynthModel = trackModel
			}
			composePaths[i], audioPaths[i] = cache.MusicPaths(keys[i], format)
		}

		// Phase: compose (only for tracks that use the language model).
		if useLM {
			hashes := make([]string, n)
			miss := make([]bool, n)
			anyMiss := false
			for _, i := range wanted {
				hashes[i] = cache.ComposeHash(ComposeParamsOf(reqs[i], track))
				st.mu.Lock()
				miss[i] = !cache.DecideCompose(manifest, base, keys[i], hashes[i], force)
				if miss[i] && !force {
					if src, ok := cache.FindCompose(manifest, base, hashes[i]); ok && src != composePaths[i] && export.CopyFile(ws.Path(src), ws.Path(composePaths[i])) == nil {
						e := manifest.Scenes[keys[i]]
						e.ComposeHash, e.ComposePath = hashes[i], composePaths[i]
						manifest.UpdateEntry(keys[i], e)
						miss[i] = false
					}
				}
				st.mu.Unlock()
				anyMiss = anyMiss || miss[i]
			}
			if !anyMiss {
				emitter.Skipped(track.ID, "compose")
			} else {
				release, err := st.reserve(ctx, composeBytes)
				if err != nil {
					return err
				}
				emitter.PhaseStart(track.ID, "compose")
				for _, i := range wanted {
					if !miss[i] {
						continue
					}
					out, err := engine.Compose(ctx, ws, modelsDir, cache.MusicWorkDir(keys[i]), reqs[i], env)
					if err == nil {
						err = writeFileIn(ws, composePaths[i], out)
					}
					if err != nil {
						release()
						return st.fail(track.ID, fmt.Sprintf("compose failed: %v", err), err)
					}
					st.mu.Lock()
					e := manifest.Scenes[keys[i]]
					e.ComposeHash, e.ComposePath = hashes[i], composePaths[i]
					manifest.UpdateEntry(keys[i], e)
					st.mu.Unlock()
				}
				release()
				emitter.PhaseEnd(track.ID, "compose", composePaths[last])
			}
			for _, i := range wanted {
				b, err := os.ReadFile(ws.Path(composePaths[i]))
				if err != nil {
					return st.fail(track.ID, fmt.Sprintf("compose failed: cannot read %s: %v", composePaths[i], err), err)
				}
				enriched[i] = b
			}
		}

		// Phase: synth. The request is the enriched one (with the current
		// synthesis settings on top) or, without the language model, the
		// track's own request; its content is what the cache hashes.
		synthReqs := make([][]byte, n)
		hashes := make([]string, n)
		miss := make([]bool, n)
		anyMiss := false
		for _, i := range wanted {
			b, err := music.SynthRequest(enriched[i], reqs[i])
			if err != nil {
				return st.fail(track.ID, fmt.Sprintf("synth failed: %v", err), err)
			}
			synthReqs[i] = b
			sp, err := SynthParamsOf(ws, adaptersDir, track, reqs[i], b, trackModel, vae, prep.Src)
			if err != nil {
				return st.fail(track.ID, fmt.Sprintf("synth failed: %v", err), err)
			}
			hashes[i] = cache.SynthHash(sp)
			st.mu.Lock()
			miss[i] = !cache.DecideSynth(manifest, base, keys[i], hashes[i], force)
			if miss[i] && !force {
				// The same song under another key (the variant kept from several): reuse it, as the
				// engine may not give the same song twice and the one chosen is the one to keep.
				if src, ok := cache.FindSynth(manifest, base, hashes[i]); ok && src != audioPaths[i] && export.CopyFile(ws.Path(src), ws.Path(audioPaths[i])) == nil {
					e := manifest.Scenes[keys[i]]
					e.SynthHash, e.AudioPath = hashes[i], audioPaths[i]
					manifest.UpdateEntry(keys[i], e)
					miss[i] = false
				}
			}
			st.mu.Unlock()
			anyMiss = anyMiss || miss[i]
		}
		if !anyMiss {
			emitter.Skipped(track.ID, "synth")
		} else {
			// The adapter, if any, is merged into the model in memory before it is
			// loaded: it counts towards what the process needs.
			synthBytes := sched.Estimate(trackModelBytes + music.AdapterBytes(ws, adaptersDir, reqs[0].Adapter))
			release, err := st.reserve(ctx, synthBytes)
			if err != nil {
				return err
			}
			emitter.PhaseStart(track.ID, "synth")
			for _, i := range wanted {
				if !miss[i] {
					continue
				}
				useAdapters := ""
				if reqs[i].Adapter != "" {
					useAdapters = adaptersDir
				}
				if err := synthAudio(ctx, engine, execRunner, ws, modelsDir, useAdapters, cache.MusicWorkDir(keys[i]), synthReqs[i], format, m.MP3BitrateOrDefault(), audioPaths[i], env, prep.Src); err != nil {
					release()
					return st.fail(track.ID, fmt.Sprintf("synth failed: %v", err), err)
				}
				st.mu.Lock()
				e := manifest.Scenes[keys[i]]
				e.SynthHash, e.AudioPath = hashes[i], audioPaths[i]
				manifest.UpdateEntry(keys[i], e)
				st.mu.Unlock()
			}
			release()
			emitter.PhaseEnd(track.ID, "synth", audioPaths[last])
		}

		// Cover: a picture for the song, made from its style or the track's own, which goes into the
		// tags of the mp3 and next to it in out/<project>/. Its failure never fails the song.
		coverRel := ""
		switch cfg.CoverMode(track) {
		case config.CoverAuto:
			coverRel = ensureCover(ctx, st, cfg, track, force, execRunner, emitter, env, base)
		case "file":
			coverRel = path.Join(config.SourcesSubdir, track.Cover)
		}
		coverFile := ""
		if coverRel != "" {
			coverFile = coverExportName(exportDir, track.ID)
			if ext := filepath.Ext(coverRel); ext != ".png" {
				coverFile = strings.TrimSuffix(coverFile, ".png") + ext
			}
			if err := export.CopyFile(ws.Path(coverRel), ws.Path(coverFile)); err != nil {
				emitter.WarnAs(track.ID, warnCoverSkipped, detail(err), fmt.Sprintf("cover not exported: %v", err))
				coverFile = ""
			}
		}

		// Phase: export (copy this track's audio into out/<project>/).
		emitter.PhaseStart(track.ID, "export")
		for _, i := range wanted {
			res, err := music.ParseResolved(synthReqs[i])
			if err != nil {
				return st.fail(track.ID, fmt.Sprintf("export failed: %v", err), err)
			}
			params, err := music.Params(synthReqs[i])
			if err != nil {
				return st.fail(track.ID, fmt.Sprintf("export failed: %v", err), err)
			}
			seconds, _ := music.AudioSeconds(ws.Path(audioPaths[i]), format, m.MP3BitrateOrDefault())
			file := path.Join(exportDir, config.VariantAudioName(track.ID, n, i, format))
			if err := export.CopyFile(ws.Path(audioPaths[i]), ws.Path(file)); err != nil {
				return st.fail(track.ID, fmt.Sprintf("export failed: %v", err), err)
			}
			// The score a yue2 song planned (cot full or melody) is kept beside the cached song: it goes out next to the song and the manifest names it.
			scoreFile := ""
			if audioCpp {
				if _, err := os.Stat(ws.Path(music.ScorePathOf(audioPaths[i]))); err == nil {
					scoreFile = music.ScorePathOf(file)
					if err := export.CopyFile(ws.Path(music.ScorePathOf(audioPaths[i])), ws.Path(scoreFile)); err != nil {
						emitter.Warn(track.ID, fmt.Sprintf("score not exported: %v", err))
						scoreFile = ""
					}
				}
			}
			var loudFrom, loudGain *float64
			if m != nil && m.LoudnessLUFS != nil {
				target := m.LoudnessLUFS
				from, gain, err := music.Normalize(ctx, execRunner, ws, file, format, m.MP3BitrateOrDefault(), *target)
				if err != nil {
					emitter.WarnAs(track.ID, warnLoudnessNotEvened, detail(err), fmt.Sprintf("loudness not evened: %v", err))
				} else if gain != 0 {
					from, gain = math.Round(from*10)/10, math.Round(gain*10)/10
					loudFrom, loudGain = &from, &gain
				}
			}
			title := track.DisplayTitle()
			if n > 1 {
				title = fmt.Sprintf("%s (v%d)", title, i+1)
			}
			if format == config.MusicFormatMP3 {
				tagSong(emitter, ws, track.ID, file, coverRel, music.Tags{
					Title: title, Artist: artistOf(cfg), Album: cfg.Project, Comment: res.Caption, Lyrics: res.Lyrics, Track: idx + 1,
				})
			}
			entry := export.MusicEntry{
				TrackID:         track.ID,
				Variant:         i,
				EffectiveSeed:   seedsBy[idx][i],
				UseLM:           useLM,
				Caption:         res.Caption,
				LyricsSung:      res.Lyrics,
				Instrumental:    track.Instrumental,
				BPM:             res.BPM,
				DurationSeconds: res.Duration,
				AudioSeconds:    seconds,
				KeyScale:        res.KeyScale,
				TimeSignature:   res.TimeSignature,
				VocalLanguage:   res.VocalLanguage,
				SynthModel:      trackModel,
				Params:          params,
				File:            file,
				Title:           title,
				Cover:           coverFile,
				Score:           scoreFile,
				LoudnessFrom:    loudFrom,
				LoudnessGain:    loudGain,
			}
			if track.Task != "" {
				entry.Task, entry.Source = track.Task, track.Source
				entry.Part, entry.Parts = track.Part, track.Parts
				entry.Stem, entry.PartOf, entry.PartRaw = track.Stem, track.PartOf, track.PartRaw
				if prep.Src != nil && prep.Src.Path != "" {
					entry.SourceSHA, _ = cache.FileSHA256(ws.Path(prep.Src.Path))
				}
			}
			if track.Task == config.TaskAdd && track.PartOf != "" && !track.PartRaw {
				if old, ok := previousEntry(base, exportDir, track.ID); ok && !anyMiss && old.SynthSHA256 != "" {
					entry.Warning = old.Warning // the same take as last time: judged then
				} else {
					warning, err := checkNewTake(ctx, st, execRunner, emitter, cfg, base, track, file)
					if err != nil {
						_ = os.Remove(ws.Path(file))
						return st.fail(track.ID, fmt.Sprintf("synth failed: %v", err), err)
					}
					entry.Warning = warning
				}
			}
			entry.Reference = track.Reference
			if !track.Instrumental {
				entry.LyricsRequested = track.Lyrics
			}
			if useLM {
				entry.LMSeed = res.LMSeed
				entry.LMModel = lmModel
			}
			stampSong(ctx, execRunner, emitter, cfg, track, entry, base)
			if sum, err := cache.FileSHA256(ws.Path(file)); err == nil {
				entry.SHA256 = sum
			}
			if sum, err := cache.FileSHA256(ws.Path(audioPaths[i])); err == nil {
				entry.SynthSHA256 = sum
			}
			target := res.Duration
			if heartMuLa {
				target = 0 // the duration asked for is the longest a HeartMuLa song may be, not its length
			}
			entry.Check = checkSong(ctx, execRunner, emitter, knownChecks, track.ID, file, entry.SHA256, target, seconds)
			entriesBy[idx] = append(entriesBy[idx], entry)
		}
		emitter.PhaseEnd(track.ID, "export", entriesBy[idx][len(entriesBy[idx])-1].File)
		return nil
	})
	if err != nil {
		// What did finish is listed: a cancelled or failed run keeps the songs and parts it made.
		keepFinished(base, exportDir, cfg, manifest, entriesBy)
		// The tracks that were not even started because a song they read failed say so, so each part reads as failed.
		for _, u := range gate.unreached(cfg) {
			emitter.Error(u[0], fmt.Sprintf("the song %q did not finish, so %q cannot be made from it", u[1], u[0]))
		}
		return "", st.runError(err)
	}

	// Assemble in project order, whatever order the tracks finished in. A run
	// restricted to one track keeps the other tracks' entries from the
	// previous manifest, so regenerating one song does not make the rest of the
	// project disappear from it.
	previous := previousMusicEntries(base, exportDir, onlyFilter)
	var entries []export.MusicEntry
	for idx, track := range cfg.Tracks {
		if onlyFilter.ShouldProcess(track.ID) {
			entries = append(entries, entriesBy[idx]...)
		} else {
			entries = append(entries, keptEntries(base, previous[track.ID])...)
		}
	}

	if err := cache.SaveManifest(joinDir(base, cache.ManifestPath()), manifest); err != nil {
		emitter.Warn("_global", fmt.Sprintf("cannot save cache manifest: %v", err))
	}

	// The mixes read the songs the tracks just exported.
	var mixEntries []export.MixEntry
	var mixErr error
	if len(cfg.Mixes) > 0 {
		mixEntries, mixErr = runMixes(ctx, cfg, emitter, execRunner, base, onlyFilter, force, previousMixEntries(base, exportDir))
		if mixErr != nil && ctx.Err() != nil {
			return "", mixErr
		}
	}

	// Global export step: the mandatory manifest.json.
	emitter.PhaseStart("_global", "export")
	if err := export.RejectCollisions(entries); err != nil {
		return "", fail(emitter, "_global", err.Error(), err)
	}
	manifestPath := path.Join(exportDir, "manifest.json")
	if err := os.MkdirAll(joinDir(base, exportDir), 0o755); err != nil {
		return "", fail(emitter, "_global", fmt.Sprintf("export failed: %v", err), err)
	}
	removeSupersededSongs(base, manifestPath, cfg, entries, onlyFilter)
	mm := export.MusicManifest{
		Project:     cfg.Project,
		Mode:        string(config.ModeMusic),
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Tracks:      entries,
		Mixes:       mixEntries,
	}
	if err := export.WriteMusicManifest(joinDir(base, manifestPath), mm); err != nil {
		return "", fail(emitter, "_global", fmt.Sprintf("export failed: %v", err), err)
	}
	emitter.PhaseEnd("_global", "export", manifestPath)
	if mixErr != nil {
		return "", mixErr
	}
	return manifestPath, nil
}

// previousEntry is what the last run listed for a track.
func previousEntry(base, exportDir, track string) (export.MusicEntry, bool) {
	mm, err := export.ReadMusicManifest(joinDir(base, path.Join(exportDir, "manifest.json")))
	if err == nil {
		for _, e := range mm.Tracks {
			if e.TrackID == track {
				return e, true
			}
		}
	}
	return export.MusicEntry{}, false
}

// runNeedsMusicEngine reports whether a run has any song to make: a track it processes that is not one the person brought.
func runNeedsMusicEngine(cfg *config.Config, only cache.OnlyFilter) bool {
	for _, t := range cfg.Tracks {
		if only.ShouldProcess(t.ID) && t.NeedsEngine() {
			return true
		}
	}
	return false
}

// keepFinished writes what a run that did not end well made: its entries join those of the manifest, which keeps the rest.
func keepFinished(base, exportDir string, cfg *config.Config, manifest *cache.Manifest, entriesBy [][]export.MusicEntry) {
	_ = cache.SaveManifest(joinDir(base, cache.ManifestPath()), manifest)
	if !slices.ContainsFunc(entriesBy, func(e []export.MusicEntry) bool { return len(e) > 0 }) {
		return
	}
	manifestPath := joinDir(base, path.Join(exportDir, "manifest.json"))
	old, err := export.ReadMusicManifest(manifestPath)
	if err != nil {
		old = export.MusicManifest{Project: cfg.Project, Mode: string(config.ModeMusic)}
	}
	byTrack := map[string][]export.MusicEntry{}
	for _, e := range old.Tracks {
		byTrack[e.TrackID] = append(byTrack[e.TrackID], e)
	}
	var entries []export.MusicEntry
	for idx, track := range cfg.Tracks {
		if len(entriesBy[idx]) > 0 {
			entries = append(entries, entriesBy[idx]...)
		} else {
			entries = append(entries, keptEntries(base, byTrack[track.ID])...)
		}
	}
	old.Tracks, old.GeneratedAt = entries, time.Now().UTC().Format(time.RFC3339)
	if err := os.MkdirAll(joinDir(base, exportDir), 0o755); err == nil {
		_ = export.WriteMusicManifest(manifestPath, old)
	}
}

// runMakesParts reports whether a run has the part of a song to make.
func runMakesParts(cfg *config.Config, only cache.OnlyFilter) bool {
	for _, t := range cfg.Tracks {
		if t.PartOf != "" && t.NeedsEngine() && only.ShouldProcess(t.ID) {
			return true
		}
	}
	return false
}

// SynthParamsOf builds the synth cache-key inputs of one variant: the request
// handed to the program, the model files, the adapter's size and, for a task,
// the content of the source song. The cache report uses it too, so what the
// report calls a hit is what a run would reuse.
func SynthParamsOf(ws music.Workspace, adaptersDir string, t config.Track, req music.Request, synthReq []byte, synthModel, vae string, src *music.SourceAudio) (cache.SynthParams, error) {
	p := cache.SynthParams{Request: synthReq, SynthModel: synthModel, VAE: vae, AdapterBytes: music.AdapterBytes(ws, adaptersDir, req.Adapter)}
	if src != nil {
		if src.Path != "" {
			sha, err := cache.FileSHA256(ws.Path(src.Path))
			if err != nil {
				return p, fmt.Errorf("cannot read the source %s: %w", t.Source, err)
			}
			p.SourceSHA = sha
		}
		// A close cover's reference is its source: already covered by SourceSHA.
		if src.Ref != "" && src.Ref != src.Path {
			sha, err := cache.FileSHA256(ws.Path(src.Ref))
			if err != nil {
				return p, fmt.Errorf("cannot read the reference %s: %w", t.Reference, err)
			}
			p.RefSHA = sha
		}
	}
	return p, nil
}

// serverStartHook replaces how the server engine launches ace-server; only
// tests set it.
var serverStartHook func(ctx context.Context, o music.StartOptions) (*music.Process, error)

// newMusicEngine returns the engine the project asks for: the programs, or an
// ace-server started for this run. The caller closes it.
func newMusicEngine(cfg *config.Config, execRunner runner.CommandRunner, base, preferGPU string, noStart bool, services *musicsvc.ServiceHost) music.Engine {
	m := cfg.Defaults.Music
	switch {
	case m.UsesHeartMuLa():
		return newHeartMulaEngine(cfg, execRunner, base, preferGPU, noStart, services)
	case m.UsesDiffRhythm2():
		return newDiffRhythm2Engine(cfg, execRunner, base, preferGPU, noStart, services)
	case m.UsesAudioCpp():
		return music.AudioCppEngine{Runner: execRunner}
	}
	return newACEEngine(cfg, execRunner, base)
}

// newACEEngine returns the ACE-Step engine the project asks for: the programs, or an ace-server started for this
// run. The soundtrack of a video project always uses it.
func newACEEngine(cfg *config.Config, execRunner runner.CommandRunner, base string) music.Engine {
	m := cfg.Defaults.Music
	if m.ResolvedEngine() == config.EngineServer {
		return music.NewServerEngine(music.ServerOptions{
			ModelsDir:   m.ResolvedModelsDir(),
			AdaptersDir: m.AdaptersDir(),
			KeepLoaded:  m.ResolvedKeepLoaded(),
			Dir:         base,
			Start:       serverStartHook,
		})
	}
	return music.ProgramEngine{Runner: execRunner}
}

// ComposeParamsOf builds the compose cache-key inputs for one variant: what
// the language model is given, and nothing about the synthesis.
func ComposeParamsOf(req music.Request, t config.Track) cache.ComposeParams {
	p := cache.ComposeParams{
		Caption:          req.Caption,
		Lyrics:           req.Lyrics,
		Instrumental:     t.Instrumental,
		BPM:              req.BPM,
		Duration:         req.Duration,
		KeyScale:         req.KeyScale,
		TimeSignature:    req.TimeSignature,
		VocalLanguage:    req.VocalLanguage,
		LMNegativePrompt: req.LMNegativePrompt,
		LMModel:          req.LMModel,
	}
	if req.Seed != nil {
		p.Seed = *req.Seed
	}
	p.LMTemperature = fmtFloat(req.LMTemperature)
	p.LMCfgScale = fmtFloat(req.LMCfgScale)
	p.LMTopP = fmtFloat(req.LMTopP)
	if req.LMTopK != nil {
		p.LMTopK = strconv.Itoa(*req.LMTopK)
	}
	return p
}

func fmtFloat(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'g', -1, 64)
}

// writeFileIn writes data to a project-relative path, creating its directory.
func writeFileIn(ws music.Workspace, rel string, data []byte) error {
	p := ws.Path(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// previousMusicEntries reads the entries of the existing manifest, by track,
// when the run is restricted to one track. Without --only, or when the old
// manifest cannot be read or is not a music one, there is nothing to keep:
// an old file never fails a run.
func previousMusicEntries(base, exportDir string, only cache.OnlyFilter) map[string][]export.MusicEntry {
	if !only.Active() {
		return nil
	}
	m, err := export.ReadMusicManifest(joinDir(base, path.Join(exportDir, "manifest.json")))
	if err != nil {
		return nil
	}
	byTrack := make(map[string][]export.MusicEntry)
	for _, e := range m.Tracks {
		byTrack[e.TrackID] = append(byTrack[e.TrackID], e)
	}
	return byTrack
}

// removeSupersededSongs deletes the songs the previous manifest lists for a
// track this run produced again that the run no longer produces (a track that
// went from three variants to one leaves its a_v1..a_v3 behind). Only files
// the manifest says belong to that track are touched, never one another entry
// now uses, and a failure to delete is not an error.
func removeSupersededSongs(base, manifestPath string, cfg *config.Config, entries []export.MusicEntry, only cache.OnlyFilter) {
	old, err := export.ReadMusicManifest(joinDir(base, manifestPath))
	if err != nil {
		return
	}
	current := make(map[string]bool, len(entries))
	for _, e := range entries {
		current[filepath.Clean(e.File)] = true
	}
	inProject := make(map[string]bool, len(cfg.Tracks))
	for _, t := range cfg.Tracks {
		inProject[t.ID] = true
	}
	for _, e := range old.Tracks {
		if !inProject[e.TrackID] || !only.ShouldProcess(e.TrackID) || current[filepath.Clean(e.File)] {
			continue
		}
		_ = os.Remove(joinDir(base, e.File))
	}
}

// previousMixEntries returns the mixes of the previous manifest, which is
// what an unchanged mix is compared with; nothing when there is none.
func previousMixEntries(base, exportDir string) []export.MixEntry {
	m, err := export.ReadMusicManifest(joinDir(base, path.Join(exportDir, "manifest.json")))
	if err != nil {
		return nil
	}
	return m.Mixes
}

// keptEntries returns the old entries of a track still in the project whose
// audio is still on disk, in variant order: anything else would claim songs
// that are gone.
func keptEntries(base string, old []export.MusicEntry) []export.MusicEntry {
	var kept []export.MusicEntry
	for _, e := range old {
		if fi, err := os.Stat(joinDir(base, e.File)); err == nil && fi.Mode().IsRegular() {
			kept = append(kept, e)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].Variant < kept[j].Variant })
	return kept
}

// synthAudio runs the engine for one variant. For an MP3 it asks the engine
// for a WAV and encodes it here behind a peak limiter: the engine's own MP3
// output overshoots full scale and crackles on playback.
func synthAudio(ctx context.Context, engine music.Engine, r runner.CommandRunner, ws music.Workspace, modelsDir, adaptersDir, workDir string, request []byte, format string, bitrate int, dst string, env []string, src *music.SourceAudio) error {
	if format != config.MusicFormatMP3 {
		return engine.Synth(ctx, ws, modelsDir, adaptersDir, workDir, request, format, dst, env, src)
	}
	doc := map[string]any{}
	if err := json.Unmarshal(request, &doc); err != nil {
		return err
	}
	doc["output_format"] = music.EngineFormat(config.MusicFormatWAV)
	delete(doc, "mp3_bitrate")
	wavReq, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	wav := dst + ".wav"
	if err := engine.Synth(ctx, ws, modelsDir, adaptersDir, workDir, wavReq, config.MusicFormatWAV, wav, env, src); err != nil {
		return err
	}
	return music.EncodeMP3(ctx, r, ws, wav, dst, bitrate)
}

// artistOf is the artist of the tags: the project's setting, or the project's name.
func artistOf(cfg *config.Config) string {
	if m := cfg.Defaults.Music; m != nil && strings.TrimSpace(m.Artist) != "" {
		return strings.TrimSpace(m.Artist)
	}
	return cfg.Project
}

// tagSong writes the tags and the cover into the exported mp3 (the audio bytes are not touched). When it cannot,
// the song stays as it was exported and a warning says so.
func tagSong(emitter *events.Emitter, ws music.Workspace, trackID, file, coverRel string, tags music.Tags) {
	if coverRel != "" {
		if data, err := os.ReadFile(ws.Path(coverRel)); err == nil {
			tags.Cover, tags.CoverMIME = data, coverMIME(coverRel)
		} else {
			emitter.WarnAs(trackID, warnCoverSkipped, detail(err), fmt.Sprintf("cover not embedded: %v", err))
		}
	}
	mp3, err := os.ReadFile(ws.Path(file))
	if err == nil {
		err = os.WriteFile(ws.Path(file), music.WithID3(mp3, tags), 0o644)
	}
	if err != nil {
		emitter.Warn(trackID, fmt.Sprintf("tags not written: %v", err))
	}
}

func coverMIME(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	}
	return "image/png"
}

// previousChecks maps "file|sha256" of the songs in the previous manifest to
// their checks, so a song that did not change is not measured again.
func previousChecks(base, exportDir string) map[string]*export.MusicCheck {
	m, err := export.ReadMusicManifest(joinDir(base, path.Join(exportDir, "manifest.json")))
	if err != nil {
		return nil
	}
	known := make(map[string]*export.MusicCheck)
	for _, e := range m.Tracks {
		if e.Check != nil && e.SHA256 != "" {
			known[e.File+"|"+e.SHA256] = e.Check
		}
	}
	return known
}

// checkSong measures the exported song and warns about what is wrong with it
// (clipping, long silences, too quiet or too loud, wrong length). It never
// fails the run: without ffmpeg, or when it measures nothing, the song simply
// has no check in the manifest. A song identical to the one in the previous
// manifest keeps that check without running ffmpeg.
func checkSong(ctx context.Context, r runner.CommandRunner, emitter *events.Emitter, known map[string]*export.MusicCheck, trackID, file, sha string, target, seconds float64) *export.MusicCheck {
	c := known[file+"|"+sha]
	if c == nil || sha == "" {
		a := music.Analyze(ctx, r, file, seconds)
		if a.PeakDB == nil && a.LUFS == nil {
			return nil
		}
		c = &export.MusicCheck{PeakDB: a.PeakDB, LUFS: a.LUFS}
		for _, i := range music.Check(a, target, seconds) {
			c.Issues = append(c.Issues, export.MusicIssue{Code: i.Code, Detail: i.Detail})
		}
	}
	for _, i := range c.Issues {
		emitter.Warn(trackID, fmt.Sprintf("%s: %s", filepath.Base(file), i.Detail))
	}
	return c
}

// heartMulaGPU: the songs of the HeartMuLa service are made one at a time, on the card the container is given, so
// the tracks are not spread over several cards.
func heartMulaGPU(gpus []string) []string { return nil }

// heartMulaPrefer is the card the run asked for, when it asked for exactly one.
func heartMulaPrefer(gpus []string) string { // also the card DiffRhythm2 is given
	if len(gpus) == 1 {
		return gpus[0]
	}
	return ""
}

// heartMulaWeights is the folder with the weights of the service: inside the music models directory.
func heartMulaWeights(cfg *config.Config, base string) string {
	return serviceWeights(cfg, base, "heartmula")
}

// serviceWeights is the absolute folder with the weights of a generator (the name of its folder).
func serviceWeights(cfg *config.Config, base, folder string) string {
	dir := joinDir(base, filepath.Join(cfg.Defaults.Music.ResolvedModelsDir(), folder))
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	return dir
}

// serviceHook replaces how the HeartMuLa service is reached; only tests set it.
var heartMulaOpenHook func(ctx context.Context) (*heartmula.Client, error)

// newHeartMulaEngine makes songs with the service: the one on another machine when its address is saved in the
// settings, the container on this machine otherwise.
func newHeartMulaEngine(cfg *config.Config, execRunner runner.CommandRunner, base, preferGPU string, noStart bool, services *musicsvc.ServiceHost) music.Engine {
	if heartMulaOpenHook != nil {
		return &music.HeartMulaEngine{Open: heartMulaOpenHook}
	}
	e := &heartmula.Engine{
		Local:     heartmula.Local{Runner: execRunner, Models: heartMulaWeights(cfg, base), Services: services, Backend: settings.MusicBackend("heartmula")},
		External:  heartmula.ExternalFromSettings(),
		PreferGPU: preferGPU,
		NoStart:   noStart,
	}
	return &music.HeartMulaEngine{Open: e.Open, Release: e.Close}
}

// audioCppModelOf finds the model file the audio.cpp generator runs for a track (a path under the music models directory, the folder of the
// generator first) and how many bytes it loads: the file, and for yue2 its VAE. It says what is missing when the model is not installed.
func audioCppModelOf(ws music.Workspace, base string, m *config.Music, t config.Track) (string, int64, error) {
	var files []string
	if entries, err := os.ReadDir(ws.Path(filepath.Join(m.ResolvedModelsDir(), m.AudioCppFolder()))); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				files = append(files, e.Name())
			}
		}
	}
	var seconds float64
	if t.DurationSeconds != nil {
		seconds = *t.DurationSeconds
	}
	model := m.AudioCppModel(files, seconds)
	if model == "" {
		return "", 0, fmt.Errorf("the %s generator has no model in %s: install it from the Models screen (Music tab)", m.ResolvedGenerator(), filepath.Join(m.ResolvedModelsDir(), m.AudioCppFolder()))
	}
	bytes := modelBytes(base, filepath.Join(m.ResolvedModelsDir(), model))
	if m.UsesYuE2() {
		bytes += modelBytes(base, filepath.Join(m.ResolvedModelsDir(), m.AudioCppFolder(), "yue2-vae-f16.gguf"))
	}
	return model, bytes, nil
}

// serviceSynthModel is what the songs of a generator that runs as a service record as their synthesis model.
func serviceSynthModel(m *config.Music) string {
	if m.UsesDiffRhythm2() {
		return music.DiffRhythm2SynthModel
	}
	return music.HeartMulaSynthModel
}

// dr2Language is the language of the lyrics of a track as DiffRhythm2 will read them: the one the track or the
// project names, else the one the lyrics look like (English when they say nothing).
func dr2Language(m *config.Music, t config.Track) string {
	if t.VocalLanguage != "" {
		return t.VocalLanguage
	}
	if m != nil && m.VocalLanguage != "" {
		return m.VocalLanguage
	}
	if lang := music.DetectLanguage(t.Lyrics); lang != "" {
		return lang
	}
	return "en"
}

// diffRhythm2OpenHook replaces how the DiffRhythm2 service is reached; only tests set it.
var diffRhythm2OpenHook func(ctx context.Context) (*diffrhythm2.Client, error)

// newDiffRhythm2Engine makes songs with the service: the one on another machine when its address is saved in the
// settings, the container on this machine otherwise.
func newDiffRhythm2Engine(cfg *config.Config, execRunner runner.CommandRunner, base, preferGPU string, noStart bool, services *musicsvc.ServiceHost) music.Engine {
	if diffRhythm2OpenHook != nil {
		return &music.DiffRhythm2Engine{Open: diffRhythm2OpenHook}
	}
	e := &diffrhythm2.Engine{
		Local:     diffrhythm2.Local{Runner: execRunner, Models: serviceWeights(cfg, base, "diffrhythm2"), Services: services, Backend: settings.MusicBackend("diffrhythm2")},
		External:  diffrhythm2.ExternalFromSettings(),
		PreferGPU: preferGPU,
		NoStart:   noStart,
	}
	return &music.DiffRhythm2Engine{Open: e.Open, Release: e.Close}
}
