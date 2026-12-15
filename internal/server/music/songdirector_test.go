package music

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"veritmo/internal/assistant/assist"
	"veritmo/internal/platform/settings"

	"veritmo/internal/music/director"
)

// scriptedDirector answers like a model that follows the format: the same treatment, and for each piece it is asked about a prompt that names the piece
// and the version of the answer (so a rewrite is told from the first writing).
type scriptedDirector struct {
	version int
	calls   int
	fail    bool
	asked   []string
}

var askedPiece = regexp.MustCompile(`(?m)^(\d+)\. section "([^"]*)"`)

func (d *scriptedDirector) Chat(_ context.Context, system, user string, _ int) (string, error) {
	d.calls++
	d.asked = append(d.asked, user)
	if d.fail {
		return "", errors.New("the model is not there")
	}
	if strings.Contains(system, "ONE JSON object") && strings.Contains(system, `"logline"`) {
		return `{"logline": "A night drive through a sleeping city.", "look": {"palette": "blue and orange", "lens": "35 mm", "era": "now", "grain": "film grain"}, "arc": "Quiet verses, bright choruses.", "cast": [{"name": "Driver", "description": "a woman in a red jacket who drives", "singer": true}], "sets": ["the car on the coast road", "a gas station at night", "the tunnel under the river", "a motel room"]}`, nil
	}
	var b strings.Builder
	b.WriteString(`{"pieces": [`)
	sizes := []string{"wide", "medium", "close", "detail"}
	sets := []string{"the car on the coast road", "a gas station at night", "the tunnel under the river", "a motel room"}
	acts := []string{"kneels over a spilled thermos", "laughs at a radio joke", "waits beside a rusted pump", "sleeps against the fogged glass", "reads a crumpled map by torchlight",
		"dances alone on the shoulder", "sings into the rear-view mirror", "climbs onto the roof of the car", "leans over a steaming grate", "shouts across a flooded crossing",
		"paints a name on a wet wall", "winds an old pocket watch", "feeds gulls from a paper bag", "counts coins under a lamp", "ties the laces of worn boots", "wipes the windscreen slowly"}
	for i, m := range askedPiece.FindAllStringSubmatch(user, -1) {
		if i > 0 {
			b.WriteString(",")
		}
		n, _ := strconv.Atoi(m[1])
		energy := "low"
		if strings.Contains(strings.ToLower(m[2]), "chorus") {
			energy = "high"
		}
		fmt.Fprintf(&b, `{"n": %d, "image_prompt": "The woman in the red jacket %s, piece %d, version %d", "set": %q, "video_prompt": "The car glides on while the camera follows, piece %d version %d", "camera": "tracking move %d", "shot_size": %q, "energy": %q, "cast": ["Driver"], "singer_on_camera": false, "continuity_note": "same car as piece %d"}`,
			n, acts[n%len(acts)], n, d.version, sets[n%4], n, d.version, n, sizes[n%4], energy, n-1)
	}
	b.WriteString("]}")
	return b.String(), nil
}

func TestSongDirector_TreatmentThenPromptsOfEveryPiece(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	model := &scriptedDirector{version: 1}
	s.directorSeam = func(context.Context, string) (director.Chatter, error) { return model, nil }
	call := func(method, path string, body any) (int, directionResponse) {
		rec := doJSON(t, s.Handler(), method, chopPath+path, body)
		var out directionResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	if code, _ := call(http.MethodGet, "/direction", nil); code != http.StatusNotFound {
		t.Errorf("direction before the chop: %d", code)
	}
	chopped := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	dir := filepath.Join(s.ws.ProjectDir("songs"), filepath.FromSlash(chopped.Folder))
	n := len(chopped.Manifest.Pieces)
	if code, d := call(http.MethodGet, "/direction", nil); code != http.StatusOK || d.Written != 0 || d.Pieces != n || d.Direction.Treatment != nil {
		t.Fatalf("empty direction: %d %+v", code, d)
	}
	// no prompts without an approved treatment
	if code, _ := call(http.MethodPost, "/prompts", map[string]any{}); code != http.StatusUnprocessableEntity || model.calls != 0 {
		t.Errorf("prompts with no treatment: %d, %d calls", code, model.calls)
	}
	// the director writes the treatment: not approved, and the person's idea reaches the model
	code, d := call(http.MethodPost, "/treatment", map[string]any{"idea": "a driver who never gets off"})
	if code != http.StatusOK || d.Direction.Treatment == nil || d.Direction.Treatment.By != director.ByDirector || d.Direction.Treatment.Approved || !strings.Contains(model.asked[0], "never gets off") {
		t.Fatalf("treatment: %d %+v", code, d.Direction.Treatment)
	}
	if code, _ := call(http.MethodPost, "/prompts", map[string]any{}); code != http.StatusUnprocessableEntity {
		t.Errorf("prompts from an unapproved treatment: %d", code)
	}
	// the person approves it as it is, then edits a word: theirs
	tr := *d.Direction.Treatment
	tr.Approved = true
	if code, d = call(http.MethodPut, "/treatment", tr); code != http.StatusOK || !d.Direction.Treatment.Approved || d.Direction.Treatment.By != director.ByDirector {
		t.Fatalf("approve: %d %+v", code, d.Direction.Treatment)
	}
	tr.Arc = "Quiet verses, a storm in the choruses."
	if code, d = call(http.MethodPut, "/treatment", tr); code != http.StatusOK || d.Direction.Treatment.By != director.ByUser || d.Direction.Treatment.Idea == "" {
		t.Fatalf("edit: %d %+v", code, d.Direction.Treatment)
	}
	if code, _ := call(http.MethodPut, "/treatment", map[string]any{"logline": "x"}); code != http.StatusUnprocessableEntity {
		t.Errorf("an incomplete treatment: %d", code)
	}
	// all the pieces
	if code, d = call(http.MethodPost, "/prompts", map[string]any{}); code != http.StatusOK || d.Written != n {
		t.Fatalf("prompts: %d written %d of %d", code, d.Written, n)
	}
	if !strings.Contains(model.asked[len(model.asked)-1], "a storm in the choruses") {
		t.Errorf("the pieces were not written from the treatment the person edited")
	}
	for i, p := range chopped.Manifest.Pieces {
		got, ok := d.Direction.For(p.FromSample, p.ToSample)
		if !ok || got.By != director.ByDirector || !strings.Contains(got.ImagePrompt, fmt.Sprintf("piece %d,", i+1)) {
			t.Errorf("piece %d: %+v", i+1, got)
		}
	}
	// exported next to the pieces
	raw, _ := os.ReadFile(filepath.Join(dir, "pieces.json"))
	var doc struct {
		Treatment map[string]any `json:"treatment"`
		Pieces    []struct {
			Prompts map[string]any `json:"prompts"`
		} `json:"pieces"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Treatment == nil || len(doc.Pieces) != n || doc.Pieces[n-1].Prompts["image_prompt"] == nil {
		t.Errorf("pieces.json: %v %s", err, raw)
	}
	md, _ := os.ReadFile(filepath.Join(dir, "prompts.md"))
	for _, p := range chopped.Manifest.Pieces {
		if !strings.Contains(string(md), "## "+p.File) {
			t.Errorf("prompts.md does not list %s", p.File)
		}
	}
	// rewriting piece 2 changes piece 2 alone, and the model saw its neighbours
	before := d.Direction
	model.version = 2
	if code, d = call(http.MethodPost, "/prompts/2/rewrite", map[string]any{"instruction": "make it rain"}); code != http.StatusOK {
		t.Fatalf("rewrite: %d", code)
	}
	asked := model.asked[len(model.asked)-1]
	if !strings.Contains(asked, "make it rain") || !strings.Contains(asked, "piece 1, version 1") || !strings.Contains(asked, "piece 3, version 1") {
		t.Errorf("the rewrite was not told of the neighbours:\n%s", asked)
	}
	for i, p := range chopped.Manifest.Pieces {
		was, _ := before.For(p.FromSample, p.ToSample)
		now, _ := d.Direction.For(p.FromSample, p.ToSample)
		if (i == 1) == (was.ImagePrompt == now.ImagePrompt) {
			t.Errorf("piece %d: before %q now %q", i+1, was.ImagePrompt, now.ImagePrompt)
		}
	}
	if code, _ := call(http.MethodPost, "/prompts/99/rewrite", map[string]any{}); code != http.StatusNotFound {
		t.Errorf("rewrite of a piece that does not exist: %d", code)
	}
	// the person edits piece 3 by hand: only the fields they send change
	if code, d = call(http.MethodPut, "/prompts/3", map[string]any{"camera": "crane up"}); code != http.StatusOK {
		t.Fatalf("edit prompts: %d", code)
	}
	p3 := chopped.Manifest.Pieces[2]
	got3, _ := d.Direction.For(p3.FromSample, p3.ToSample)
	was3, _ := before.For(p3.FromSample, p3.ToSample)
	if got3.By != director.ByUser || got3.Camera != "crane up" || got3.ImagePrompt != was3.ImagePrompt {
		t.Errorf("edited piece: %+v", got3)
	}
	if code, _ := call(http.MethodPut, "/prompts/3", map[string]any{"image_prompt": " "}); code != http.StatusUnprocessableEntity {
		t.Errorf("an empty image prompt: %d", code)
	}
	// changing the cuts keeps the prompts of the pieces that did not change; of the two halves of a piece that was cut, the one that is more than half of it
	// is the same piece (same lines) and keeps its prompts, the other has none until they are written
	rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/edit", map[string]any{"op": "split", "piece": 2, "at": chopped.Manifest.Pieces[1].Start + 1.1, "no_snap": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("split: %d %s", rec.Code, rec.Body)
	}
	_, d = call(http.MethodGet, "/direction", nil)
	if d.Written != n || d.Pieces != n+1 {
		t.Errorf("after the split: %d of %d have prompts", d.Written, d.Pieces)
	}
	md, _ = os.ReadFile(filepath.Join(dir, "prompts.md"))
	if strings.Count(string(md), "_No prompts written for this piece yet._") != 1 {
		t.Errorf("prompts.md after the split:\n%s", md)
	}
	model.version = 3
	if code, d = call(http.MethodPost, "/prompts", map[string]any{"only_missing": true}); code != http.StatusOK || d.Written != n+1 {
		t.Fatalf("missing: %d %d", code, d.Written)
	}
	if now, _ := d.Direction.For(chopped.Manifest.Pieces[3].FromSample, chopped.Manifest.Pieces[3].ToSample); strings.Contains(now.ImagePrompt, "version 3") {
		t.Errorf("a piece that had prompts was written again: %+v", now)
	}
}

func TestSongDirector_NoModelMeansTheFallbackAndSaysSo(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	model := &scriptedDirector{fail: true}
	s.directorSeam = func(context.Context, string) (director.Chatter, error) { return model, nil }
	s.directorModels = func(context.Context) ([]assist.ModelInfo, error) { return nil, nil } // no Ollama of the machine in a test
	chopped := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/treatment", map[string]any{})
	var d directionResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if rec.Code != http.StatusOK || d.Direction.Treatment.By != director.ByFallback || d.Direction.Treatment.Note == "" {
		t.Fatalf("%d %+v", rec.Code, d.Direction.Treatment)
	}
	tr := *d.Direction.Treatment
	tr.Approved = true
	doJSON(t, s.Handler(), http.MethodPut, chopPath+"/treatment", tr)
	rec = doJSON(t, s.Handler(), http.MethodPost, chopPath+"/prompts", map[string]any{})
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if rec.Code != http.StatusOK || d.Written != len(chopped.Manifest.Pieces) {
		t.Fatalf("%d written %d", rec.Code, d.Written)
	}
	if d.Fallback != len(chopped.Manifest.Pieces) || !strings.Contains(d.Suggestion, "no larger model to offer") || len(d.Options) != 0 {
		t.Errorf("fallback %d, suggestion %q", d.Fallback, d.Suggestion)
	}
	for _, e := range d.Direction.Pieces {
		if e.By != director.ByFallback || e.Note == "" || e.ImagePrompt == "" || e.VideoPrompt == "" {
			t.Errorf("%+v", e)
		}
	}
	// a rewrite the model cannot do leaves the piece as it was
	rec = doJSON(t, s.Handler(), http.MethodPost, chopPath+"/prompts/1/rewrite", map[string]any{})
	if rec.Code == http.StatusOK {
		t.Errorf("a rewrite with no model answered %d", rec.Code)
	}
}

func TestDirectorOptions_AreTheLargerModelsThisServerHasAndTheSavedProviders(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := settings.AddProvider(settings.Provider{ID: "gem", Name: "Gemini", Type: settings.TypeOpenAI, BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", TextModel: "gemini-2.5-flash"}); err != nil {
		t.Skipf("the provider cannot be saved in this edition: %v", err)
	}
	if _, err := settings.AddProvider(settings.Provider{ID: "vision", Name: "Only vision", Type: settings.TypeOllama, BaseURL: "http://192.168.1.50:11434", VisionModel: "llava"}); err != nil {
		t.Skipf("the provider cannot be saved in this edition: %v", err)
	}
	const gib = int64(1) << 30
	h := &Handler{directorModels: func(context.Context) ([]assist.ModelInfo, error) {
		return []assist.ModelInfo{
			{Name: "qwen3:8b", SizeBytes: 5 * gib, Fits: true},
			{Name: "gemma3:4b", SizeBytes: 3 * gib, Fits: true},
			{Name: "qwen3:14b", SizeBytes: 9 * gib, Fits: true},
			{Name: "qwen3:32b", SizeBytes: 20 * gib, Fits: true},
			{Name: "llama3.3:70b", SizeBytes: 43 * gib, Fits: false},
		}, nil
	}}
	d := director.Direction{Pieces: []director.Entry{
		{Prompts: director.Prompts{By: director.ByDirector, Provider: "ollama", Model: "qwen3:8b", Review: []string{"shared tail"}}},
		{Prompts: director.Prompts{By: director.ByDirector, Provider: "ollama", Model: "qwen3:8b", Review: []string{"same camera"}}},
		{Prompts: director.Prompts{By: director.ByDirector, Provider: "ollama", Model: "gemma3:4b"}}, // no faults: does not count as the writer
	}}
	def, got := h.directorChoices(context.Background(), d)
	if def == nil || def.Provider != settings.BuiltinID || def.Model != assist.FromEnv("").Model || !def.Default || def.Remote {
		t.Errorf("by default the assistant task goes to the Ollama of the server: %+v", def)
	}
	var names []string
	for _, o := range got {
		names = append(names, o.Provider+"/"+o.Model)
	}
	// the ones that fit first (largest first), the one that does not after, then the saved providers; the writer and the smaller ones are not offered; a provider with no text model is not either
	want := []string{"ollama/qwen3:32b", "ollama/qwen3:14b", "ollama/llama3.3:70b", "gem/gemini-2.5-flash"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("options %v, want %v", names, want)
	}
	if got[0].Fits == nil || !*got[0].Fits || got[2].Fits == nil || *got[2].Fits || got[3].Fits != nil || !got[3].Remote || got[3].Consented {
		t.Errorf("fits and remote: %+v", got)
	}
	if s := suggestionFor(9, 0, got); !strings.Contains(s, "`options`") || strings.Contains(s, "no larger model") {
		t.Errorf("with options it points at them: %q", s)
	}
	for _, o := range got {
		if o.Default {
			t.Errorf("none of the larger ones is the default yet: %+v", o)
		}
	}

	// route the assistant task to the saved provider (the person agreed to send data there): it is the default now, and it is marked among the options
	if err := settings.Acknowledge("gem"); err != nil {
		t.Fatal(err)
	}
	if err := settings.SetRouting(map[string]string{settings.TaskAssistant: "gem"}); err != nil {
		t.Fatal(err)
	}
	def, got = h.directorChoices(context.Background(), d)
	if def == nil || def.Provider != "gem" || def.Model != "gemini-2.5-flash" || !def.Remote || !def.Consented {
		t.Fatalf("the routed provider is the default: %+v", def)
	}
	marked := 0
	for _, o := range got {
		if o.Default {
			marked++
			if o.Provider != "gem" {
				t.Errorf("the default mark is on %+v", o)
			}
		}
	}
	if marked != 1 {
		t.Errorf("one option is the default: %+v", got)
	}
}

func TestSongDirector_OnlyReviewWritesAgainJustThePiecesThatNeedIt(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	model := &scriptedDirector{fail: true}
	s.directorSeam = func(context.Context, string) (director.Chatter, error) { return model, nil }
	s.directorModels = func(context.Context) ([]assist.ModelInfo, error) { return nil, nil }
	chopped := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	call := func(method, path string, body any) (int, directionResponse) {
		rec := doJSON(t, s.Handler(), method, chopPath+path, body)
		var d directionResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &d)
		return rec.Code, d
	}
	_, d := call(http.MethodPost, "/treatment", map[string]any{})
	tr := *d.Direction.Treatment
	tr.Approved = true
	doJSON(t, s.Handler(), http.MethodPut, chopPath+"/treatment", tr)
	n := len(chopped.Manifest.Pieces)
	if n < 3 {
		t.Skip("the song has fewer than three pieces")
	}
	// the model fails: every piece is written by the fallback, and the answer says which ones
	if code, d := call(http.MethodPost, "/prompts", map[string]any{}); code != http.StatusOK || d.Fallback != n || len(d.ReviewPieces) != n {
		t.Fatalf("%d fallback %d, pieces to review %v", code, d.Fallback, d.ReviewPieces)
	}
	// the person writes piece 1 themselves: it is theirs, not one to review
	if code, d := call(http.MethodPut, "/prompts/1", map[string]any{"camera": "crane up"}); code != http.StatusOK || len(d.ReviewPieces) != n-1 || d.ReviewPieces[0] != 2 {
		t.Fatalf("%d %v", code, d.ReviewPieces)
	}
	// the model works now: only the pieces to review are written again, the one of the person and the rest are left
	model.fail, model.version = false, 7
	code, d := call(http.MethodPost, "/prompts", map[string]any{"only_review": true})
	if code != http.StatusOK || d.Fallback != 0 {
		t.Fatalf("%d fallback %d", code, d.Fallback)
	}
	for i, p := range chopped.Manifest.Pieces {
		got, _ := d.Direction.For(p.FromSample, p.ToSample)
		if (i == 0) != (got.By == director.ByUser) || (i > 0 && !strings.Contains(got.ImagePrompt, "version 7")) {
			t.Errorf("piece %d: %+v", i+1, got)
		}
	}
	// some may still have faults (the checks are strict): asking again writes again exactly those, and the rest keeps what it has
	left := map[int]bool{}
	for _, n := range d.ReviewPieces {
		left[n] = true
	}
	model.version = 9
	code, d = call(http.MethodPost, "/prompts", map[string]any{"only_review": true})
	if code != http.StatusOK {
		t.Fatalf("%d", code)
	}
	for i, p := range chopped.Manifest.Pieces[1:] {
		got, _ := d.Direction.For(p.FromSample, p.ToSample)
		if left[i+2] != strings.Contains(got.ImagePrompt, "version 9") {
			t.Errorf("piece %d (to review: %v): %q", i+2, left[i+2], got.ImagePrompt)
		}
	}
}

func TestSongDirector_PiecesChosenByThePersonAreTheOnesWrittenAgain(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	model := &scriptedDirector{}
	s.directorSeam = func(context.Context, string) (director.Chatter, error) { return model, nil }
	chopped := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	n := len(chopped.Manifest.Pieces)
	if n < 4 {
		t.Skip("the song has fewer than four pieces")
	}
	call := func(method, path string, body any) (int, directionResponse) {
		rec := doJSON(t, s.Handler(), method, chopPath+path, body)
		var d directionResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &d)
		return rec.Code, d
	}
	_, d := call(http.MethodPost, "/treatment", map[string]any{})
	tr := *d.Direction.Treatment
	tr.Approved = true
	doJSON(t, s.Handler(), http.MethodPut, chopPath+"/treatment", tr)
	model.version = 1
	if code, _ := call(http.MethodPost, "/prompts", map[string]any{}); code != http.StatusOK {
		t.Fatalf("write: %d", code)
	}
	call(http.MethodPut, "/prompts/1", map[string]any{"camera": "crane up"}) // piece 1 is the person's

	// a number that is not a piece is refused before the model is asked, and nothing changes
	model.version = 5
	if code, _ := call(http.MethodPost, "/prompts", map[string]any{"pieces": []int{2, n + 1}}); code != http.StatusUnprocessableEntity {
		t.Errorf("a piece that does not exist: %d", code)
	}
	// exactly the chosen ones are written again, even the person's own and one with no faults; only_review and only_missing are not looked at
	model.version = 11
	code, d := call(http.MethodPost, "/prompts", map[string]any{"pieces": []int{1, 3}, "only_review": true})
	if code != http.StatusOK {
		t.Fatalf("%d", code)
	}
	for i, p := range chopped.Manifest.Pieces {
		got, _ := d.Direction.For(p.FromSample, p.ToSample)
		again := strings.Contains(got.ImagePrompt, "version 11")
		if again != (i == 0 || i == 2) || strings.Contains(got.ImagePrompt, "version 5") {
			t.Errorf("piece %d: written again %v: %+v", i+1, again, got)
		}
	}
	if first, _ := d.Direction.For(chopped.Manifest.Pieces[0].FromSample, chopped.Manifest.Pieces[0].ToSample); first.By == director.ByUser {
		t.Errorf("the person chose their own piece to be written again: %+v", first)
	}
}
