package music

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"veritmo/internal/music/director"
	"veritmo/internal/project/config"
	"veritmo/internal/server/generation"
)

func castPNG(w, h int) []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)))
	return b.Bytes()
}

// castSong chops a song, writes a treatment with two cast members and the prompts of its pieces, and puts a prompt that names Evan in piece 1.
func castSong(t *testing.T, s *testServer) (directedFolder string) {
	t.Helper()
	model := &scriptedDirector{version: 1}
	s.directorSeam = func(context.Context, string) (director.Chatter, error) { return model, nil }
	chopped := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/treatment", map[string]any{})
	var d directionResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	tr := *d.Direction.Treatment
	tr.Approved = true
	tr.Cast = []director.CastMember{{Name: "Evan", Description: "a tall man in a blue coat", Singer: true}, {Name: "Mara", Description: "a woman in a red jacket"}}
	if rec := doJSON(t, s.Handler(), http.MethodPut, chopPath+"/treatment", tr); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/prompts", map[string]any{}); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPut, chopPath+"/prompts/1", map[string]any{"image_prompt": "Evan walks across a bridge at dusk, wide shot"}); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	return chopped.Folder
}

func TestCast_TheReferenceIsDrawnFromTheTextAndTheModelTheDashboardAsksFor(t *testing.T) {
	s := mmServer(t)
	castSong(t, s)
	var prompts, models []string
	s.castPicture = func(_ context.Context, prompt, _ string, _ int64, model string) ([]byte, string, error) {
		if model == "nope" {
			return nil, "", &generation.PictureModelError{Reason: "Nope is not installed"}
		}
		prompts, models = append(prompts, prompt), append(models, model)
		if model == "" {
			model = "the-default"
		}
		return castPNG(32, 48), model, nil
	}
	ref := chopPath + "/cast/Mara/reference"
	member := func(rec *httptest.ResponseRecorder) director.CastMember {
		t.Helper()
		if rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		var d directionResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &d)
		m, _, _ := d.Direction.Treatment.Member("Mara")
		return m
	}
	// the person's text replaces the description (the look and the plain background stay) and the model is the one asked for
	m := member(doJSON(t, s.Handler(), http.MethodPost, ref, map[string]any{"prompt": "an octopus in a sailor hat", "model": "image-edit-ideogram-4-6-q4"}))
	if strings.Contains(prompts[0], "red jacket") || !strings.HasPrefix(prompts[0], "an octopus in a sailor hat, full body") || !strings.Contains(prompts[0], "plain light grey background") {
		t.Errorf("the text replaces the description: %q", prompts[0])
	}
	if models[0] != "image-edit-ideogram-4-6-q4" || m.ReferenceModel != "image-edit-ideogram-4-6-q4" || m.ReferencePrompt != "an octopus in a sailor hat" || m.ReferenceSource != director.ReferenceGenerated {
		t.Errorf("the member says what drew it: %+v", m)
	}
	// drawing again with no text starts from the one kept; no model is the default one, and the member says which
	m = member(doJSON(t, s.Handler(), http.MethodPost, ref, nil))
	if !strings.HasPrefix(prompts[1], "an octopus in a sailor hat") || models[1] != "" || m.ReferenceModel != "the-default" {
		t.Errorf("again: %q %q %+v", prompts[1], models[1], m)
	}
	// an empty text forgets it: the description again
	m = member(doJSON(t, s.Handler(), http.MethodPost, ref, map[string]any{"prompt": ""}))
	if !strings.Contains(prompts[2], "a woman in a red jacket") || m.ReferencePrompt != "" {
		t.Errorf("empty: %q %+v", prompts[2], m)
	}
	// a model that cannot draw is a 422 with its reason, and the member keeps its picture, its model and its text
	before := m
	rec := doJSON(t, s.Handler(), http.MethodPost, ref, map[string]any{"prompt": "other", "model": "nope"})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Nope is not installed") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec = doJSON(t, s.Handler(), http.MethodGet, chopPath+"/direction", nil)
	var d directionResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if after, _, _ := d.Direction.Treatment.Member("Mara"); after != before {
		t.Errorf("a refused draw changed the member: %+v -> %+v", before, after)
	}
	// the person's own picture takes the model away
	if rec := putPicture(t, s, ref, castPNG(32, 48)); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec = doJSON(t, s.Handler(), http.MethodGet, chopPath+"/direction", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if own, _, _ := d.Direction.Treatment.Member("Mara"); own.ReferenceSource != director.ReferenceOwn || own.ReferenceModel != "" {
		t.Errorf("own: %+v", own)
	}
}

func putPicture(t *testing.T, s *testServer, path string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, path, bytes.NewReader(data))
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func TestCast_ReferencesAreMadeLookedAtApprovedAndKeptThroughAnEditOfTheText(t *testing.T) {
	s := mmServer(t)
	castSong(t, s)
	var prompts []string
	s.castPicture = func(_ context.Context, prompt, negative string, seed int64, model string) ([]byte, string, error) {
		prompts = append(prompts, prompt)
		return castPNG(32, 48), "the-default", nil
	}
	ref := chopPath + "/cast/Evan/reference"
	rec := doJSON(t, s.Handler(), http.MethodPost, ref, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if len(prompts) != 1 || !strings.Contains(prompts[0], "a tall man in a blue coat") || !strings.Contains(prompts[0], "plain light grey background") {
		t.Fatalf("the picture is drawn from the description on a plain background: %q", prompts)
	}
	var d directionResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if m := d.Direction.Treatment.Cast[0]; m.Reference != "evan.png" || m.ReferenceSource != director.ReferenceGenerated || d.Direction.Treatment.Cast[1].Reference != "" {
		t.Fatalf("cast = %+v", d.Direction.Treatment.Cast)
	}
	if rec := doJSON(t, s.Handler(), http.MethodGet, ref, nil); rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "image/png") {
		t.Errorf("looking at it: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	// the approval needs a picture of everyone
	if rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/cast/approve", nil); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Mara") {
		t.Fatalf("approving with a member missing: %d %s", rec.Code, rec.Body)
	}
	// Mara's own picture, not the one drawn: png only
	if rec := putPicture(t, s, chopPath+"/cast/Mara/reference", []byte("not a picture")); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a file that is not a picture: %d", rec.Code)
	}
	if rec := putPicture(t, s, chopPath+"/cast/Mara/reference", castPNG(40, 60)); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/cast/approve", nil); rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}
	// a client that edits the text and sends the cast back without the pictures keeps them and the approval; a changed description takes the approval back
	var cur director.Treatment
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	rec = doJSON(t, s.Handler(), http.MethodGet, chopPath+"/direction", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	cur = *d.Direction.Treatment
	if !cur.CastApproved {
		t.Fatal("the cast is approved")
	}
	cur.Logline = cur.Logline + " (edited)"
	for i := range cur.Cast {
		cur.Cast[i].Reference, cur.Cast[i].ReferenceSource = "", ""
	}
	cur.CastApproved = false
	rec = doJSON(t, s.Handler(), http.MethodPut, chopPath+"/treatment", cur)
	d = directionResponse{}
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if t2 := d.Direction.Treatment; t2.Cast[0].Reference != "evan.png" || t2.Cast[1].Reference != "mara.png" || t2.Cast[1].ReferenceSource != director.ReferenceOwn || !t2.CastApproved {
		t.Fatalf("an edit of the text must keep the pictures and their approval: %+v approved=%v", t2.Cast, t2.CastApproved)
	}
	cur = *d.Direction.Treatment
	cur.Cast[0].Description = "a short man in a green coat"
	rec = doJSON(t, s.Handler(), http.MethodPut, chopPath+"/treatment", cur)
	d = directionResponse{}
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if d.Direction.Treatment.CastApproved {
		t.Error("a changed description takes the approval of the cast back")
	}
	// a new picture takes it back too
	doJSON(t, s.Handler(), http.MethodPost, chopPath+"/cast/approve", nil)
	rec = doJSON(t, s.Handler(), http.MethodPost, ref, nil)
	d = directionResponse{}
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if d.Direction.Treatment.CastApproved {
		t.Error("a new reference takes the approval of the cast back")
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/cast/Nobody/reference", nil); rec.Code != http.StatusNotFound {
		t.Errorf("a member that is not in the cast: %d", rec.Code)
	}
}

// chainsAcrossPieces lists the scenes that go on from a scene of ANOTHER piece (depends_on). A piece too long for one clip is cut into parts of
// its own (p004a, p004b) and the second goes on from the first: that is not a chain between pieces, and where a piece is cut in two depends on
// the beats of the song, which the analysis of a pure tone leaves to the arithmetic of the machine (the Mac's M-series gives other beats than x86).
func chainsAcrossPieces(yaml string) []string {
	piece := regexp.MustCompile(`^p(\d+)`)
	var out []string
	id := ""
	for _, line := range strings.Split(yaml, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- "))
		if v, ok := strings.CutPrefix(line, "id: "); ok {
			id = v
		} else if v, ok := strings.CutPrefix(line, "depends_on: "); ok {
			a, b := piece.FindStringSubmatch(id), piece.FindStringSubmatch(v)
			if a == nil || b == nil || a[1] != b[1] {
				out = append(out, id+" <- "+v)
			}
		}
	}
	return out
}

func TestCast_AVideoWithContinuityCastNeedsApprovedReferencesAndStartsShotsFromThem(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	folder := castSong(t, s)
	s.castPicture = func(context.Context, string, string, int64, string) ([]byte, string, error) {
		return castPNG(32, 48), "", nil
	}
	var engineAsked []string
	s.retouchDefaults = func(engine string) (*config.Retouch, error) {
		engineAsked = append(engineAsked, engine)
		return &config.Retouch{ModelSet: config.ModelSet{DiffusionModel: "models/k.gguf", VAE: "models/ae.safetensors", ClipL: "models/c.safetensors", T5XXL: "models/t.safetensors"}}, nil
	}
	root := t.TempDir()
	t.Chdir(root)
	os.MkdirAll(filepath.Join(root, "models", "video"), 0o755)
	for _, f := range []string{"k.gguf", "ae.safetensors", "c.safetensors", "t.safetensors"} {
		os.WriteFile(filepath.Join(root, "models", f), []byte("stub"), 0o644)
	}
	yaml := songProjectBase
	for _, f := range []string{"diffusion_model", "llm", "vae", "audio_vae", "connectors"} {
		rel := filepath.Join("models", "video", f+".bin")
		os.WriteFile(filepath.Join(root, rel), []byte("stub"), 0o644)
		yaml = strings.Replace(yaml, "    frames: 121\n", "    frames: 121\n    "+f+": "+rel+"\n", 1)
	}
	project := func(continuity string) (int, songProjectOut, string) {
		rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/project", map[string]any{"yaml": yaml, "dry_run": true, "continuity": continuity})
		var out songProjectOut
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out, rec.Body.String()
	}
	if code, _, body := project("cast"); code != http.StatusUnprocessableEntity || !strings.Contains(body, "no reference picture") {
		t.Fatalf("without references: %d %s", code, body)
	}
	doJSON(t, s.Handler(), http.MethodPost, chopPath+"/cast/Evan/reference", nil)
	doJSON(t, s.Handler(), http.MethodPost, chopPath+"/cast/Mara/reference", nil)
	if code, _, body := project("cast"); code != http.StatusUnprocessableEntity || !strings.Contains(body, "not approved") {
		t.Fatalf("before the approval: %d %s", code, body)
	}
	if code, _, body := project("sideways"); code != http.StatusUnprocessableEntity || !strings.Contains(body, "look, cast, continuous or keyframes") {
		t.Fatalf("an unknown continuity: %d %s", code, body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/cast/approve", nil); rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}
	code, out, body := project("cast")
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if !strings.Contains(out.YAML, "retouch: cast-evan.png") || !strings.Contains(out.YAML, "Redraw this person, Evan") || !strings.Contains(out.YAML, "diffusion_model: models/k.gguf") {
		t.Errorf("piece 1 must redraw Evan's picture with the editing model:\n%s", out.YAML)
	}
	if strings.Contains(out.YAML, "retouch: cast-mara.png") && !strings.Contains(out.YAML, "Mara") {
		t.Errorf("Mara is only redrawn in the pieces that show her:\n%s", out.YAML)
	}
	// the editing engine is the default unless the request names one, and a name the server does not know is its error to give (422)
	if rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/project", map[string]any{"yaml": yaml, "dry_run": true, "continuity": "cast", "retouch_engine": "ideogram"}); rec.Code != http.StatusOK {
		t.Fatalf("retouch_engine ideogram: %d %s", rec.Code, rec.Body)
	}
	if n := len(engineAsked); n < 2 || engineAsked[n-1] != "ideogram" || engineAsked[n-2] != "" {
		t.Errorf("engines asked: %q: the default is empty and the request's name goes through", engineAsked)
	}
	// continuous is cast with the pieces of a section chained: the same checks, and the piece after another goes on from it
	if code, chained, body := project("continuous"); code != http.StatusOK || !strings.Contains(chained.YAML, "depends_on:") || !strings.Contains(chained.YAML, "refresh: cast-") || !strings.Contains(body, `"continues"`) {
		t.Errorf("continuity continuous chains the pieces of a section: %d\n%s", code, body)
	}
	// without a choice, a chain refreshes its clips with Kontext or Qwen (the refresh is worse with Ideogram, measured); asked by name, Ideogram goes through
	before := len(engineAsked)
	project("continuous")
	if len(engineAsked) != before+1 || engineAsked[before] != "kontext" {
		t.Errorf("continuous without a choice asks for kontext first: %q", engineAsked[before:])
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/project", map[string]any{"yaml": yaml, "dry_run": true, "continuity": "continuous", "retouch_engine": "ideogram"}); rec.Code != http.StatusOK || engineAsked[len(engineAsked)-1] != "ideogram" {
		t.Errorf("continuous asked for ideogram: %d %q", rec.Code, engineAsked)
	}
	// chain_clips: with 1 every piece (one clip each here) starts again and the warnings say so; a negative number is refused
	rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/project", map[string]any{"yaml": yaml, "dry_run": true, "continuity": "continuous", "chain_clips": 1})
	var chained songProjectOut
	_ = json.Unmarshal(rec.Body.Bytes(), &chained)
	if rec.Code != http.StatusOK || len(chainsAcrossPieces(chained.YAML)) > 0 || !strings.Contains(rec.Body.String(), "starts again from its own picture") {
		t.Errorf("chain_clips 1: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/project", map[string]any{"yaml": yaml, "dry_run": true, "continuity": "continuous", "chain_clips": -1}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "chain_clips") {
		t.Errorf("a negative chain_clips: %d %s", rec.Code, rec.Body)
	}
	// keyframes: every clip has its own redrawn picture and ends on the next one's (end_from), nothing goes on from another clip's frame
	if code, keyed, body := project("keyframes"); code != http.StatusOK || !strings.Contains(keyed.YAML, "end_from:") || strings.Contains(keyed.YAML, "depends_on") || !strings.Contains(body, `"ends_on"`) {
		t.Errorf("continuity keyframes: %d\n%s", code, body)
	}
	if _, plain, _ := project("cast"); len(chainsAcrossPieces(plain.YAML)) > 0 {
		t.Errorf("continuity cast chains nothing:\n%s", plain.YAML)
	}
	if _, plain, _ := project("look"); strings.Contains(plain.YAML, "retouch") {
		t.Errorf("continuity look makes no retouch:\n%s", plain.YAML)
	}
	// created for real: the pictures are in the new project's sources
	rec = doJSON(t, s.Handler(), http.MethodPost, chopPath+"/project", map[string]any{"id": "with-cast", "yaml": yaml, "continuity": "cast"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	got, err := os.ReadFile(filepath.Join(s.ws.ProjectDir("with-cast"), "sources", "cast-evan.png"))
	if err != nil || !bytes.Equal(got, castPNG(32, 48)) {
		t.Errorf("the reference of Evan must be in the project's sources: %v", err)
	}
	_ = folder
}
