package music

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"veritmo/internal/music/chop"
	"veritmo/internal/music/songmap"
)

const chopPath = "/api/projects/songs/songs/night_drive/0/chop"

func chopOf(t *testing.T, s *testServer, body map[string]any) songChopResponse {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodPost, chopPath, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var out songChopResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSongChop_WritesThePiecesIntoTheProjectAndServesThem(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	out := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5})
	if out.Folder != "out/chop/night_drive_v1" || out.WordsPiece != "" || out.Manifest.Cut.By != "beats" || len(out.Manifest.Cut.Notes) == 0 {
		t.Fatalf("%+v", out)
	}
	m := out.Manifest
	if len(m.Pieces) < 2 || !m.Checks.Samples || !m.Checks.WAVs || m.Checks.MP4s != "ok" || m.Seconds < 19.9 || m.Seconds > 20.1 {
		t.Fatalf("manifest: %+v", m)
	}
	for _, p := range m.Pieces {
		if p.Seconds > 8+1e-6 {
			t.Errorf("piece %d lasts %.2f", p.N, p.Seconds)
		}
	}
	// the pieces are served by the artifacts route
	for _, file := range []string{chop.ManifestFile, m.Pieces[0].File, m.Pieces[0].Audio} {
		rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects/songs/artifacts/"+out.Folder+"/"+file, nil)
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Errorf("%s: %d", file, rec.Code)
		}
	}
	// a second chop with other limits replaces the first, leaving nothing of it behind
	n := len(m.Pieces)
	again := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "min_seconds": 2, "max_seconds": 3})
	if len(again.Manifest.Pieces) <= n {
		t.Fatalf("%d pieces then %d with shorter limits", n, len(again.Manifest.Pieces))
	}
	dir := filepath.Join(s.Workspace.ProjectDir("songs"), filepath.FromSlash(out.Folder))
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2*len(again.Manifest.Pieces)+2 { // each piece's MP4 and WAV, the preview and pieces.json
		t.Errorf("%d files in the folder for %d pieces", len(entries), len(again.Manifest.Pieces))
	}
	if again.Manifest.Preview != "preview.mov" || again.Manifest.Container != "mp4" || again.Manifest.AudioCodec != "aac" || again.Manifest.Checks.Preview != "ok" {
		t.Errorf("manifest: %+v", again.Manifest)
	}
	// the audio of the pieces for an editor, and an audio that does not exist
	pcm := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "audio": "pcm"})
	if pcm.Manifest.Container != "mov" || pcm.Manifest.AudioCodec != "pcm_s16le" || len(pcm.Manifest.Pieces) == 0 || !strings.HasSuffix(pcm.Manifest.Pieces[0].File, ".mov") {
		t.Errorf("pcm manifest: %+v", pcm.Manifest)
	}
}

func TestSongChop_FollowsTheWordsAPieceHeard(t *testing.T) {
	s := mmServer(t)
	v := newPiece(t, s, nil)
	m, _ := s.mHandler.pieceMap(v.ID)
	m.WordsEstimated, m.WordsSource = false, songmap.SourceHeard
	if err := s.mHandler.savePieceMap(v.ID, m); err != nil {
		t.Fatal(err)
	}
	out := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5})
	if out.WordsPiece != v.ID || out.Manifest.Cut.By != "song_map" {
		t.Fatalf("words piece %q, cut %+v", out.WordsPiece, out.Manifest.Cut)
	}
	words := 0
	for _, p := range out.Manifest.Pieces {
		words += len(p.Words)
	}
	if words != len(m.Words) {
		t.Errorf("%d words in the pieces, %d in the map", words, len(m.Words))
	}
}

func TestSongChop_RefusesWhatCannotBeChopped(t *testing.T) {
	s := mmServer(t)
	for name, c := range map[string]struct {
		path string
		body map[string]any
		want int
	}{
		"unknown track":    {"/api/projects/songs/songs/nope/0/chop", nil, http.StatusUnprocessableEntity},
		"unknown version":  {"/api/projects/songs/songs/night_drive/4/chop", nil, http.StatusUnprocessableEntity},
		"negative version": {"/api/projects/songs/songs/night_drive/-1/chop", nil, http.StatusBadRequest},
		"not a number":     {"/api/projects/songs/songs/night_drive/x/chop", nil, http.StatusBadRequest},
		"min over max":     {chopPath, map[string]any{"min_seconds": 6, "max_seconds": 5}, http.StatusUnprocessableEntity},
		"negative length":  {chopPath, map[string]any{"min_seconds": -1}, http.StatusUnprocessableEntity},
		"unknown audio":    {chopPath, map[string]any{"audio": "flac"}, http.StatusUnprocessableEntity},
		"odd size":         {chopPath, map[string]any{"size": "161x90"}, http.StatusUnprocessableEntity},
		"silly frame rate": {chopPath, map[string]any{"fps": 9000}, http.StatusUnprocessableEntity},
		"unknown project":  {"/api/projects/nope/songs/night_drive/0/chop", nil, http.StatusNotFound},
	} {
		rec := doJSON(t, s.Handler(), http.MethodPost, c.path, c.body)
		if rec.Code != c.want {
			t.Errorf("%s: %d %s", name, rec.Code, strings.TrimSpace(rec.Body.String()))
		}
	}
	createProject(t, s, "plain")
	if rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/plain/songs/x/0/chop", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a project that is not music: %d", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(s.Workspace.ProjectDir("songs"), "out", "chop")); err == nil {
		t.Error("a refused chop left a folder")
	}
}

func TestSongChop_WaysOfCuttingAndHandEdits(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	edit := func(body map[string]any) (int, songChopEditResponse) {
		rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/edit", body)
		var out songChopEditResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	// nothing to change before the song is chopped
	if code, _ := edit(map[string]any{"op": "join", "piece": 1}); code != http.StatusNotFound {
		t.Errorf("edit before any chop: %d", code)
	}
	fixed := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	if fixed.Manifest.Cut.Way != "fixed" || len(fixed.Manifest.Pieces) < 3 {
		t.Fatalf("fixed: %+v", fixed.Manifest.Cut)
	}
	n := len(fixed.Manifest.Pieces)
	code, split := edit(map[string]any{"op": "split", "piece": 2, "at": fixed.Manifest.Pieces[1].Start + 1.1, "no_snap": true})
	if code != http.StatusOK || len(split.Manifest.Pieces) != n+1 || split.Manifest.Pieces[2].Cut != "hand" || !split.Manifest.Cut.Edited {
		t.Fatalf("split: %d %+v", code, split.Manifest.Cut)
	}
	if len(split.Wrote) != 6 { // the two halves (MP4 and WAV each), the preview and pieces.json
		t.Errorf("wrote %v", split.Wrote)
	}
	hand := split.Manifest.Pieces[2].Start
	// chopping again with another way: the hand cut goes, unless the user asks to keep it
	line := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "section"})
	for _, p := range line.Manifest.Pieces {
		if p.Cut == "hand" {
			t.Errorf("the hand cut survived a new way")
		}
	}
	again := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	_, back := edit(map[string]any{"op": "split", "piece": 2, "at": again.Manifest.Pieces[1].Start + 1.1, "no_snap": true})
	keep := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "section", "keep_edits": true})
	kept := false
	for _, p := range keep.Manifest.Pieces {
		kept = kept || (p.Cut == "hand" && p.Start > 0 && p.Start < hand+0.05 && p.Start > hand-0.05)
	}
	if !kept || len(back.Manifest.Pieces) == 0 {
		t.Errorf("keep_edits did not keep the cut at %.2f: %+v", hand, keep.Manifest.Cut.Kinds)
	}
	for name, tc := range map[string]struct {
		path string
		body map[string]any
	}{
		"unknown way":       {chopPath, map[string]any{"way": "random"}},
		"fixed with no len": {chopPath, map[string]any{"way": "fixed"}},
		"unknown op":        {chopPath + "/edit", map[string]any{"op": "nudge", "piece": 1}},
		"no such piece":     {chopPath + "/edit", map[string]any{"op": "join", "piece": 99}},
	} {
		if rec := doJSON(t, s.Handler(), http.MethodPost, tc.path, tc.body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}

func TestSongChop_TheTailIsTrimOrOutroAndNothingElse(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	if rec := doJSON(t, s.Handler(), http.MethodPost, chopPath, map[string]any{"size": "160x90", "fps": 5, "tail": "later"}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "trim or outro") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	// a song with no silent end gives the same chop with either tail, and no silence in its manifest
	for _, tail := range []string{"", "trim", "outro"} {
		if m := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "tail": tail}).Manifest; m.Cut.Silence != nil || m.Seconds < 19.9 {
			t.Errorf("tail %q: %+v", tail, m.Cut.Silence)
		}
	}
}

func TestSongChop_LinesAreCorrectedByHandAndKept(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	v := newPiece(t, s, nil)
	m, _ := s.mHandler.pieceMap(v.ID)
	m.WordsEstimated, m.WordsSource = false, songmap.SourceHeard
	if err := s.mHandler.savePieceMap(v.ID, m); err != nil {
		t.Fatal(err)
	}
	lines := func(body map[string]any) (int, songChopEditResponse) {
		rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/lines", body)
		var out songChopEditResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	if code, _ := lines(map[string]any{"op": "delete", "piece": 1, "line": 1}); code != http.StatusNotFound {
		t.Errorf("before any chop: %d", code)
	}
	first := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	piece, nLines := 0, 0
	for _, p := range first.Manifest.Pieces {
		if len(p.Lines) > 0 {
			piece, nLines = p.N, len(p.Lines)
			break
		}
	}
	if piece == 0 {
		t.Skip("the song has no sung line in its pieces")
	}
	code, edited := lines(map[string]any{"op": "edit", "piece": piece, "line": 1, "text": "What was really sung"})
	got := edited.Manifest.Pieces[piece-1]
	if code != http.StatusOK || got.Lines[0].Text != "What was really sung" || !got.Lines[0].Edited || !edited.Manifest.Cut.LinesEdited {
		t.Fatalf("edit: %d %+v", code, got.Lines)
	}
	if len(edited.Wrote) != 2 || edited.Wrote[0] != "pieces.json" {
		t.Errorf("wrote %v", edited.Wrote)
	}
	code, added := lines(map[string]any{"op": "add", "piece": piece, "after": nLines, "text": "an extra line", "start": got.End - 0.5, "end": got.End - 0.1})
	if code != http.StatusOK || len(added.Manifest.Pieces[piece-1].Lines) != nLines+1 {
		t.Fatalf("add: %d %+v", code, added.Manifest.Pieces[piece-1].Lines)
	}
	if code, del := lines(map[string]any{"op": "delete", "piece": piece, "line": 1}); code != http.StatusOK || del.Manifest.Pieces[piece-1].Lines[0].Text == "What was really sung" {
		t.Fatalf("delete: %d", code)
	}
	// the cuts moved by hand keep the corrections
	rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/edit", map[string]any{"op": "split", "piece": 1, "at": first.Manifest.Pieces[0].Start + 1.1, "no_snap": true})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"lines_edited":true`) || !strings.Contains(rec.Body.String(), "an extra line") {
		t.Errorf("a cut moved by hand lost the corrections: %d", rec.Code)
	}
	// a chop that keeps the edits puts them back, one that does not starts from the lines as heard
	kept := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5, "keep_edits": true})
	if !kept.Manifest.Cut.LinesEdited || !strings.Contains(string(mustJSON(t, kept.Manifest)), "an extra line") {
		t.Errorf("keep_edits lost the corrections")
	}
	fresh := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	if fresh.Manifest.Cut.LinesEdited || strings.Contains(string(mustJSON(t, fresh.Manifest)), "an extra line") {
		t.Errorf("a new chop kept the corrections")
	}
	if _, err := os.Stat(filepath.Join(s.Workspace.ProjectDir("songs"), chopFolder("night_drive", 0), chop.LinesFile)); !os.IsNotExist(err) {
		t.Errorf("the corrections' file is still there: %v", err)
	}
	for name, body := range map[string]map[string]any{
		"no such line":  {"op": "delete", "piece": piece, "line": 99},
		"empty text":    {"op": "edit", "piece": piece, "line": 1, "text": "  "},
		"unknown op":    {"op": "rewrite", "piece": piece},
		"no such piece": {"op": "delete", "piece": 99, "line": 1},
	} {
		if code, _ := lines(body); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", name, code)
		}
	}
}

func TestSongChop_DeleteLeavesTheSongAsIfItWasNeverChopped(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	del := func() int { return doJSON(t, s.Handler(), http.MethodDelete, chopPath, nil).Code }
	if code := del(); code != http.StatusNotFound {
		t.Fatalf("before any chop: %d", code)
	}
	out := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5})
	project := s.Workspace.ProjectDir("songs")
	dir := filepath.Join(project, filepath.FromSlash(out.Folder))
	// what the person did on top of the chop lives in its folder too
	for _, f := range []string{"direction.json", "lines.json", "cast/a.png"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// what is not the chop of this song stays: another variant's folder, and the song's own files
	other := filepath.Join(project, "out", "chop", "night_drive_v2")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	song := filepath.Join(project, "songs")
	before, _ := os.ReadDir(song)

	if code := del(); code != http.StatusNoContent {
		t.Fatalf("delete: %d", code)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the folder of the chop is still there: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("another variant lost its folder: %v", err)
	}
	if after, _ := os.ReadDir(song); len(after) != len(before) {
		t.Errorf("the song's files changed: %d then %d", len(before), len(after))
	}
	// it is as if it never was: the direction and the edits say so, and it can be chopped again, from nothing
	if rec := doJSON(t, s.Handler(), http.MethodGet, chopPath+"/direction", nil); rec.Code != http.StatusNotFound {
		t.Errorf("direction after the delete: %d", rec.Code)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/lines", map[string]any{"op": "delete", "piece": 1, "line": 1}); rec.Code != http.StatusNotFound {
		t.Errorf("lines after the delete: %d", rec.Code)
	}
	if code := del(); code != http.StatusNotFound {
		t.Errorf("a second delete: %d", code)
	}
	again := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5})
	if _, err := os.Stat(filepath.Join(dir, "direction.json")); !os.IsNotExist(err) || len(again.Manifest.Pieces) == 0 {
		t.Errorf("a chop after the delete starts clean: %v %d", err, len(again.Manifest.Pieces))
	}
	// a song that does not exist is a 422, and one being chopped is a 409
	if rec := doJSON(t, s.Handler(), http.MethodDelete, "/api/projects/songs/songs/nope/0/chop", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown song: %d", rec.Code)
	}
	// it waits while the song is being chopped, while the director writes for it and while the project has a run.
	// The server keys its locks by the folder with its links resolved (ConfinedArtifactPath), so the test does too: on macOS the
	// temporary folder is under /var, a link to /private/var, and the unresolved path would be another key.
	locked, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	choppingNow.Store(locked, true)
	if code := del(); code != http.StatusConflict {
		t.Errorf("while chopping: %d", code)
	}
	choppingNow.Delete(locked)
	directingNow.Store(locked, &directWork{task: "prompts", started: time.Now()})
	if code := del(); code != http.StatusConflict {
		t.Errorf("while the director writes: %d", code)
	}
	directingNow.Delete(locked)
	release := s.Workspace.SimulateProjectRun("songs")
	if code := del(); code != http.StatusConflict {
		t.Errorf("while the project has a run: %d", code)
	}
	release()
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("a refused delete left nothing: %v", err)
	}
	if code := del(); code != http.StatusNoContent {
		t.Errorf("free again: %d", code)
	}
}
