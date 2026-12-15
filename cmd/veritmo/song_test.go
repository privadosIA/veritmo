package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"veritmo/internal/music/chop"
	"veritmo/internal/music/songmap"
)

func songFixture(t *testing.T) string {
	t.Helper()
	for _, b := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skip(b + " is not installed")
		}
	}
	path := filepath.Join(t.TempDir(), "cancion.wav")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "sine=frequency=220:sample_rate=44100:duration=20", "-af", "tremolo=f=2:d=0.7", "-ac", "2", path).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return path
}

func TestSongChopWritesThePiecesAndReportsThem(t *testing.T) {
	song := songFixture(t)
	dir := filepath.Join(t.TempDir(), "piezas")
	var out, errOut bytes.Buffer
	if code := runSong([]string{"chop", "--out", dir, "--size", "160x90", "--fps", "10", song}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	for _, want := range []string{"pieces of cancion.wav", "001.mp4", "checks: samples true, WAVs true", "note: the words of this song have not been heard"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the summary lacks %q:\n%s", want, out.String())
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, chop.ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	var m chop.Manifest
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Pieces) < 3 || m.Cut.By != "beats" {
		t.Fatalf("%v %+v", err, m.Cut)
	}

	// the flags may come after the song
	out.Reset()
	if code := runSong([]string{"chop", song, "--out", dir, "--size", "160x90", "--fps", "10"}, &out, &errOut); code != 0 {
		t.Fatalf("flags after the song: exit %d: %s", code, errOut.String())
	}
	if code := runSong([]string{"chop", song, "extra", "--out", dir}, &out, &errOut); code != 2 {
		t.Errorf("two songs: exit %d", code)
	}

	out.Reset()
	if code := runSong([]string{"chop", "--json", "--out", dir, "--size", "160x90", "--fps", "10", "--min", "3", "--max", "5", song}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	var j chop.Manifest
	if err := json.Unmarshal(out.Bytes(), &j); err != nil || j.Cut.Min != 3 || j.Cut.Max != 5 {
		t.Fatalf("--json: %v %+v", err, j.Cut)
	}
}

func TestSongChopTakesTheWordsOfAMapOfTheSongAndRefusesAnotherSongsMap(t *testing.T) {
	song := songFixture(t)
	audio, _ := os.ReadFile(song)
	words := []songmap.Word{}
	for l := 0; l < 3; l++ {
		for i := 0; i < 4; i++ {
			at := 2 + float64(l)*5 + float64(i)*0.5
			words = append(words, songmap.Word{Text: fmt.Sprintf("l%dw%d", l, i), Start: at, End: at + 0.4, Line: l, Heard: true})
		}
	}
	m := songmap.Map{Version: songmap.Version, AudioKey: songmap.Key(audio), Duration: 20, Beats: []float64{0, 0.5, 1, 1.5, 2, 2.5, 3},
		Words: words, WordsSource: songmap.SourceHeard, Sections: []songmap.Section{{Tag: "Verse", Start: 0, End: 20}}}
	raw, _ := songmap.Encode(m)
	mapFile := filepath.Join(t.TempDir(), "map.json")
	os.WriteFile(mapFile, raw, 0o644)

	var out, errOut bytes.Buffer
	dir := filepath.Join(t.TempDir(), "p")
	if code := runSong([]string{"chop", "--map", mapFile, "--out", dir, "--size", "160x90", "--fps", "10", "--json", song}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	var got chop.Manifest
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.Cut.By != "song_map" || len(got.Pieces[0].Words)+len(got.Pieces[1].Words) == 0 {
		t.Fatalf("%v %+v", err, got.Cut)
	}

	// a map of another audio is refused, and so is a missing song or a wrong usage
	other := filepath.Join(t.TempDir(), "other.wav")
	os.WriteFile(other, append(audio, 0, 0), 0o644)
	if code := runSong([]string{"chop", "--map", mapFile, "--out", t.TempDir(), other}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "not a song map of this song") {
		t.Errorf("another song's map: %d %s", code, errOut.String())
	}
	for _, args := range [][]string{{}, {"nope"}, {"chop"}, {"chop", filepath.Join(t.TempDir(), "missing.mp3")}} {
		if code := runSong(args, &out, &errOut); code == 0 {
			t.Errorf("%v: exit 0", args)
		}
	}
}

func TestSongEditChangesTheCutsOfAChopByHand(t *testing.T) {
	song := songFixture(t)
	dir := filepath.Join(t.TempDir(), "piezas")
	var out, errOut bytes.Buffer
	if code := runSong([]string{"chop", "--by", "fixed", "--every", "5", "--out", dir, "--size", "160x90", "--fps", "10", song}, &out, &errOut); code != 0 {
		t.Fatalf("chop: exit %d: %s", code, errOut.String())
	}
	m0, err := chop.ReadManifest(dir)
	if err != nil || m0.Cut.Way != "fixed" || len(m0.Pieces) < 3 {
		t.Fatalf("%v %+v", err, m0.Cut)
	}
	out.Reset()
	at := m0.Pieces[1].Start + 1.3
	if code := runSong([]string{"edit", dir, "--song", song, "--split", "2:" + strconv.FormatFloat(at, 'f', 3, 64), "--no-snap"}, &out, &errOut); code != 0 {
		t.Fatalf("edit: exit %d: %s", code, errOut.String())
	}
	m1, _ := chop.ReadManifest(dir)
	if len(m1.Pieces) != len(m0.Pieces)+1 || !m1.Cut.Edited || m1.Pieces[2].Cut != chop.CutHand || !strings.Contains(out.String(), "<- by hand") {
		t.Fatalf("after the split: %d pieces\n%s", len(m1.Pieces), out.String())
	}
	if code := runSong([]string{"edit", dir, "--song", song, "--join", "3"}, &out, &errOut); code != 0 {
		t.Fatalf("join: exit %d: %s", code, errOut.String())
	}
	if m2, _ := chop.ReadManifest(dir); len(m2.Pieces) != len(m0.Pieces) {
		t.Errorf("after the join: %d pieces", len(m2.Pieces))
	}
	// what cannot be done, and what is not understood
	for name, args := range map[string][]string{
		"no operation":     {"edit", dir, "--song", song},
		"two operations":   {"edit", dir, "--song", song, "--join", "2", "--delete-cut", "3"},
		"no song":          {"edit", dir, "--join", "2"},
		"a bad time":       {"edit", dir, "--song", song, "--split", "2:soon"},
		"the last piece":   {"edit", dir, "--song", song, "--join", "99"},
		"fixed without it": {"chop", "--by", "fixed", "--out", dir, song},
	} {
		if code := runSong(args, &out, &errOut); code == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
}
