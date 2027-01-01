package music

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"veritmo/internal/music/musicmotion"
	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/music/songmap"
	"veritmo/internal/platform/events"
	"veritmo/internal/server/api"
	"veritmo/internal/server/workspace"
	"veritmo/internal/video/motion"
)

// refusedWith is the refusal of a request with its status and reason.
func refusedWith(t *testing.T, s *testServer, method, path string, body any, status int, reason string) api.APIErrorBody {
	t.Helper()
	rec := doJSON(t, s.Handler(), method, path, body)
	var got api.APIError
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != status || got.Error.Reason != reason {
		t.Errorf("%s %s %v: %d %s, not %d %s", method, path, body, rec.Code, rec.Body, status, reason)
	}
	return got.Error
}

// samplesOf decodes a sound file as it is, to floats.
func samplesOf(t *testing.T, path string) []float32 {
	t.Helper()
	raw, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-f", "f32le", "-").Output()
	if err != nil {
		t.Fatal(path, err)
	}
	out := make([]float32, len(raw)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	return out
}

func TestFilmVersion(t *testing.T) {
	browser, err := motion.Find("")
	if err != nil {
		t.Skip(err)
	}
	// read before the server moves to its own folder
	var takes map[string]looks.Move
	if raw, err := os.ReadFile("../../music/musicmotion/looks/figure.json"); err != nil || json.Unmarshal(raw, &takes) != nil {
		t.Fatal(err)
	}
	s := mmServer(t)
	s.motionBrowser = func() (motion.Browser, error) { return browser, nil }
	song := filepath.Join(s.ws.ProjectDir("songs"), "out", "songs", "night_drive.mp3")
	if b, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "aevalsrc=0.4*sin(2*PI*330*t)+0.2*sin(2*PI*7*t*t):d=60:s=44100", song).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, b)
	}

	v := newPiece(t, s, map[string]any{"look": "diagram"})
	base := "/api/music-motion/pieces/" + v.ID
	version := base + "/version"
	vertical := map[string]any{"format": "vertical"}
	refusedWith(t, s, http.MethodPost, version, vertical, http.StatusConflict, ReasonFilmNotPlanned)
	if rec := doJSON(t, s.Handler(), http.MethodPost, base+"/film", map[string]any{}); rec.Code != http.StatusAccepted {
		t.Fatal(rec.Code, rec.Body)
	}
	if got := filmOfPiece(t, s, v.ID); got.Film.Step != filmDone {
		t.Fatalf("%+v", got.Film)
	}

	// two scenes changed by hand, and a movement of the person's in one of them
	plan := planOf(t, s, v.ID).FilmPlan
	at := slices.IndexFunc(plan.Scenes, func(s looks.PlanScene) bool { return len(s.Lines) > 0 })
	if at < 0 || len(plan.Scenes) < 2 {
		t.Fatalf("%+v", plan.Scenes)
	}
	typed := "lo que yo quiero"
	plan.Scenes[at].Says = &typed
	other := (at + 1) % len(plan.Scenes)
	plan.Scenes[other].Light = "rain"
	if rec := doJSON(t, s.Handler(), http.MethodPut, base+"/film-plan", plan); rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body)
	}
	plan = planOf(t, s, v.ID).FilmPlan
	mine := looks.MinePrefix + "aaaaaaaaaaaa"
	plan.Scenes[at].Objects, plan.Scenes[at].Does = []string{looks.Figure}, mine
	plan.Moves = map[string]looks.Move{mine: takes["wave"]}
	if err := musicmotion.SaveFilmPlan(s.place(v.ID), plan); err != nil {
		t.Fatal(err)
	}
	original := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodGet, base, nil), http.StatusOK)

	refusedWith(t, s, http.MethodPost, version, map[string]any{"format": "horizontal"}, http.StatusUnprocessableEntity, ReasonVersionSameFormat)
	refusedWith(t, s, http.MethodPost, version, map[string]any{"format": "square"}, http.StatusUnprocessableEntity, ReasonVersionFormat)
	refusedWith(t, s, http.MethodPost, version, map[string]any{"format": "vertical", "from": 1}, http.StatusUnprocessableEntity, ReasonVersionBounds)
	refusedWith(t, s, http.MethodPost, version, map[string]any{"format": "vertical", "from": 0, "to": 100}, http.StatusUnprocessableEntity, musicmotion.ReasonExcerptOutOfSong)
	if e := refusedWith(t, s, http.MethodPost, version, map[string]any{"format": "vertical", "from": 0, "to": 5}, http.StatusUnprocessableEntity, musicmotion.ReasonExcerptLength); e.Values["min"] != 15.0 || e.Values["max"] != 60.0 {
		t.Errorf("the limits: %v", e.Values)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, version, "no"); rec.Code != http.StatusBadRequest {
		t.Error(rec.Code, rec.Body)
	}

	// the whole film, vertical
	whole := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodPost, version, vertical), http.StatusAccepted)
	if whole.ID == v.ID || whole.Width != 1080 || whole.Height != 1920 || whole.Look != "diagram" || whole.FromFilm != "" ||
		whole.VersionOf == nil || whole.VersionOf.ID != v.ID || whole.VersionOf.From != nil || whole.Excerpt != nil || whole.Film == nil || whole.Film.Step != musicmotion.FilmDraw {
		t.Fatalf("%+v %+v %+v", whole, whole.VersionOf, whole.Film)
	}
	if got := filmOfPiece(t, s, whole.ID); got.Film.Step != filmDone {
		t.Fatalf("%+v", got.Film)
	}
	copied := planOf(t, s, whole.ID).FilmPlan
	if len(copied.Scenes) != len(plan.Scenes) || copied.Moves[mine].Data != takes["wave"].Data || copied.Scenes[at].Does != mine {
		t.Fatalf("what was done by hand did not arrive: %+v", copied.Scenes[at])
	}
	for i := range copied.Scenes {
		if musicmotion.PlanFingerprint(copied.Scenes[i]) != musicmotion.PlanFingerprint(plan.Scenes[i]) {
			t.Errorf("scene %d is not that of the film: %+v", i+1, copied.Scenes[i])
		}
	}
	// neither changes with the other
	copied.Scenes[other].Light = "night"
	if rec := doJSON(t, s.Handler(), http.MethodPut, "/api/music-motion/pieces/"+whole.ID+"/film-plan", copied); rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body)
	}
	if after := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodGet, base, nil), http.StatusOK); after.Width != 1280 || after.VersionOf != nil ||
		planOf(t, s, v.ID).FilmPlan.Scenes[other].Light != "rain" || after.Video != original.Video {
		t.Errorf("the film changed: %+v", after)
	}

	// an excerpt of it
	part := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodPost, version, map[string]any{"format": "horizontal", "from": 0, "to": 30}), http.StatusAccepted)
	if part.Width != 1280 || part.VersionOf == nil || part.VersionOf.From == nil || part.VersionOf.To == nil {
		t.Fatalf("%+v %+v", part, part.VersionOf)
	}
	from, to := *part.VersionOf.From, *part.VersionOf.To
	if part.Excerpt == nil || math.Abs(part.Excerpt.From-from) > 0.001 || math.Abs(part.Excerpt.To-to) > 0.001 {
		t.Fatalf("%+v: %.3f to %.3f", part.Excerpt, from, to)
	}
	// each note has its code and its data
	coded := part.Film.CodedNotes
	if len(coded) != len(part.Film.Notes) || len(coded) == 0 || coded[0].Code != FilmNoteExcerptEstimated {
		t.Fatalf("%q %+v", part.Film.Notes, coded)
	}
	for i, one := range coded {
		if one.Text != part.Film.Notes[i] || one.Code == FilmNoteExcerptMoved && (one.Values["from"] != from || one.Values["asked_to"] != 30.0) {
			t.Errorf("%q: %+v", part.Film.Notes[i], one)
		}
	}
	got := filmOfPiece(t, s, part.ID)
	if got.Film.Step != filmDone || math.Abs(got.SongMap.Duration-(to-from)) > 0.001 || math.Abs(to-30) > 2 {
		t.Fatalf("%+v: %.3f to %.3f of %.3f", got.Film, from, to, got.SongMap.Duration)
	}
	for _, w := range got.SongMap.Words {
		if !slices.ContainsFunc(original.SongMap.Words, func(o songmap.Word) bool {
			return o.Text == w.Text && math.Abs(o.Start-from-w.Start) < 0.002 && math.Abs(o.End-from-w.End) < 0.002
		}) {
			t.Errorf("%q sounds at %.3f, which is not when it did", w.Text, w.Start)
		}
	}
	// its sound is that of the song, to the sample, but for how it comes in and goes out
	all, cut := samplesOf(t, song), samplesOf(t, filepath.Join(s.ws.ProjectDir(part.ID), "song.wav"))
	const rate = 44100
	first, last := int(math.Round(from*rate)), int(math.Round(to*rate))
	if len(cut) != last-first {
		t.Fatalf("%d samples, not %d", len(cut), last-first)
	}
	in, out := rate/100+2, rate/2 // the filter counts the fade from the sample before
	for i := in; i < len(cut)-out; i++ {
		if cut[i] != all[first+i] {
			t.Fatalf("sample %d is %g and the song's %g", i, cut[i], all[first+i])
		}
	}
	if math.Abs(float64(cut[len(cut)-1])) > 0.01 {
		t.Errorf("it does not go out: %g", cut[len(cut)-1])
	}
	// a version of the excerpt keeps its song
	again := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodPost, "/api/music-motion/pieces/"+part.ID+"/version", vertical), http.StatusAccepted)
	if got := filmOfPiece(t, s, again.ID); got.Film.Step != filmDone || got.VersionOf.ID != part.ID || got.VersionOf.From != nil || got.SongMap.Duration != to-from {
		t.Fatalf("%+v %+v", got.Film, got.VersionOf)
	}
	// a part of the song stays one in the other format, and in a version of that version, with its seconds in the whole song
	third := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodPost, "/api/music-motion/pieces/"+again.ID+"/version", map[string]any{"format": "horizontal"}), http.StatusAccepted)
	filmOfPiece(t, s, third.ID)
	for _, one := range []PieceView{again, third} {
		if one.Excerpt == nil || *one.Excerpt != *part.Excerpt {
			t.Errorf("%+v, not %+v", one.Excerpt, part.Excerpt)
		}
	}
	// and a part of a part counts from the start of the whole song
	inner := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodPost, "/api/music-motion/pieces/"+part.ID+"/version",
		map[string]any{"format": "vertical", "from": 13.4, "to": to - from}), http.StatusAccepted)
	filmOfPiece(t, s, inner.ID)
	if inner.Excerpt == nil || inner.VersionOf.From == nil || math.Abs(inner.Excerpt.From-(from+*inner.VersionOf.From)) > 0.002 ||
		math.Abs(inner.Excerpt.To-(from+*inner.VersionOf.To)) > 0.002 {
		t.Errorf("%+v %+v in %.3f", inner.Excerpt, inner.VersionOf, from)
	}
	if !slices.Equal(samplesOf(t, filepath.Join(s.ws.ProjectDir(again.ID), "song.wav")), cut) {
		t.Error("its sound is not that of the excerpt")
	}

	// stopped and gone on with: the plan is the same and no model is asked
	held := s.Workspace.Execute
	s.Workspace.Execute = func(ctx context.Context, rn workspace.ExecRun, em *events.Emitter) (string, error) {
		em.PipelineStart()
		<-ctx.Done()
		return "", ctx.Err()
	}
	stopped := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodPost, version, vertical), http.StatusAccepted)
	film := "/api/music-motion/pieces/" + stopped.ID + "/film"
	after := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodDelete, film, nil), http.StatusAccepted)
	if after.Film == nil || after.Film.Step != filmCancelled {
		t.Fatalf("%+v", after.Film)
	}
	s.Workspace.Execute = held
	s.motionWriter = func(context.Context) (motion.Writer, motion.ModelInfo, error) {
		t.Error("a model was asked for a version")
		return nil, motion.ModelInfo{}, errors.New("no")
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, film, map[string]any{}); rec.Code != http.StatusAccepted {
		t.Fatal(rec.Code, rec.Body)
	}
	if got := filmOfPiece(t, s, stopped.ID); got.Film.Step != filmDone {
		t.Fatalf("%+v", got.Film)
	}

	// what is proposed
	var proposed ExcerptsAnswer
	rec := doJSON(t, s.Handler(), http.MethodGet, base+"/excerpts?seconds=20", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &proposed); err != nil || rec.Code != http.StatusOK || len(proposed.Excerpts) == 0 || !proposed.WordsEstimated {
		t.Fatal(rec.Code, rec.Body, err)
	}
	refusedWith(t, s, http.MethodGet, base+"/excerpts?seconds=90", nil, http.StatusUnprocessableEntity, musicmotion.ReasonExcerptLength)
	for _, p := range proposed.Excerpts {
		t.Logf("%+v", p)
	}
	parts := newPiece(t, s, nil)
	refusedWith(t, s, http.MethodGet, "/api/music-motion/pieces/"+parts.ID+"/excerpts", nil, http.StatusNotFound, "")
	refusedWith(t, s, http.MethodPost, "/api/music-motion/pieces/"+parts.ID+"/version", vertical, http.StatusNotFound, "")

	// deleting one leaves the others
	if rec := doJSON(t, s.Handler(), http.MethodDelete, base, nil); rec.Code != http.StatusOK && rec.Code != http.StatusNoContent {
		t.Fatal(rec.Code, rec.Body)
	}
	if got := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/pieces/"+whole.ID, nil), http.StatusOK); got.VersionOf == nil {
		t.Errorf("%+v", got)
	}
}

func TestAPartOfAPartCountsFromTheWholeSong(t *testing.T) {
	a, b := 30.0, 60.0
	for _, piece := range []pieceInfo{
		{Excerpt: &SongPart{From: a, To: b}},
		{VersionOf: &VersionOf{ID: "one", From: &a, To: &b}}, // cut before `excerpt` was kept
	} {
		if got := piece.within(5.0004, 25); *got != (SongPart{From: 35, To: 55}) {
			t.Errorf("%+v", got)
		}
		if got := piece.songPart(); *got != (SongPart{From: a, To: b}) {
			t.Errorf("%+v", got)
		}
	}
	whole := pieceInfo{VersionOf: &VersionOf{ID: "one"}}
	if got := whole.songPart(); got != nil {
		t.Errorf("%+v", got)
	}
}
