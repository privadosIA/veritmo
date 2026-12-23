package workspace

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"veritmo/internal/platform/events"
	"veritmo/internal/project/config"
)

// A split cancelled half-way keeps the part it finished and takes the others out; cancelled before any part, the song is as before.
func TestParts_ACancelledSplitLeavesOnlyWhatWasMade(t *testing.T) {
	for name, finishOne := range map[string]bool{"half-way": true, "at the start": false} {
		t.Run(name, func(t *testing.T) {
			s, id := partsProject(t, songPartsDef)
			started := make(chan struct{})
			s.rm.execute = func(ctx context.Context, rn *run, em *events.Emitter) (string, error) {
				if finishOne { // what the pipeline leaves when it is stopped: the file of the finished part and its entry
					out := filepath.Join(s.ProjectDir(id), "out", "faro")
					_ = os.MkdirAll(out, 0o755)
					_ = os.WriteFile(filepath.Join(out, "song-drums.mp3"), []byte("x"), 0o644)
					_ = os.WriteFile(filepath.Join(out, "manifest.json"), []byte(`{"project":"faro","mode":"music","tracks":[{"track_id":"song-drums","file":"out/faro/song-drums.mp3"}]}`), 0o644)
				}
				close(started)
				<-ctx.Done()
				return "", ctx.Err()
			}
			if _, _, lerr := s.EnsureSongParts(id, "song", []string{"drums", "bass"}, 0); lerr != nil {
				t.Fatal(lerr)
			}
			rec, _, lerr := s.Launch(id, RunRequest{Only: "song-vocals,song-drums,song-bass,song-other,song-parts"})
			if lerr != nil {
				t.Fatal(lerr)
			}
			<-started
			if _, lerr := s.CancelRun(rec.ID); lerr != nil {
				t.Fatal(lerr)
			}
			waitFor(t, "the cancelled run", func() bool { _, busy := s.ProjectBusy(id); return !busy })
			def, _ := s.ProjectDefinition(id)
			cfg, err := config.LoadBytes(def)
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case finishOne && (len(cfg.Tracks) != 2 || cfg.Tracks[1].ID != "song-drums" || len(cfg.Tracks[0].SongParts) != 1 || len(cfg.Mixes) != 1 || len(cfg.Mixes[0].Clips) != 1):
				t.Fatalf("the finished part stays:\n%s", def)
			case !finishOne && (len(cfg.Tracks) != 1 || len(cfg.Mixes) != 0 || len(cfg.Tracks[0].SongParts) != 0):
				t.Fatalf("as before the split:\n%s", def)
			}
		})
	}
}

// A take with a warning does not stay the current one: the part goes back to the take before, and a new part is muted.
func TestParts_ATakeWithAWarningIsSetAside(t *testing.T) {
	s, id := partsProject(t, songPartsDef+`    song_parts: [drums, strings]
  - {id: song-drums, prompt: d, task: separate, source: "song:song", stem: drums, part_of: song}
  - {id: song-drums-2, prompt: d, task: add, source: "mix:song-parts", part: drums, part_of: song}
  - {id: song-strings, prompt: s, task: add, source: "song:song", part: strings, part_of: song}
mixes:
  - id: song-parts
    parts_of: song
    clips: [{track: song-drums-2}, {track: song-strings}]
`)
	out := filepath.Join(s.ProjectDir(id), "out", "faro")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"project":"faro","mode":"music","tracks":[{"track_id":"song-drums-2","warning":"hardly any drums"},{"track_id":"song-strings","warning":"w"}]}`
	if err := os.WriteFile(filepath.Join(out, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	s.keepWarnedTakesAside(id, "song-drums-2,song-strings,song-parts")
	def, _ := s.ProjectDefinition(id)
	cfg, err := config.LoadBytes(def)
	if err != nil {
		t.Fatal(err)
	}
	clips := cfg.Mixes[0].Clips
	if cfg.PartTakeOf("song", "drums") != "song-drums" || len(clips) != 2 || !clips[1].Mute || clips[0].Mute {
		t.Fatalf("after:\n%s", def)
	}
}
