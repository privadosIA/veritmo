package pipeline

// stems.go exports a mix as stems (spec music-arranger, design D4): a zip with one WAV per clip that is not muted, each rendered as it is in the mix
// (cut, effects, fades, gain) and padded with silence so that all of them start at 0 and last as long as the mix, to be opened together in another program.

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/probe"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/video/assemble"
)

// stemsVersion changes when what a stems zip holds changes, so the zips made before are made again.
const stemsVersion = "1"

// StemsDir is where the zips are kept, under the project: cache/stems.
var StemsDir = path.Join(cache.Dir, "stems")

// ErrNoSuchMix is the mix asked for is not one of the project.
var ErrNoSuchMix = errors.New("the project has no such mix")

// StemsInputError is a stems request the project cannot answer as it is (a song that has not been made yet, a file that is gone, every clip muted): what the
// person has to fix, as opposed to a failure of the program.
type StemsInputError struct{ Err error }

func (e *StemsInputError) Error() string { return e.Err.Error() }
func (e *StemsInputError) Unwrap() error { return e.Err }

// stemName is the file name of the stem of clip n (1-based, as the clip is counted in the configuration): its track (with the take when the track has
// more than one) or its source file, so the order of the files is the order of the clips.
func stemName(cfg *config.Config, n int, rc resolvedClip) string {
	cl := rc.clip
	name := strings.TrimSuffix(cl.File, filepath.Ext(cl.File))
	if cl.Track != "" {
		name = cl.Track
		for _, t := range cfg.Tracks {
			if t.ID == cl.Track && t.EffectiveVariants() > 1 {
				name = fmt.Sprintf("%s_v%d", cl.Track, rc.variant)
			}
		}
	}
	return fmt.Sprintf("%02d-%s.wav", n, unsafeName.ReplaceAllString(name, "_"))
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// trackTempoKey is the tempo and key recorded for a track's take: the ones its definition asks for, else the ones its last run recorded. 0 and "" when
// nothing says. Unlike the source of a task, nothing here is fed to an engine, so the record is not checked against the file: it is a note.
func trackTempoKey(cfg *config.Config, base, trackID string, variant int) (int, string) {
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
	if m, err := export.ReadMusicManifest(joinDir(base, path.Join(cfg.ExportDir(), "manifest.json"))); err == nil {
		for _, e := range m.Tracks {
			if e.TrackID != trackID || e.Variant != variant-1 {
				continue
			}
			if bpm == 0 {
				bpm = e.BPM
			}
			if key == "" {
				key = e.KeyScale
			}
		}
	}
	return bpm, key
}

// ExportStems makes the zip of the stems of a mix and gives its path relative to the project. It is kept in the cache under the key of the mix (what its
// clips are, with their effects, and the content of every file they read), so asking again for the same mix gives the same file at once; the zips of
// the mix that this one replaces are removed. A clip whose song has not been made yet is an error that says so, as the mix's own run does.
func ExportStems(ctx context.Context, r runner.CommandRunner, cfg *config.Config, base, mixID string) (string, error) {
	var mix *config.Mix
	for i := range cfg.Mixes {
		if cfg.Mixes[i].ID == mixID {
			mix = &cfg.Mixes[i]
		}
	}
	if mix == nil {
		return "", fmt.Errorf("%w: %q", ErrNoSuchMix, mixID)
	}
	clips, err := resolveMixInputs(cfg, base, *mix)
	if err != nil {
		return "", &StemsInputError{err}
	}
	hash, _, err := mixHash(base, *mix, clips, "wav")
	if err != nil {
		return "", &StemsInputError{err}
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte("stems="+stemsVersion+"\x00"+hash)))[:16]
	rel := path.Join(StemsDir, fmt.Sprintf("%s-%s.zip", unsafeName.ReplaceAllString(mixID, "_"), key))
	if isFile(joinDir(base, rel)) {
		return rel, nil
	}

	pr := dirRunner{r: r, dir: base}
	inputs := make([]assemble.MixdownInput, len(clips))
	for i, rc := range clips {
		inputs[i] = assemble.MixdownInput{Clip: rc.clip, Path: rc.path}
		if rc.clip.Mute {
			continue
		}
		d, err := probe.Duration(ctx, pr, rc.path)
		if err != nil {
			return "", &StemsInputError{fmt.Errorf("clip %d: cannot read %s: %w", i+1, rc.path, err)}
		}
		inputs[i].Duration = d.Seconds()
	}
	seconds, err := assemble.MixSeconds(inputs)
	if err != nil {
		return "", &StemsInputError{err}
	}

	work := path.Join(StemsDir, "work-"+key)
	if err := os.MkdirAll(joinDir(base, work), 0o755); err != nil {
		return "", err
	}
	defer os.RemoveAll(joinDir(base, work))

	var names []string
	var notes []string
	for i, rc := range clips {
		if rc.clip.Mute {
			continue
		}
		name := stemName(cfg, i+1, rc)
		plan, err := assemble.BuildStem(inputs[i], path.Join(work, name), seconds)
		if err != nil {
			return "", err
		}
		if _, err := pr.Run(ctx, "ffmpeg", plan.Args); err != nil {
			return "", fmt.Errorf("clip %d: ffmpeg failed: %w", i+1, err)
		}
		if !isFile(joinDir(base, path.Join(work, name))) {
			return "", fmt.Errorf("clip %d: ffmpeg produced no file", i+1)
		}
		names = append(names, name)
		if rc.clip.Track != "" {
			if bpm, key := trackTempoKey(cfg, base, rc.clip.Track, rc.variant); bpm > 0 || key != "" {
				notes = append(notes, fmt.Sprintf("  %s: %s", name, tempoKeyText(bpm, key)))
			}
		}
	}

	var readme strings.Builder
	fmt.Fprintf(&readme, "Stems of the mix %q of the project %q.\n\n", mixID, cfg.Project)
	fmt.Fprintf(&readme, "One WAV for each clip that is not muted, as it sounds in the mix: cut to the part it uses, with its effects, fades and gain, at 44.1 kHz stereo 16-bit.\n")
	fmt.Fprintf(&readme, "All of them are padded with silence to start at 0 and last %.2f s, the length of the mix, so they line up when opened together.\n", seconds)
	fmt.Fprintf(&readme, "The volume, normalisation and limiter of the mix as a whole are not applied: they belong to the sum.\n")
	if len(notes) > 0 {
		fmt.Fprintf(&readme, "\nTempo and key of the songs, as recorded when they were made:\n%s\n", strings.Join(notes, "\n"))
	}
	var left []string
	for i, rc := range clips {
		if rc.clip.Mute {
			left = append(left, fmt.Sprint(i+1))
		}
	}
	if len(left) > 0 {
		fmt.Fprintf(&readme, "\nMuted clips left out (by their number in the mix): %s.\n", strings.Join(left, ", "))
	}

	part := joinDir(base, rel+".part")
	if err := writeStemsZip(part, joinDir(base, work), names, readme.String()); err != nil {
		os.Remove(part)
		return "", err
	}
	if err := os.Rename(part, joinDir(base, rel)); err != nil {
		os.Remove(part)
		return "", err
	}
	// the zips this one replaces
	old, _ := filepath.Glob(joinDir(base, path.Join(StemsDir, unsafeName.ReplaceAllString(mixID, "_")+"-*.zip")))
	for _, f := range old {
		if f != joinDir(base, rel) {
			os.Remove(f)
		}
	}
	return rel, nil
}

func tempoKeyText(bpm int, key string) string {
	switch {
	case bpm > 0 && key != "":
		return fmt.Sprintf("%d bpm, %s", bpm, key)
	case bpm > 0:
		return fmt.Sprintf("%d bpm", bpm)
	}
	return key
}

// writeStemsZip writes the zip of the WAVs of dir (in the order given) and a README.txt. A WAV is already compressed as much as it will be, so it is stored.
func writeStemsZip(out, dir string, names []string, readme string) error {
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	now := time.Now()
	add := func(name string, src io.Reader, method uint16) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: now})
		if err != nil {
			return err
		}
		_, err = io.Copy(w, src)
		return err
	}
	for _, n := range names {
		in, err := os.Open(filepath.Join(dir, n))
		if err != nil {
			f.Close()
			return err
		}
		err = add(n, in, zip.Store)
		in.Close()
		if err != nil {
			f.Close()
			return err
		}
	}
	if err := add("README.txt", strings.NewReader(readme), zip.Deflate); err != nil {
		f.Close()
		return err
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
