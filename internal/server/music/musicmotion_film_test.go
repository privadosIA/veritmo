package music

import (
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"veritmo/internal/music/musicmotion"
	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/video/motion"
)

// filmWriter is the model of a film: it is asked for the plan and never for a scene.
type filmWriter struct{ planned, scenes atomic.Int32 }

func (w *filmWriter) Write(_ context.Context, system, _ string, _ int) (string, error) {
	if strings.Contains(system, "You plan a music video") {
		w.planned.Add(1)
		return "no plan today", nil
	}
	w.scenes.Add(1)
	return "no scene of yours is wanted", nil
}

// planOf reads the film plan of a piece.
func planOf(t *testing.T, s *testServer, id string) FilmPlanAnswer {
	t.Helper()
	var got FilmPlanAnswer
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/pieces/"+id+"/film-plan", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body, err)
	}
	return got
}

// plannedOf asks for a new plan and waits for it.
func plannedOf(t *testing.T, s *testServer, id string, body map[string]any) FilmPlanAnswer {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/music-motion/pieces/"+id+"/film-plan", body)
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"planning":true`) {
		t.Fatal(rec.Code, rec.Body)
	}
	for range 300 {
		if got := planOf(t, s, id); !got.Planning {
			return got
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the plan never ended")
	return FilmPlanAnswer{}
}

// A film has no scenes to write: they are the fixed rule's, also in a piece that keeps code a model wrote and a plan of an older version.
func TestFilmLooks_ScenesAreTheRulesAlsoInAnOldPiece(t *testing.T) {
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
	total := len(v.Script.Pieces)

	for _, req := range [][2]string{{http.MethodPost, "/scenes"}, {http.MethodPost, "/scenes/approve"}, {http.MethodDelete, "/scenes"}} {
		rec := doJSON(t, s.Handler(), req[0], base+req[1], map[string]any{})
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "made in a look") {
			t.Errorf("%s %s: %d %s", req[0], req[1], rec.Code, rec.Body)
		}
	}
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/music-motion/part-drafts", map[string]any{"scene": map[string]any{"piece": v.ID, "script_piece": "s01"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "made in a look") {
		t.Errorf("a draft of a scene: %d %s", rec.Code, rec.Body)
	}

	// what an older version left: the code of a scene a model wrote, and a plan with its "chorus" and a join that does nothing now
	if err := s.place(v.ID).WriteDoc("look_scenes", []byte(`{"s01":{"code":"window.oldScene = 1","by":"model","plan":"x"}}`)); err != nil {
		t.Fatal(err)
	}
	old := planOf(t, s, v.ID).FilmPlan
	old.Scenes[0].By, old.Scenes[1].By, old.Scenes[1].Repeats, old.Scenes[1].Join = looks.ByModel, "chorus", 0, "portal"
	raw, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.place(v.ID).WriteDoc(musicmotion.DocFilmPlan, raw); err != nil {
		t.Fatal(err)
	}
	if got := planOf(t, s, v.ID).FilmPlan.Scenes[1]; got.By != looks.ByModel || got.Join != "window" {
		t.Errorf("the old plan reads as by %q, join %q", got.By, got.Join)
	}
	if rec := doJSON(t, s.Handler(), http.MethodGet, base+"/frame?t=1", nil); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatal(rec.Code, rec.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, base+"/preview", map[string]any{}); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "motion.invalid") {
		t.Fatalf("preview %d %.300s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, base+"/render", nil); rec.Code != http.StatusAccepted {
		t.Fatal(rec.Code, rec.Body)
	}
	pages, _ := filepath.Glob(filepath.Join(s.Workspace.ProjectDir(v.ID), "motion", "*.html"))
	if len(pages) != total {
		t.Fatalf("%d pages for %d scenes", len(pages), total)
	}
	if page, _ := os.ReadFile(pages[0]); !strings.Contains(string(page), `name="veritmo-look" content="diagram"`) || strings.Contains(string(page), "oldScene") {
		t.Error("the page is not marked with its look, or draws the code a model wrote")
	}

	for range 300 {
		if _, busy := s.Workspace.ProjectBusy(v.ID); !busy {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	viewNow := func() PieceView {
		t.Helper()
		return pieceViewIn(t, doJSON(t, s.Handler(), http.MethodGet, base, nil), http.StatusOK)
	}
	drawn := viewNow()
	for range 100 {
		if drawn.State == "done" || drawn.State == "failed" {
			break
		}
		time.Sleep(100 * time.Millisecond)
		drawn = viewNow()
	}
	if drawn.Video == "" || drawn.Outdated {
		t.Fatalf("just drawn: state %q %q, video %q, outdated %v", drawn.State, drawn.Error, drawn.Video, drawn.Outdated)
	}
	// a new plan keeps the scene the person changed, unless all of it is asked for again
	changed := planOf(t, s, v.ID).FilmPlan
	changed.Scenes[1].Metaphor = "something else"
	if rec := doJSON(t, s.Handler(), http.MethodPut, base+"/film-plan", changed); rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body)
	}
	if now := viewNow(); now.Video == "" || !now.Outdated {
		t.Errorf("what is saved is not what was drawn: video %q, outdated %v", now.Video, now.Outdated)
	}
	before := writer.planned.Load()
	after := plannedOf(t, s, v.ID, map[string]any{})
	if after.Error != "" || writer.planned.Load() == before || len(after.FilmPlan.Places) == 0 {
		t.Fatalf("%q, asked %d times", after.Error, writer.planned.Load()-before)
	}
	if mine := after.FilmPlan.Scenes[1]; mine.By != looks.ByPerson || mine.Metaphor != "something else" {
		t.Fatalf("the person's scene after a new plan: %s %q", mine.By, mine.Metaphor)
	}
	all := plannedOf(t, s, v.ID, map[string]any{"all": true})
	if mine := all.FilmPlan.Scenes[1]; mine.By == looks.ByPerson || mine.Metaphor == "something else" {
		t.Fatalf("all of it: %s %q", mine.By, mine.Metaphor)
	}
	if writer.scenes.Load() != 0 {
		t.Errorf("the model was asked %d times for something that is not the plan", writer.scenes.Load())
	}
}

// The screen that edits a scene asks what a look can be made of.
func TestFilmLooks_WhatASceneCanBeMadeOf(t *testing.T) {
	s := mmServer(t)
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/looks/miniature", nil)
	var got LookDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body, err)
	}
	named := func(list []looks.Choice, name string) looks.Choice {
		for _, c := range list {
			if c.Name == name && c.Title.ES != "" && c.Title.EN != "" {
				return c
			}
		}
		t.Errorf("no %q with its names", name)
		return looks.Choice{}
	}
	if !slices.Contains(named(got.Pieces, "bed").Sets, "room") || slices.Contains(named(got.Pieces, "bed").Sets, "street") {
		t.Errorf("the sets of a bed: %v", named(got.Pieces, "bed").Sets)
	}
	if !slices.Contains(named(got.Gestures, "piano").Uses, "piano") || len(got.Joins) != 1 || named(got.Joins, "window").Needs != "" {
		t.Error("a movement does not say its piece, or a join is offered that does nothing in a set")
	}
	named(got.Shots, "orbit")
	named(got.Sets, "beach")
	named(got.Lights, "rain")
	if got.Still != "/api/music-motion/looks/miniature/still" || got.Name != "miniature" {
		t.Errorf("%q %q", got.Name, got.Still)
	}
	if rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/looks/nope", nil); rec.Code != http.StatusNotFound {
		t.Error(rec.Code, rec.Body)
	}
}

// A film is created vertical at 1080x1920 or 720x1280, and its pages and frames are those of a vertical one (add-vertical-films 2.4).
func TestFilmLooks_AVerticalPiece(t *testing.T) {
	browser, err := motion.Find("")
	if err != nil {
		t.Skip(err)
	}
	s := mmServer(t)
	s.motionBrowser = func() (motion.Browser, error) { return browser, nil }
	for _, size := range []string{"1080x1920", "720x1280"} {
		v := newPiece(t, s, map[string]any{"look": "diagram", "resolution": size})
		if got := fmt.Sprintf("%dx%d", v.Width, v.Height); got != size {
			t.Fatalf("created at %s, asked %s", got, size)
		}
		rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/pieces/"+v.ID+"/frame?t=1", nil)
		if rec.Code != http.StatusOK {
			t.Fatal(rec.Code, rec.Body)
		}
		picture, err := png.DecodeConfig(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%dx%d", picture.Width, picture.Height); got != size {
			t.Errorf("the frame of a piece of %s is %s", size, got)
		}
	}
}
