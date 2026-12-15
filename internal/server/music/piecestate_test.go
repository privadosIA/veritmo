package music

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"veritmo/internal/server/workspace"
)

// stored is the state a piece has in its row, which no read of the piece has touched.
func stored(t *testing.T, s *testServer, id string) string {
	t.Helper()
	info, ok := s.mHandler.pieces().get(id)
	if !ok {
		t.Fatalf("piece %s is not stored", id)
	}
	return info.State
}

// startRun gives a piece a run and seeds it in the state asked.
func startRun(t *testing.T, s *testServer, id, runID string, state workspace.RunState) {
	t.Helper()
	info, _ := s.mHandler.pieces().get(id)
	info.RunID = runID
	if err := s.mHandler.writePiece(info); err != nil {
		t.Fatal(err)
	}
	if err := s.Workspace.SeedRun(&Run{ID: runID, Project: id, State: state, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
}

func saveRunState(t *testing.T, s *testServer, runID string, state workspace.RunState) {
	t.Helper()
	runs, err := s.Workspace.RunsOf("")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range runs {
		if r.ID == runID {
			r.State = state
			if err := s.Workspace.SaveSeededRun(&r); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("no run %s", runID)
}

func videoOf(s *testServer, id string) string {
	return filepath.Join(s.ProjectsDir, id, "out", id+".mp4")
}

func TestPieceState_FollowsItsRunAndItsVideoWithNoReadOfThePieceInBetween(t *testing.T) {
	s := mmServer(t)
	v := newPiece(t, s, nil)
	if got := stored(t, s, v.ID); got != pieceDraft {
		t.Fatalf("a new piece: %q", got)
	}
	startRun(t, s, v.ID, "run-a", workspace.StateQueued)
	if got := stored(t, s, v.ID); got != pieceQueued {
		t.Fatalf("queued: %q", got)
	}
	saveRunState(t, s, "run-a", workspace.StateRunning)
	if got := stored(t, s, v.ID); got != pieceRunning {
		t.Fatalf("running: %q", got)
	}
	// it ends and the video is there
	if err := os.MkdirAll(filepath.Dir(videoOf(s, v.ID)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(videoOf(s, v.ID), []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	saveRunState(t, s, "run-a", workspace.StateSucceeded)
	if got := stored(t, s, v.ID); got != pieceDone {
		t.Fatalf("succeeded with its video: %q", got)
	}
	// the list says so with no read of the piece before: the filter reads the row
	_, done, hdr := pieceList(t, s, "?state=done")
	if len(done) != 1 || done[0].ID != v.ID || hdr.Get("X-Total-Count") != "" && hdr.Get("X-Total-Count") != "1" {
		t.Fatalf("state=done: %+v", done)
	}
	// cancelled, interrupted and failed runs are failed pieces
	for _, st := range []workspace.RunState{workspace.StateCancelled, workspace.StateInterrupted, workspace.StateFailed} {
		saveRunState(t, s, "run-a", st)
		if got := stored(t, s, v.ID); got != pieceFailed {
			t.Fatalf("%s: %q", st, got)
		}
	}
	// a run that is not the piece's current one does not change it
	startRun(t, s, v.ID, "run-b", workspace.StateRunning)
	if err := s.Workspace.SeedRun(&Run{ID: "run-old", Project: v.ID, State: workspace.StateSucceeded, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if got := stored(t, s, v.ID); got != pieceRunning {
		t.Fatalf("an older run changed the state: %q", got)
	}
}

func TestPieceState_TheVideoTakenAwayAndPutBackAreSeenWhenTheStorageChangesAndAtStart(t *testing.T) {
	s := mmServer(t)
	v := newPiece(t, s, nil)
	if err := os.MkdirAll(filepath.Dir(videoOf(s, v.ID)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(videoOf(s, v.ID), []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	startRun(t, s, v.ID, "run-a", workspace.StateSucceeded)
	if got := stored(t, s, v.ID); got != pieceDone {
		t.Fatalf("%q", got)
	}
	if err := os.Remove(videoOf(s, v.ID)); err != nil {
		t.Fatal(err)
	}
	s.Workspace.StorageChanged(v.ID) // its storage was cleaned
	if got := stored(t, s, v.ID); got != pieceFailed {
		t.Fatalf("the video is gone: %q", got)
	}
	if _, done, _ := pieceList(t, s, "?state=done"); len(done) != 0 {
		t.Fatalf("a piece with no video is in state=done: %+v", done)
	}
	if err := os.WriteFile(videoOf(s, v.ID), []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.mHandler.RebuildPieceStates() // what the server does when it starts
	if got := stored(t, s, v.ID); got != pieceDone {
		t.Fatalf("the video is back: %q", got)
	}
}

func TestPieceState_ACardAndTheFilterNeverDisagree(t *testing.T) {
	s := mmServer(t)
	v := newPiece(t, s, nil)
	startRun(t, s, v.ID, "run-a", workspace.StateRunning)
	// a state kept wrong on purpose (a row nothing kept up to date)
	if err := s.mHandler.pieces().setState(v.ID, pieceDone); err != nil {
		t.Fatal(err)
	}
	code, all, _ := pieceList(t, s, "")
	if code != 200 || len(all) != 1 || all[0].State != pieceRunning {
		t.Fatalf("the card says what the run says: %+v", all)
	}
	if got := stored(t, s, v.ID); got != pieceRunning {
		t.Fatalf("the read heals the row: %q", got)
	}
	if _, running, _ := pieceList(t, s, "?state=running"); len(running) != 1 {
		t.Fatalf("%+v", running)
	}
}

func TestPieceState_TheListFiltersByOneOrSeveralStatesAndTogetherWithTheOtherFilters(t *testing.T) {
	s := mmServer(t)
	a := newPiece(t, s, map[string]any{"client": "lab"})
	b := newPiece(t, s, map[string]any{"client": "video-studio"})
	c := newPiece(t, s, map[string]any{"client": "lab"})
	startRun(t, s, b.ID, "run-b", workspace.StateQueued)
	startRun(t, s, c.ID, "run-c", workspace.StateRunning)
	ids := func(vs []PieceView) string {
		var out []string
		for _, v := range vs {
			out = append(out, v.ID)
		}
		slices.Sort(out)
		return strings.Join(out, ",")
	}
	want := func(ps ...PieceView) string {
		var out []string
		for _, p := range ps {
			out = append(out, p.ID)
		}
		slices.Sort(out)
		return strings.Join(out, ",")
	}
	for query, expect := range map[string]string{
		"?state=draft":                   want(a),
		"?state=queued":                  want(b),
		"?state=queued,running":          want(b, c),
		"?state=draft,queued,running":    want(a, b, c),
		"?state=done":                    "",
		"?state=running&client=lab":      want(c),
		"?state=queued&client=lab":       "",
		"?state=queued,running&limit=1":  "",
		"?state=draft&project=songs":     want(a),
		"?state=draft&project=elsewhere": "",
	} {
		code, got, hdr := pieceList(t, s, query)
		if code != http.StatusOK {
			t.Fatalf("%s: %d", query, code)
		}
		if strings.Contains(query, "limit=1") {
			if len(got) != 1 || hdr.Get("X-Total-Count") != "2" {
				t.Errorf("%s: %d pieces, total %q", query, len(got), hdr.Get("X-Total-Count"))
			}
			continue
		}
		if ids(got) != expect {
			t.Errorf("%s: %s, want %s", query, ids(got), expect)
		}
	}
	for _, bad := range []string{"?state=nope", "?state=done,nope"} {
		code, _, _ := pieceList(t, s, bad)
		if code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
}

func countsOf(t *testing.T, s *testServer, query string) (int, PieceCounts) {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/pieces/counts"+query, nil)
	var c PieceCounts
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
			t.Fatalf("%v %s", err, rec.Body)
		}
	}
	return rec.Code, c
}

func TestPieceCounts_EachStateUnderTheFiltersOfTheListExceptTheState(t *testing.T) {
	s := mmServer(t)
	s.showsAdult = true
	a := newPiece(t, s, map[string]any{"client": "lab"})
	b := newPiece(t, s, map[string]any{"client": "video-studio"})
	c := newPiece(t, s, map[string]any{"client": "lab"})
	d := newPiece(t, s, map[string]any{"client": "lab", "adult": true})
	startRun(t, s, b.ID, "run-b", workspace.StateQueued)
	startRun(t, s, c.ID, "run-c", workspace.StateRunning)
	startRun(t, s, d.ID, "run-d", workspace.StateFailed)
	_ = a

	if code, got := countsOf(t, s, ""); code != 200 || got != (PieceCounts{Draft: 1, Queued: 1, Running: 1, Failed: 1, Total: 4}) {
		t.Fatalf("all: %d %+v", code, got)
	}
	if _, got := countsOf(t, s, "?client=lab"); got != (PieceCounts{Draft: 1, Running: 1, Failed: 1, Total: 3}) {
		t.Fatalf("a client: %+v", got)
	}
	if _, got := countsOf(t, s, "?project=songs&track_id=night_drive&variant=0&client=video-studio"); got != (PieceCounts{Queued: 1, Total: 1}) {
		t.Fatalf("a song and a client: %+v", got)
	}
	// the state of the list is not read by the counts, as the paging and the sort are not
	if _, got := countsOf(t, s, "?state=done&limit=1&offset=3&sort=title"); got.Total != 4 {
		t.Fatalf("those are not read: %+v", got)
	}
	// each count is what the list says for that state under the same filters
	for state, want := range map[string]int64{"draft": 1, "queued": 1, "running": 1, "failed": 1, "done": 0} {
		_, list, hdr := pieceList(t, s, "?client=&limit=50&state="+state)
		total := int64(len(list))
		if hdr.Get("X-Total-Count") != "" {
			_, _ = fmt.Sscan(hdr.Get("X-Total-Count"), &total)
		}
		if total != want {
			t.Errorf("%s: the list says %d, want %d", state, total, want)
		}
	}
	if code, _ := countsOf(t, s, "?variant=x"); code != http.StatusBadRequest {
		t.Fatalf("a bad filter: %d", code)
	}
	// a server that does not show content for adults leaves the piece for adults out of the counts
	s.showsAdult = false
	if _, got := countsOf(t, s, ""); got != (PieceCounts{Draft: 1, Queued: 1, Running: 1, Total: 3}) {
		t.Fatalf("with adult content hidden: %+v", got)
	}
}

func TestPartDrafts_TheListTakesAKindAndRefusesAnotherOne(t *testing.T) {
	s := mmServer(t)
	for query, code := range map[string]int{"?kind=scene": 200, "?kind=part": 200, "?kind=part&state=ready": 200, "?kind=piece": 400, "?kind=": 200} {
		if rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/part-drafts"+query, nil); rec.Code != code {
			t.Errorf("%s: %d %s, want %d", query, rec.Code, rec.Body, code)
		}
	}
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/part-drafts?kind=scene&limit=10", nil)
	if rec.Header().Get("X-Total-Count") != "0" {
		t.Fatalf("a page of a kind has its total: %v", rec.Header())
	}
}
