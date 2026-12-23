package pipeline

// music_separate.go: the parts of a split are cuts of the song made by demucs (openspec add-song-parts, design D11), and the guard on every part.

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"veritmo/internal/music/music"
	"veritmo/internal/music/separate"
	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
)

// demucsDir is where the weights of demucs are and demucsBinDir where its program is; variables so a test can give its own.
var demucsDir, demucsBinDir = "models/demucs", "bin"

const (
	phaseSeparate = "separate"
	// sameSongEnvelope: a new take whose loudness over time follows the song's this closely is the song again. Measured on 2026-12-22: a real cut stays under 0.66,
	// an extract that gave the whole song back was 0.96 or more.
	sameSongEnvelope = 0.9
	// littleShare: the share of a take's energy demucs must find in the instrument that was asked for (lego gave 17 % to 100 % in the measure).
	littleShare = 0.10
	guardRate   = 8000
)

// demucsTool is the separator, with absolute paths: the programs run in the project's folder.
func demucsTool(r runner.CommandRunner) (separate.Tool, error) {
	bin, model, _, err := separate.Lookup(demucsBinDir, demucsDir)
	if err != nil {
		return separate.Tool{}, err
	}
	if bin, err = filepath.Abs(bin); err != nil {
		return separate.Tool{}, err
	}
	if model, err = filepath.Abs(model); err != nil {
		return separate.Tool{}, err
	}
	return separate.Tool{Runner: r, Binary: bin, Model: model}, nil
}

// stemsOf separates the audio of rel into the four stems, once: the result is kept by the content of the audio, so every part of a song reads the same one.
func stemsOf(ctx context.Context, st *runState, r runner.CommandRunner, base, rel string) (map[string]string, bool, error) {
	sum, err := cache.FileSHA256(joinDir(base, rel))
	if err != nil {
		return nil, false, err
	}
	st.stems.Lock()
	defer st.stems.Unlock()
	dir, err := filepath.Abs(joinDir(base, path.Join(cache.Dir, "stems", sum[:16])))
	if err != nil {
		return nil, false, err
	}
	files := separate.StemFiles(dir)
	have := true
	for _, f := range files {
		have = have && isFile(f)
	}
	if have {
		return files, false, nil
	}
	tool, err := demucsTool(r)
	if err != nil {
		return nil, false, err
	}
	partial := dir + ".partial"
	_ = os.RemoveAll(partial)
	defer func() { _ = os.RemoveAll(partial) }()
	if err := os.MkdirAll(partial, 0o755); err != nil {
		return nil, false, err
	}
	wav := filepath.Join(partial, "in.wav")
	if _, err := r.Run(ctx, "ffmpeg", []string{"-y", "-v", "error", "-i", rel, "-vn", "-ac", "2", "-ar", "44100", wav}); err != nil {
		return nil, false, fmt.Errorf("cannot read the audio to separate: %w", err)
	}
	if _, err := tool.Stems(ctx, wav, partial); err != nil {
		return nil, false, err
	}
	_ = os.Remove(wav)
	_ = os.RemoveAll(dir)
	if err := os.Rename(partial, dir); err != nil {
		return nil, false, err
	}
	return files, true, nil
}

// SeparateHash is the cache key of the part a split cuts from the audio with the hash sourceSHA; the cache report uses it too. less are the parts left out of a rest.
func SeparateHash(sourceSHA string, track config.Track, format string, bitrate int, less []string) string {
	fields := []string{"separate", sourceSHA, track.Stem, format, strconv.Itoa(bitrate)}
	for _, p := range less {
		fields = append(fields, "less:"+p)
	}
	return sum16(fields...)
}

// quietShare is the energy, against the song's, under which an extra part is not in the song (-28 dB): what was there measured -5 to -18 dB and what was not, -35 to -42.
const quietShare = 0.0015849

// AbsentFile marks, next to the exports, a part that the separation found practically nothing of. Guitar and keyboard then have no audio and their sound stays in the
// rest; the four of a split keep theirs.
func AbsentFile(cfg *config.Config, track string) string {
	return path.Join(cfg.ExportDir(), track+".absent")
}

// extraStems separates the audio of rel with the 6-source weights, once, and returns the guitar and the piano.
func extraStems(ctx context.Context, st *runState, r runner.CommandRunner, base, rel string) (map[string]string, error) {
	sum, err := cache.FileSHA256(joinDir(base, rel))
	if err != nil {
		return nil, err
	}
	st.stems.Lock()
	defer st.stems.Unlock()
	dir, err := filepath.Abs(joinDir(base, path.Join(cache.Dir, "stems", sum[:16]+"-6")))
	if err != nil {
		return nil, err
	}
	files := separate.SixStemFiles(dir)
	if isFile(files["guitar"]) && isFile(files["keyboard"]) {
		return files, nil
	}
	tool, err := demucsTool(r)
	if err != nil {
		return nil, err
	}
	six, err := separate.SixModel(demucsDir)
	if err != nil {
		return nil, err
	}
	if tool.Model, err = filepath.Abs(six); err != nil {
		return nil, err
	}
	partial := dir + ".partial"
	_ = os.RemoveAll(partial)
	defer func() { _ = os.RemoveAll(partial) }()
	if err := os.MkdirAll(partial, 0o755); err != nil {
		return nil, err
	}
	wav := filepath.Join(partial, "in.wav")
	if _, err := r.Run(ctx, "ffmpeg", []string{"-y", "-v", "error", "-i", rel, "-vn", "-ac", "2", "-ar", "44100", wav}); err != nil {
		return nil, fmt.Errorf("cannot read the audio to separate: %w", err)
	}
	if err := tool.Extra(ctx, wav, partial); err != nil {
		return nil, err
	}
	_ = os.Remove(wav)
	_ = os.RemoveAll(dir)
	if err := os.Rename(partial, dir); err != nil {
		return nil, err
	}
	return files, nil
}

// inSong says whether there is enough of a stem for it to be a part of the song. What cannot be read counts as there.
func inSong(ctx context.Context, r runner.CommandRunner, songRel, stem string) bool {
	song, errA := pcmOf(ctx, r, songRel)
	s, errB := pcmOf(ctx, r, stem)
	return errA != nil || errB != nil || energy(s) >= energy(song)*quietShare
}

// judgeQuiet leaves, or takes away, the marker of a part that is practically empty, by the same measure as guitar and keyboard. Its audio stays.
func judgeQuiet(ctx context.Context, r runner.CommandRunner, cfg *config.Config, base, songRel, audio string, track config.Track) error {
	marker := joinDir(base, AbsentFile(cfg, track.ID))
	if inSong(ctx, r, songRel, audio) {
		if err := os.Remove(marker); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		return err
	}
	return os.WriteFile(marker, nil, 0o644)
}

// encodeArgs are the ffmpeg arguments that write a part in the project's format.
func encodeArgs(format string, bitrate int, out string) []string {
	if format == config.MusicFormatMP3 {
		return []string{"-b:a", strconv.Itoa(bitrate) + "k", out}
	}
	return []string{out}
}

// combine writes the first input plus sign times each of the others, sample by sample.
func combine(ctx context.Context, r runner.CommandRunner, inputs []string, sign int, format string, bitrate int, out string) error {
	args := []string{"-y", "-v", "error"}
	for _, in := range inputs {
		args = append(args, "-i", in)
	}
	var graph, labels strings.Builder
	for i := range inputs {
		k := 1
		if i > 0 {
			k = sign
		}
		fmt.Fprintf(&graph, "[%d:a]aformat=sample_fmts=flt:sample_rates=44100:channel_layouts=stereo,aeval=%d*val(0)|%d*val(1):c=same[a%d];", i, k, k, i)
		fmt.Fprintf(&labels, "[a%d]", i)
	}
	fmt.Fprintf(&graph, "%samix=inputs=%d:normalize=0:duration=first[out]", labels.String(), len(inputs))
	args = append(args, "-filter_complex", graph.String(), "-map", "[out]")
	if _, err := r.Run(ctx, "ffmpeg", append(args, encodeArgs(format, bitrate, out)...)); err != nil {
		return fmt.Errorf("cannot write the part: %w", err)
	}
	return nil
}

// separatePart makes the track of a part of a split: its stem of the song, in the project's format, and its manifest entry.
func separatePart(ctx context.Context, st *runState, cfg *config.Config, r runner.CommandRunner, emitter *events.Emitter, base string, manifest *cache.Manifest, track config.Track, force bool) (export.MusicEntry, error) {
	var none export.MusicEntry
	ws := music.Workspace{Base: base}
	m := cfg.Defaults.Music
	format, bitrate := m.ResolvedOutputFormat(), m.MP3BitrateOrDefault()
	prep, err := PrepareTask(ctx, r, cfg, base, track, true)
	if err != nil {
		return none, err
	}
	sourceSHA, err := cache.FileSHA256(ws.Path(prep.Src.Path))
	if err != nil {
		return none, err
	}
	key := cache.VariantKey(track.ID, 1, 0)
	_, audio := cache.MusicPaths(key, format)
	less := cfg.TakenFromRest(track)
	hash := SeparateHash(sourceSHA, track, format, bitrate, less)
	absent := ws.Path(AbsentFile(cfg, track.ID))
	st.mu.Lock()
	miss := !cache.DecideSynth(manifest, base, key, hash, force)
	st.mu.Unlock()
	if !miss {
		emitter.Skipped(track.ID, phaseSeparate)
	} else {
		emitter.PhaseStart(track.ID, phaseSeparate)
		var stems map[string]string
		if track.IsExtraCut() {
			if stems, err = extraStems(ctx, st, r, base, prep.Src.Path); err != nil {
				return none, err
			}
			if !inSong(ctx, r, prep.Src.Path, stems[track.Stem]) {
				if err := markAbsent(cfg, ws.Path, track, format); err != nil {
					return none, err
				}
				emitter.Warn(track.ID, fmt.Sprintf("there is no %s in this song: its sound stays in %q", track.Stem, config.PartOther))
				emitter.PhaseEnd(track.ID, phaseSeparate, "")
				return none, errAbsentPart
			}
			_ = os.Remove(absent)
		} else if stems, _, err = stemsOf(ctx, st, r, base, prep.Src.Path); err != nil {
			return none, err
		}
		if err := os.MkdirAll(filepath.Dir(ws.Path(audio)), 0o755); err != nil {
			return none, err
		}
		inputs := []string{stems[track.Stem]}
		if len(less) > 0 {
			extra, err := extraStems(ctx, st, r, base, prep.Src.Path)
			if err != nil {
				return none, err
			}
			for _, name := range less {
				if inSong(ctx, r, prep.Src.Path, extra[name]) {
					inputs = append(inputs, extra[name])
				}
			}
		}
		if len(inputs) > 1 {
			if err := combine(ctx, r, inputs, -1, format, bitrate, audio); err != nil {
				return none, err
			}
		} else if _, err := r.Run(ctx, "ffmpeg", append([]string{"-y", "-v", "error", "-i", inputs[0], "-vn"}, encodeArgs(format, bitrate, audio)...)); err != nil {
			return none, fmt.Errorf("cannot write the part: %w", err)
		}
		// An extra part is checked against the others it was separated with; a rest with parts taken out of it is no longer a stem of demucs.
		if !track.IsExtraCut() && len(less) == 0 {
			if err := guardCut(ctx, r, base, prep.Src.Path, stems, track.Stem); err != nil {
				return none, err
			}
		}
		st.mu.Lock()
		e := manifest.Scenes[key]
		e.SynthHash, e.AudioPath = hash, audio
		manifest.UpdateEntry(key, e)
		st.mu.Unlock()
		emitter.PhaseEnd(track.ID, phaseSeparate, audio)
	}
	// The four of a split are made even when the song has hardly any of one, so that they still add up to it: the marker only says so. It is judged on a cached
	// part too, so that running a song split before this marks it.
	if !track.IsExtraCut() {
		if err := judgeQuiet(ctx, r, cfg, base, prep.Src.Path, audio, track); err != nil {
			return none, err
		}
	}
	emitter.PhaseStart(track.ID, "export")
	file := path.Join(cfg.ExportDir(), config.VariantAudioName(track.ID, 1, 0, format))
	if err := os.MkdirAll(filepath.Dir(ws.Path(file)), 0o755); err != nil {
		return none, err
	}
	if err := export.CopyFile(ws.Path(audio), ws.Path(file)); err != nil {
		return none, err
	}
	seconds, _ := music.AudioSeconds(ws.Path(audio), format, bitrate)
	entry := export.MusicEntry{
		TrackID: track.ID, Title: track.DisplayTitle(), File: file, DurationSeconds: seconds, AudioSeconds: seconds, Instrumental: track.Stem != "vocals",
		Task: track.Task, Source: track.Source, Stem: track.Stem, PartOf: track.PartOf, SourceSHA: sourceSHA, Params: map[string]any{"separator": "demucs"},
	}
	if sum, err := cache.FileSHA256(ws.Path(file)); err == nil {
		entry.SHA256, entry.SynthSHA256 = sum, sum
	}
	emitter.PhaseEnd(track.ID, "export", file)
	return entry, nil
}

// errAbsentPart is how separatePart says that the song has nothing of an extra part: the run goes on without it.
var errAbsentPart = errors.New("the part is not in the song")

// markAbsent leaves the marker of a part that is not in the song, and no audio of an earlier take of it.
func markAbsent(cfg *config.Config, full func(string) string, track config.Track, format string) error {
	_ = os.Remove(full(path.Join(cfg.ExportDir(), config.VariantAudioName(track.ID, 1, 0, format))))
	marker := full(AbsentFile(cfg, track.ID))
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		return err
	}
	return os.WriteFile(marker, nil, 0o644)
}

// PutBackInRest adds the audio of an extra part that was taken out of the song to the exported rest, so that the parts still add up to it. Nothing is done when
// either has no audio. The cached rest is left as it was, for when the part joins again.
func PutBackInRest(ctx context.Context, r runner.CommandRunner, cfg *config.Config, base, song, part string) error {
	m := cfg.Defaults.Music
	format, bitrate := m.ResolvedOutputFormat(), m.MP3BitrateOrDefault()
	var rest, gone, restTrack string
	for _, t := range cfg.PartTracks(song) {
		file := path.Join(cfg.ExportDir(), config.VariantAudioName(t.ID, 1, 0, format))
		switch {
		case t.Task != config.TaskSeparate:
		case t.Stem == config.PartOther:
			rest, restTrack = file, t.ID
		case t.IsExtraCut() && t.Stem == part: // a part added by a prompt was never in the rest
			gone = file
		}
	}
	ws := music.Workspace{Base: base}
	if rest == "" || gone == "" || !isFile(ws.Path(rest)) || !isFile(ws.Path(gone)) {
		return nil
	}
	tmp := strings.TrimSuffix(ws.Path(rest), "."+format) + ".partial." + format
	defer func() { _ = os.Remove(tmp) }()
	if err := combine(ctx, r, []string{ws.Path(rest), ws.Path(gone)}, 1, format, bitrate, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, ws.Path(rest)); err != nil {
		return err
	}
	// the rest has something again: a mark of being empty no longer holds, and the next run judges it anew
	if err := os.Remove(ws.Path(AbsentFile(cfg, restTrack))); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// pcmOf reads a file as mono samples at guardRate.
func pcmOf(ctx context.Context, r runner.CommandRunner, file string) ([]float32, error) {
	out, err := r.Run(ctx, "ffmpeg", []string{"-v", "error", "-i", file, "-vn", "-ac", "1", "-ar", strconv.Itoa(guardRate), "-f", "f32le", "-"})
	if err != nil {
		return nil, err
	}
	s := make([]float32, len(out)/4)
	for i := range s {
		s[i] = math.Float32frombits(binary.LittleEndian.Uint32(out[i*4:]))
	}
	return s, nil
}

func energy(s []float32) float64 {
	var e float64
	for _, v := range s {
		e += float64(v) * float64(v)
	}
	return e
}

// envelopeCorrelation is how alike the loudness of two sounds moves, in blocks of 50 ms: 1 is the same shape.
func envelopeCorrelation(a, b []float32) float64 {
	const block = guardRate / 20
	n := min(len(a), len(b)) / block
	if n < 2 {
		return 0
	}
	x, y := make([]float64, n), make([]float64, n)
	var mx, my float64
	for i := range n {
		x[i] = math.Sqrt(energy(a[i*block:(i+1)*block]) / block)
		y[i] = math.Sqrt(energy(b[i*block:(i+1)*block]) / block)
		mx, my = mx+x[i]/float64(n), my+y[i]/float64(n)
	}
	var num, dx, dy float64
	for i := range n {
		num += (x[i] - mx) * (y[i] - my)
		dx += (x[i] - mx) * (x[i] - mx)
		dy += (y[i] - my) * (y[i] - my)
	}
	if dx == 0 || dy == 0 {
		return 0
	}
	return num / math.Sqrt(dx*dy)
}

// isTheSongAgain: the difference with the song is 30 dB under it.
func isTheSongAgain(part, song []float32) bool {
	n := min(len(part), len(song))
	diff := make([]float32, n)
	for i := range n {
		diff[i] = song[i] - part[i]
	}
	return n > 0 && energy(diff) < energy(song[:n])*0.001
}

// guardCut refuses a separation whose part is the whole song while the other stems still carry sound, which a real cut cannot do. A song of one instrument alone
// is its own part and passes. What cannot be read is not judged.
func guardCut(ctx context.Context, r runner.CommandRunner, base, songRel string, stems map[string]string, stem string) error {
	song, err := pcmOf(ctx, r, songRel)
	if err != nil {
		return nil
	}
	part, err := pcmOf(ctx, r, stems[stem])
	if err != nil || !isTheSongAgain(part, song) {
		return nil
	}
	for name, f := range stems {
		if other, err := pcmOf(ctx, r, f); name != stem && err == nil && energy(other) > energy(song)*0.01 {
			return fmt.Errorf("the part %q came out as the whole song, so it was not separated", stem)
		}
	}
	return nil
}

// checkNewTake judges a take made by lego: it fails when it is the song again, and answers a warning when demucs hardly finds in it the voice, the drums or the
// bass that was asked for.
func checkNewTake(ctx context.Context, st *runState, r runner.CommandRunner, emitter *events.Emitter, cfg *config.Config, base string, track config.Track, file string) (string, error) {
	variant := songBest(cfg, track.PartOf)
	song := cachedSong(cfg, track.PartOf, variant)
	if song == "" || !isFile(joinDir(base, song)) {
		song, _ = cfg.TrackFile(track.PartOf, variant)
	}
	a, errA := pcmOf(ctx, r, file)
	b, errB := pcmOf(ctx, r, song)
	if errA == nil && errB == nil {
		if c := envelopeCorrelation(a, b); c > sameSongEnvelope {
			return "", fmt.Errorf("the engine gave the song back instead of the %s alone (they move together: %.2f)", track.Part, c)
		}
	}
	if track.Part != "vocals" && track.Part != "drums" && track.Part != "bass" {
		return "", nil
	}
	stems, _, err := stemsOf(ctx, st, r, base, file)
	if err != nil {
		emitter.Warn(track.ID, fmt.Sprintf("the take was not checked: %v", err))
		return "", nil
	}
	var total, asked float64
	for name, f := range stems {
		s, err := pcmOf(ctx, r, f)
		if err != nil {
			emitter.Warn(track.ID, fmt.Sprintf("the take was not checked: %v", err))
			return "", nil
		}
		total += energy(s)
		if name == track.Part {
			asked = energy(s)
		}
	}
	if total > 0 && asked/total >= littleShare {
		return "", nil
	}
	share := 0.0
	if total > 0 {
		share = asked / total
	}
	w := fmt.Sprintf("there is hardly any %s in this take (%.0f%% of it): it is kept, and is not the current one", track.Part, share*100)
	emitter.Warn(track.ID, w)
	return w, nil
}
