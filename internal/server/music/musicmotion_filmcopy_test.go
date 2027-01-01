package music

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"veritmo/internal/music/musicmotion"
	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/platform/events"
	"veritmo/internal/server/workspace"
	"veritmo/internal/video/motion"
)

// A film is copied to a piece made of parts: the film without its letter behind, and what each scene reads as its own part over it.
func TestFilmLooks_ACopyEditedByParts(t *testing.T) {
	browser, err := motion.Find("")
	if err != nil {
		t.Skip(err)
	}
	s := mmServer(t)
	s.motionBrowser = func() (motion.Browser, error) { return browser, nil }
	// the runs of this server draw nothing: here they keep a real video of the length of the song, which is what a copy reads
	s.Workspace.Execute = func(ctx context.Context, rn workspace.ExecRun, em *events.Emitter) (string, error) {
		em.PipelineStart()
		out := "out/" + rn.Rec.Project + ".mp4"
		if err := os.MkdirAll(filepath.Join(rn.Dir, "out"), 0o755); err != nil {
			return "", err
		}
		if b, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=gray:s=320x180:r=10:d=21", "-pix_fmt", "yuv420p",
			filepath.Join(rn.Dir, filepath.FromSlash(out))).CombinedOutput(); err != nil {
			return "", fmt.Errorf("%v %s", err, b)
		}
		em.Done(out)
		return out, nil
	}
	for _, look := range []string{looks.Diagram, looks.Comic} {
		t.Run(look, func(t *testing.T) { copyByParts(t, s, look) })
	}
	// of a vertical film the copy is vertical too, and its line keeps to the strip the film's did
	t.Run("vertical", func(t *testing.T) {
		v := newPiece(t, s, map[string]any{"look": looks.Diagram, "resolution": "1080x1920"})
		started := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodPost, "/api/music-motion/pieces/"+v.ID+"/editable-copy", nil), http.StatusAccepted)
		if got := filmOfPiece(t, s, started.ID); got.Film.Step != filmDone || got.Width != 1080 || got.Height != 1920 {
			t.Fatalf("%+v %dx%d", got.Film, got.Width, got.Height)
		}
		if copied, ok := s.readPiece(started.ID); !ok || !stripped(copied) {
			t.Error("the line of the copy is not kept clear of the apps")
		}
		if film, ok := s.readPiece(v.ID); !ok || stripped(film) {
			t.Error("a film draws its own line")
		}
	})
}

// copyByParts makes a film in a look, changes a scene and copies it to a piece edited by parts.
func copyByParts(t *testing.T, s *testServer, look string) {
	v := newPiece(t, s, map[string]any{"look": look})
	base := "/api/music-motion/pieces/" + v.ID

	// one phrase and the typeface of one scene are changed in the film
	plan := planOf(t, s, v.ID).FilmPlan
	at := slices.IndexFunc(plan.Scenes, func(s looks.PlanScene) bool { return len(s.Lines) > 0 })
	if at < 0 {
		t.Fatal("no scene sings")
	}
	typed := "lo que yo quiero leer"
	plan.Scenes[at].Says = &typed
	plan.Scenes[at].Lettering = &looks.Lettering{Font: "bebas-neue", Place: looks.PlaceAbove}
	if rec := doJSON(t, s.Handler(), http.MethodPut, base+"/film-plan", plan); rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body)
	}
	plan = planOf(t, s, v.ID).FilmPlan

	if rec := doJSON(t, s.Handler(), http.MethodPost, base+"/editable-copy", "no"); rec.Code != http.StatusBadRequest {
		t.Errorf("a body that is not an object: %d %s", rec.Code, rec.Body)
	}
	started := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodPost, base+"/editable-copy", map[string]any{"big_word": false}), http.StatusAccepted)
	copied := "/api/music-motion/pieces/" + started.ID
	if started.ID == v.ID || started.Look != "" || started.FromFilm != v.ID || started.Film == nil || started.Film.Step != musicmotion.FilmDraw {
		t.Fatalf("the copy: %+v %+v", started, started.Film)
	}
	// while its video is drawn it takes no change
	if rec := doJSON(t, s.Handler(), http.MethodPost, copied+"/render", map[string]any{}); rec.Code != http.StatusConflict {
		t.Errorf("a render while the copy is made: %d %s", rec.Code, rec.Body)
	}
	got := filmOfPiece(t, s, started.ID)
	if got.Film.Step != filmDone || got.State != pieceDraft || got.Video != "" {
		t.Fatalf("made %s %q %+v", got.State, got.Video, got.Film)
	}

	script := got.Script
	// the comic's line stands in a box that is not copied: over the drawing its words are light with a dark halo
	if look == looks.Comic && (got.Design.Design.Dark != "#0d0a0e" || got.Design.Design.Light != "#fbf2dc") {
		t.Errorf("the colours of the copy: %+v", got.Design.Design)
	}
	if script.Look != "" || len(script.Pieces) != len(plan.Scenes) || len(script.Video) != 1 {
		t.Fatalf("%d pieces for %d scenes, %d video items", len(script.Pieces), len(plan.Scenes), len(script.Video))
	}
	if it := script.Video[0]; it.Start != 0 || it.End != got.SongMap.Duration {
		t.Errorf("the video runs from %.2f to %.2f of %.2f s", it.Start, it.End, got.SongMap.Duration)
	}
	if fi, err := os.Stat(filepath.Join(s.ws.ProjectDir(started.ID), "sources", script.Video[0].Clip)); err != nil || fi.Size() == 0 {
		t.Fatal("the film is not kept in the copy: ", err)
	}
	for i, p := range script.Pieces {
		if reads := len(plan.Scenes[i].Read()) > 0; reads != (len(p.Lines) > 0) || p.Part != musicmotion.FilmCopyPart {
			t.Errorf("scene %d reads %v and its piece has %d lines and part %q", i+1, reads, len(p.Lines), p.Part)
		}
	}
	var words []string
	for _, l := range script.Pieces[at].Lines {
		text, _ := musicmotion.LineText(l, *got.SongMap)
		words = append(words, text)
	}
	if strings.Join(words, " ") != typed {
		t.Errorf("the scene reads %q, not %q", words, typed)
	}
	if o := script.Pieces[at].Design; o == nil || o.Display != "bebas-neue" || o.VerseLayout == nil || o.VerseLayout.Position != musicmotion.VersePositionTop {
		t.Errorf("the letter of the scene: %+v", o)
	}

	// the film is as it was, and the copy takes what a film refuses
	if after := planOf(t, s, v.ID).FilmPlan; !after.Lettered() || after.Scenes[at].Says == nil {
		t.Error("the plan of the film changed")
	}
	if film := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodGet, base, nil), http.StatusOK); film.Video != "" || film.Film != nil || film.Look != look {
		t.Errorf("the film changed: %q %+v", film.Video, film.Film)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPut, copied+"/script", script); rec.Code != http.StatusOK {
		t.Fatalf("the script of the copy: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, copied+"/render", map[string]any{}); rec.Code != http.StatusAccepted {
		t.Fatalf("render of the copy: %d %s", rec.Code, rec.Body)
	}
	var drawn PieceView
	for range 900 {
		if drawn = pieceViewIn(t, doJSON(t, s.Handler(), http.MethodGet, copied, nil), http.StatusOK); drawn.State == pieceDone || drawn.State == pieceFailed {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if drawn.State != pieceDone || drawn.Video == "" {
		t.Fatalf("the copy drawn: %s %q", drawn.State, drawn.Error)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, copied+"/editable-copy", nil); rec.Code != http.StatusNotFound {
		t.Errorf("a copy of a copy: %d %s", rec.Code, rec.Body)
	}

	// a film with no letter that is drawn is not drawn again: its video is the one of the copy
	off := false
	plan.Letter = &off
	if rec := doJSON(t, s.Handler(), http.MethodPut, base+"/film-plan", plan); rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, base+"/film", map[string]any{"listen": false}); rec.Code != http.StatusAccepted {
		t.Fatal(rec.Code, rec.Body)
	}
	if done := filmOfPiece(t, s, v.ID); done.Film.Step != filmDone {
		t.Fatalf("the film: %+v", done.Film)
	}
	second := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodPost, base+"/editable-copy", nil), http.StatusAccepted)
	if second.ID == started.ID || second.Film == nil || second.Film.Step != filmDone || second.State != pieceDraft {
		t.Fatalf("the second copy: %s %+v", second.State, second.Film)
	}
	for i, p := range second.Script.Pieces {
		if len(p.Lines) > 0 {
			t.Errorf("a film with no letter: scene %d of its copy reads something", i+1)
		}
	}
}
