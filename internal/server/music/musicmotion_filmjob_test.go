package music

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"veritmo/internal/music/musicmotion"
	"veritmo/internal/video/motion"
)

// filmOfPiece reads the piece until its film ends.
func filmOfPiece(t *testing.T, s *testServer, id string) PieceView {
	t.Helper()
	for range 900 {
		v := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/pieces/"+id, nil), http.StatusOK)
		if v.Film != nil && (v.Film.Step == filmDone || v.Film.Step == filmFailed || v.Film.Step == filmCancelled) {
			return v
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("the film never ended")
	return PieceView{}
}

func pieceViewIn(t *testing.T, rec *httptest.ResponseRecorder, status int) PieceView {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("%d, not %d: %s", rec.Code, status, rec.Body)
	}
	var v PieceView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// heldWriter does not answer until it is stopped.
type heldWriter struct{ asked chan struct{} }

func (w heldWriter) Write(ctx context.Context, _, _ string, _ int) (string, error) {
	select {
	case w.asked <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return "", ctx.Err()
}

func TestFilmJob_TheWholeFilmInOneRequest(t *testing.T) {
	browser, err := motion.Find("")
	if err != nil {
		t.Skip(err)
	}
	s := mmServer(t)
	s.motionBrowser = func() (motion.Browser, error) { return browser, nil }
	writer := &filmWriter{}
	s.motionWriter = func(context.Context) (motion.Writer, motion.ModelInfo, error) { return writer, motion.ModelInfo{}, nil }
	v := newPiece(t, s, map[string]any{"look": "diagram"})
	base := "/api/music-motion/pieces/" + v.ID
	if v.Film != nil {
		t.Fatalf("a film nobody asked for: %+v", v.Film)
	}

	started := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodPost, base+"/film", map[string]any{}), http.StatusAccepted)
	if started.Film == nil || started.Film.Step != musicmotion.FilmHear || started.State != pieceRunning || started.Film.StartedAt.IsZero() || started.Film.StepStartedAt == nil {
		t.Fatalf("started %s %+v", started.State, started.Film)
	}
	// the piece is the job's while it works
	for _, req := range [][2]string{{http.MethodPost, base + "/film"}, {http.MethodPost, base + "/render"}, {http.MethodDelete, base}} {
		if rec := doJSON(t, s.Handler(), req[0], req[1], map[string]any{}); rec.Code != http.StatusConflict {
			t.Errorf("%s %s while it is made: %d %s", req[0], req[1], rec.Code, rec.Body)
		}
	}
	done := filmOfPiece(t, s, v.ID)
	if done.Film.Step != filmDone || done.State != pieceDone || done.Video == "" || done.Film.FinishedAt == nil || done.Film.SecondsLeft != nil || len(done.Film.Notes) == 0 {
		t.Fatalf("done %s %q %+v", done.State, done.Video, done.Film)
	}
	for _, one := range done.Film.CodedNotes {
		if one.Code == "" || !slices.ContainsFunc(done.Film.Notes, func(n string) bool { return strings.Contains(n, one.Text) }) {
			t.Errorf("%+v is not in %q", one, done.Film.Notes)
		}
	}
	if len(done.Film.CodedNotes) < len(done.Film.Notes) {
		t.Errorf("%q has codes %+v", done.Film.Notes, done.Film.CodedNotes)
	}
	got := planOf(t, s, v.ID)
	if writer.planned.Load() == 0 || writer.scenes.Load() != 0 {
		t.Fatalf("planned %d, asked for %d other things", writer.planned.Load(), writer.scenes.Load())
	}

	// asked again after a change, it draws again and asks the model for nothing
	got.FilmPlan.Scenes[1].Metaphor = "something else"
	if rec := doJSON(t, s.Handler(), http.MethodPut, base+"/film-plan", got.FilmPlan); rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body)
	}
	planned := writer.planned.Load()
	second := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodPost, base+"/film", map[string]any{"listen": false}), http.StatusAccepted)
	if second.Film.Step != musicmotion.FilmDraw || second.Film.SecondsLeft == nil || *second.Film.SecondsLeft > *started.Film.SecondsLeft {
		t.Fatalf("again %+v", second.Film)
	}
	again := filmOfPiece(t, s, v.ID)
	if again.Film.Step != filmDone || writer.planned.Load() != planned || writer.scenes.Load() != 0 {
		t.Fatalf("again %+v, planned %d more", again.Film, writer.planned.Load()-planned)
	}

	// the lists filter by the look
	for query, want := range map[string]int{"look=diagram": 1, "look=any": 1, "look=miniature": 0} {
		rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/pieces?"+query, nil)
		var list []PieceView
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != want {
			t.Errorf("%s: %d pieces, %v %s", query, len(list), err, rec.Body)
		}
		rec = doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/pieces/counts?"+query, nil)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), map[int]string{0: `"total":0`, 1: `"total":1`}[want]) {
			t.Errorf("counts %s: %d %s", query, rec.Code, rec.Body)
		}
	}
	for _, path := range []string{"/api/music-motion/pieces?look=puppets", "/api/music-motion/pieces/counts?look=puppets"} {
		if rec := doJSON(t, s.Handler(), http.MethodGet, path, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
}

// look=none keeps the pieces made in no look, in the list and in the counts; without the filter every piece is there.
func TestFilmLooks_ThePiecesWithNoLook(t *testing.T) {
	s := mmServer(t)
	drawn, parts := newPiece(t, s, map[string]any{"look": "diagram"}), newPiece(t, s, nil)
	for query, want := range map[string][]string{"": {parts.ID, drawn.ID}, "look=none": {parts.ID}, "look=any": {drawn.ID}} {
		rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/pieces?"+query, nil)
		var list []PieceView
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			t.Fatal(err, rec.Body)
		}
		var got []string
		for _, p := range list {
			got = append(got, p.ID)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%q: %v, wanted %v", query, got, want)
		}
		var counts PieceCounts
		rec = doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/pieces/counts?"+query, nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &counts); err != nil || counts.Total != int64(len(want)) {
			t.Errorf("counts %q: %s %v", query, rec.Body, err)
		}
	}
}

func TestFilmJob_StoppedAndInterrupted(t *testing.T) {
	browser, err := motion.Find("")
	if err != nil {
		t.Skip(err)
	}
	s := mmServer(t)
	s.motionBrowser = func() (motion.Browser, error) { return browser, nil }
	writer := heldWriter{asked: make(chan struct{}, 1)}
	s.motionWriter = func(context.Context) (motion.Writer, motion.ModelInfo, error) { return writer, motion.ModelInfo{}, nil }
	v := newPiece(t, s, map[string]any{"look": "miniature"})
	base := "/api/music-motion/pieces/" + v.ID

	pieceViewIn(t, doJSON(t, s.Handler(), http.MethodPost, base+"/film", map[string]any{"listen": false}), http.StatusAccepted)
	<-writer.asked
	stopped := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodDelete, base+"/film", nil), http.StatusAccepted)
	if stopped.Film == nil || stopped.Film.Step != filmCancelled || stopped.State != pieceDraft {
		t.Fatalf("stopped %s %+v", stopped.State, stopped.Film)
	}
	// stopped, the piece is free; a film the server left half made reads as failed
	s.saveFilmState(v.ID, filmState{FilmStatus: FilmStatus{Step: "writing", StartedAt: time.Now()}})
	left := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodGet, base, nil), http.StatusOK)
	if left.Film.Step != filmFailed || left.Film.Error != filmInterrupted || left.State != pieceFailed || left.Error != filmInterrupted {
		t.Fatalf("interrupted %s %q %+v", left.State, left.Error, left.Film)
	}
	if rec := doJSON(t, s.Handler(), http.MethodDelete, base, nil); rec.Code != http.StatusNoContent {
		t.Fatal(rec.Code, rec.Body)
	}
}

func TestFilmJob_WhatIsLeft(t *testing.T) {
	ahead := map[string]float64{musicmotion.FilmHear: 200, musicmotion.FilmThink: 100, musicmotion.FilmDraw: 400}
	for _, c := range []struct {
		step        string
		done, total int
		gone        float64
		want        int // -1: not known
	}{
		{musicmotion.FilmThink, 0, 0, 40, 460},
		{musicmotion.FilmThink, 0, 0, 100, -1}, // past its forecast with nothing to count
		{musicmotion.FilmHear, 0, 0, 50, 650},
		{musicmotion.FilmDraw, 3, 100, 10, 390}, // too little drawn to say more than the forecast
		{musicmotion.FilmDraw, 50, 100, 150, 150},
		{filmDone, 0, 0, 0, -1},
	} {
		got := secondsLeft(ahead, c.step, c.done, c.total, c.gone)
		if (got == nil) != (c.want < 0) || got != nil && *got != c.want {
			t.Errorf("%s %d/%d after %v: %v, want %d", c.step, c.done, c.total, c.gone, got, c.want)
		}
	}
}
