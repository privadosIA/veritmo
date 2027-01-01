package generation

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/music/musicmotion/gestures"
	"veritmo/internal/music/musicmotion/looks/skeleton"
	"veritmo/internal/video/videoedit"
)

// okAge stands in for the judge of the age: the server only asks whether there is one; the check itself is of the run.
type okAge struct{}

func (okAge) Ready(context.Context) error                             { return nil }
func (okAge) Check(context.Context, []byte, [][]byte) (string, error) { return "", nil }

func testCard(index, total, free int) videoedit.Card {
	return videoedit.Card{Index: string(rune('0' + index)), Name: "card " + string(rune('0'+index)), TotalMB: total, FreeMB: free}
}

func testCards(cards ...videoedit.Card) func() ([]videoedit.Card, error) {
	return func() ([]videoedit.Card, error) { return cards, nil }
}

// keptWave keeps a movement of the given seconds in which the figure stands still.
func keptWave(t *testing.T, s *testServer, seconds int) string {
	t.Helper()
	n := seconds * gestures.MotionFPS
	m := gestures.Motion{Root: make([]float32, n*3), Turns: make([]float32, n*skeleton.Joints*4)}
	for f := range n {
		m.Root[f*3+1] = 1
	}
	for i := 3; i < len(m.Turns); i += 4 {
		m.Turns[i] = 1
	}
	kept, err := gestures.NewStore(s.Workspace.Store()).Keep(gestures.Movement{Title: "still", Say: "quieto", Motion: m})
	if err != nil {
		t.Fatal(err)
	}
	return kept.ID
}

func TestMotionControlRequest_AKeptMovementNeedsNoVideoAndNoVisionService(t *testing.T) {
	s := videoEditServer(t)
	s.Stack.VideoEdit.SetVision(&fakeVision{ready: false})
	var got videoedit.Job
	s.Stack.VideoEdit.Register(videoedit.MotionControl, videoedit.Impl{Run: func(_ context.Context, job videoedit.Job) (videoedit.Result, error) {
		got = job
		if err := os.WriteFile(filepath.Join(job.OutDir, "result.mp4"), []byte("mp4"), 0o644); err != nil {
			return videoedit.Result{}, err
		}
		return videoedit.Result{File: "result.mp4", Format: "mp4"}, nil
	}})
	id := keptWave(t, s, 8)
	picture := pngBytes(480, 866)

	rec := postVideoEdit(t, s, map[string]any{"tool": "motion-control", "gesture": id}, nil, picture)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	v := waitVideoEdit(t, s, decodeVideoEdit(t, rec).ID, GenDone)
	if v.Request.Gesture != id || v.ExpectedSeconds <= 0 {
		t.Errorf("the view: gesture %q, expected %d s", v.Request.Gesture, v.ExpectedSeconds)
	}
	if got.Video != "" || got.Motion != "" || got.Gesture == "" || videoedit.Int(got.Settings, "seconds") != 5 {
		t.Errorf("the job: %+v", got)
	}
	// the project keeps its own copy of the movement
	raw, err := os.ReadFile(got.Gesture)
	if err != nil {
		t.Fatal(err)
	}
	if poses, err := videoedit.KeptPoses(raw); err != nil || len(poses) < 8*videoedit.MotionFPS-4 || len(poses) > 8*videoedit.MotionFPS {
		t.Errorf("the copy: %d poses, %v", len(poses), err)
	}

	for _, tc := range []struct {
		name  string
		req   map[string]any
		video []byte
		cards []videoedit.Card
		code  int
		want  string
	}{
		{"unknown", map[string]any{"tool": "motion-control", "gesture": "000000000000"}, nil, nil, 422, "not one of the kept"},
		{"with a video", map[string]any{"tool": "motion-control", "gesture": id}, clip, nil, 422, "one of the video"},
		{"another tool", map[string]any{"tool": "scale", "gesture": id}, nil, nil, 422, "does not take a gesture"},
		{"past the end", map[string]any{"tool": "motion-control", "gesture": id, "settings": map[string]any{"start": 7}}, nil, nil, 422, "motion control needs 2"},
		{"longer than what is left", map[string]any{"tool": "motion-control", "gesture": id, "settings": map[string]any{"start": 4, "seconds": 5}}, nil, nil, 422, "fills 4 s"},
		{"more than the card makes", map[string]any{"tool": "motion-control", "gesture": id, "settings": map[string]any{"seconds": 10}}, nil,
			[]videoedit.Card{testCard(0, 12282, 11700)}, 422, "up to 6 s"},
		{"the memory is taken", map[string]any{"tool": "motion-control", "gesture": id}, nil,
			[]videoedit.Card{testCard(0, 16311, 9000)}, 422, "does not fit"},
		{"a shorter one fits", map[string]any{"tool": "motion-control", "gesture": id}, nil,
			[]videoedit.Card{testCard(0, 16311, 11700)}, 422, "send `seconds`"},
		{"a video without the vision service", map[string]any{"tool": "motion-control"}, clip, nil, 503, "from a video"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.Stack.VideoEdit.Cards = testCards(testCard(1, 16311, 15800))
			if tc.cards != nil {
				s.Stack.VideoEdit.Cards = testCards(tc.cards...)
			}
			rec := postVideoEdit(t, s, tc.req, tc.video, picture)
			if rec.Code != tc.code || !strings.Contains(rec.Body.String(), tc.want) {
				t.Errorf("got %d %s, want %d with %q", rec.Code, rec.Body, tc.code, tc.want)
			}
		})
	}
	if entries, _ := os.ReadDir(s.ProjectsDir); len(managedOf(entries, videoPrefix)) != 1 {
		t.Errorf("a refused request left a project: %v", managedOf(entries, videoPrefix))
	}
}

func TestMotionControlOptions_SayWhatEachCardMakes(t *testing.T) {
	s := videoEditServer(t)
	s.Stack.VideoEdit.SetVision(&fakeVision{ready: false})
	s.Stack.VideoEdit.Cards = testCards(testCard(0, 12282, 11700), testCard(1, 16311, 15800), testCard(2, 8192, 8000), testCard(3, 4096, 4000))
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/video-edits/options", nil)
	var out struct {
		Tools []videoEditToolView `json:"tools"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	var mc videoEditToolView
	for _, tool := range out.Tools {
		if tool.ID == videoedit.MotionControl {
			mc = tool
		}
	}
	if !mc.AcceptsGesture || len(mc.Cards) != 3 {
		t.Fatalf("%+v", mc)
	}
	for i, want := range []struct {
		engine  string
		lengths int
		worse   bool
	}{{videoedit.EngineVace14B, 5, false}, {videoedit.EngineVace14B, 17, false}, {videoedit.EngineVace13, 1, true}} {
		c := mc.Cards[i]
		if c.Engine != want.engine || len(c.Lengths) != want.lengths || c.Worse != want.worse {
			t.Errorf("card %d: %+v", i, c)
		}
		for _, l := range c.Lengths {
			if l.ExpectedSeconds <= 0 {
				t.Errorf("card %d: no forecast for %d s", i, l.Seconds)
			}
		}
	}
	if mc.Sources["video"].Available || mc.Sources["video"].Reason == "" || !mc.Sources["gesture"].Available {
		t.Errorf("sources: %+v", mc.Sources)
	}
}

// The options and the request give one account: the reason of a length that cannot be made is the sentence of the 422, word for word, and a length with
// no reason is accepted.
func TestMotionControl_TheOptionsAndTheRequestSayTheSame(t *testing.T) {
	s := videoEditServer(t)
	s.Stack.VideoEdit.SetVision(&fakeVision{ready: false})
	id := keptWave(t, s, 8)
	lengths := func(cards ...videoedit.Card) []motionCardView {
		s.Stack.VideoEdit.Cards = testCards(cards...)
		var out struct {
			Tools []videoEditToolView `json:"tools"`
		}
		if err := json.Unmarshal(doJSON(t, s.Handler(), http.MethodGet, "/api/video-edits/options", nil).Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		for _, tool := range out.Tools {
			if tool.ID == videoedit.MotionControl {
				return tool.Cards
			}
		}
		t.Fatal("no motion control")
		return nil
	}
	at := func(c motionCardView, seconds int) motionLengthView {
		for _, l := range c.Lengths {
			if l.Seconds == seconds {
				return l
			}
		}
		t.Fatalf("no length of %d s on %s", seconds, c.Card)
		return motionLengthView{}
	}

	// one card with its memory taken by something else: 5 s does not fit, 2 s neither
	card := testCard(0, 16311, 9000)
	view := lengths(card)
	five := at(view[0], 5)
	if view[0].FreeMB != 9000 || five.NeededMB != videoedit.NeededFreeMB(5) || five.Reason == "" || five.Chosen {
		t.Fatalf("%+v %+v", view[0].FreeMB, five)
	}
	rec := postVideoEdit(t, s, map[string]any{"tool": "motion-control", "gesture": id, "settings": map[string]any{"seconds": 5}}, nil, pngBytes(480, 866))
	var refused struct {
		Error struct {
			Message string         `json:"message"`
			Reason  string         `json:"reason"`
			Values  map[string]any `json:"values"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &refused); err != nil || rec.Code != http.StatusUnprocessableEntity || refused.Error.Message != five.Reason {
		t.Errorf("the request says %d %q, the options %q", rec.Code, refused.Error.Message, five.Reason)
	}
	if five.ReasonCode != videoedit.ReasonMemory || refused.Error.Reason != videoedit.ReasonMemory || refused.Error.Values["free_mb"] != 9000.0 ||
		refused.Error.Values["needed_mb"] != float64(videoedit.NeededFreeMB(5)) {
		t.Errorf("codes: options %q, request %q %v", five.ReasonCode, refused.Error.Reason, refused.Error.Values)
	}

	// two cards, the big one full: a short clip would take the other, a long one is refused on both and the request says one of the two reasons
	view = lengths(testCard(0, 12282, 11700), testCard(1, 16311, 9000))
	if short := at(view[0], 2); short.Reason != "" || !short.Chosen || at(view[1], 2).Chosen {
		t.Errorf("2 s: %+v, %+v", short, at(view[1], 2))
	}
	big := at(view[1], 10)
	if big.Reason == "" || big.Chosen {
		t.Errorf("10 s on the full card: %+v", big)
	}
	if small := at(view[0], 6); small.Reason != "" || !small.Chosen {
		t.Errorf("6 s joined on the free one: %+v", small)
	}
}

func TestMotionChoice_ACardFilledFromOutsideDoesNotWinOverOneToQueueOn(t *testing.T) {
	cards := []videoedit.Card{testCard(0, 12282, 900), testCard(1, 16311, 500)}
	got, err := motionChoice(cards, map[string]bool{"1": true}, 2)
	if err != nil || got.Index != "1" {
		t.Errorf("card %q, %v: it should wait for the card a run holds", got.Index, err)
	}
	if _, err := motionChoice(cards, nil, 2); err == nil || !strings.Contains(err.Error(), "does not fit") {
		t.Errorf("with both full: %v", err)
	}
}

func TestMotionControl_EveryRefusalHasACode(t *testing.T) {
	s := videoEditServer(t)
	s.Stack.VideoEdit.SetVision(&fakeVision{ready: false})
	id := keptWave(t, s, 8)
	s.Stack.VideoEdit.Cards = testCards(testCard(0, 12282, 11700))
	for _, x := range []struct {
		name, code string
		body       map[string]any
		values     []string
	}{
		{"a gesture that is not kept", videoedit.ReasonMovementUnknown, map[string]any{"gesture": "nope"}, nil},
		{"longer than the card", videoedit.ReasonMaxLength, map[string]any{"gesture": id, "settings": map[string]any{"seconds": 10}}, []string{"max_seconds"}},
		{"longer than the movement", videoedit.ReasonMovementShort, map[string]any{"gesture": id, "settings": map[string]any{"seconds": 6, "start": 5}}, []string{"fills_seconds", "start_seconds", "asked_seconds"}},
		{"a motion that is not there", videoedit.ReasonMovementUnknown, map[string]any{"motion": "nope"}, nil},
	} {
		x.body["tool"] = "motion-control"
		rec := postVideoEdit(t, s, x.body, nil, pngBytes(480, 866))
		var out struct {
			Error struct {
				Reason string         `json:"reason"`
				Values map[string]any `json:"values"`
			} `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Error.Reason != x.code {
			t.Errorf("%s: %d %s", x.name, rec.Code, rec.Body)
			continue
		}
		for _, v := range x.values {
			if _, ok := out.Error.Values[v]; !ok {
				t.Errorf("%s: no %s in %v", x.name, v, out.Error.Values)
			}
		}
	}

	// the tool itself, with its real availability (the server of the tests stands in for it): a card too small for it
	real := videoedit.NewCatalog()
	real.Cards = testCards(testCard(0, 4096, 4000))
	impl, _ := real.ImplOf(videoedit.MotionControl)
	s.Stack.VideoEdit.Register(videoedit.MotionControl, impl)
	s.Stack.VideoEdit.Cards = real.Cards
	var out struct {
		Tools []videoEditToolView `json:"tools"`
	}
	if err := json.Unmarshal(doJSON(t, s.Handler(), http.MethodGet, "/api/video-edits/options", nil).Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	for _, tool := range out.Tools {
		if tool.ID != videoedit.MotionControl {
			continue
		}
		if tool.ReasonCode != videoedit.ReasonNoCard || tool.ReasonValues["total_mb"] != 4096.0 {
			t.Errorf("the tool: %q %v (%s)", tool.ReasonCode, tool.ReasonValues, tool.Reason)
		}
		if v := tool.Sources["video"]; v.ReasonCode != videoedit.ReasonVision {
			t.Errorf("the video source: %+v", v)
		}
	}
}
