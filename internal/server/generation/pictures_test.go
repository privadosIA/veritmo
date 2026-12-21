package generation

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/project/config"
)

func postPicture(t *testing.T, s *testServer, req any) imageEditView {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/pictures", req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	return decodeEdit(t, rec)
}

// A picture drawn from a text is an image edit with no picture: it is followed, served and listed as one.
func TestPictures_APictureFromAPromptIsFollowedAsAnImageEdit(t *testing.T) {
	s := editServer(t)
	e := postPicture(t, s, map[string]any{"model": "into", "prompt": "a lighthouse at dawn", "negative_prompt": "text", "seed": 42, "variants": 2})
	if !strings.HasPrefix(e.ID, editPrefix) || e.RunID == "" {
		t.Fatalf("answer = %+v", e)
	}
	cfg, err := config.Load(s.Workspace.ProjectConfigPath(e.ID))
	if err != nil {
		t.Fatal(err)
	}
	sc := cfg.Scenes[0]
	if sc.InitImage != "" || sc.Strength != nil || sc.Prompt != "a lighthouse at dawn" || sc.NegativePrompt != "text" || sc.Seed == nil || *sc.Seed != 42 {
		t.Fatalf("the scene must be a text-to-picture one: %+v", sc)
	}
	done := waitEdit(t, s, e.ID, GenDone)
	if len(done.Results) != 2 || done.Results[0].Seed != 1000 {
		t.Fatalf("results = %+v", done.Results)
	}
	if rec := doJSON(t, s.Handler(), http.MethodGet, done.Results[0].Image, nil); rec.Code != http.StatusOK {
		t.Errorf("a result is not served: %d", rec.Code)
	}
	list := doJSON(t, s.Handler(), http.MethodGet, "/api/image-edits", nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), e.ID) {
		t.Errorf("a picture is listed with the image edits: %d %s", list.Code, list.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodDelete, "/api/image-edits/"+e.ID, nil); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d", rec.Code)
	}
}

func TestPictures_TheSizeIsBroughtToWhatTheModelTakesAndTheViewSaysWhichWasUsed(t *testing.T) {
	s := editServer(t)
	for _, tc := range []struct {
		model         string
		width, height int
		want          string
	}{
		{"into", 832, 480, "832x512"},    // a multiple of 64
		{"kontext", 832, 480, "832x480"}, // a multiple of 16
		{"into", 100, 100, "128x128"},
		{"into", 8192, 8192, ""}, // brought down to what the card draws: only that it is smaller is asserted below
	} {
		e := postPicture(t, s, map[string]any{"model": tc.model, "prompt": "p", "width": tc.width, "height": tc.height})
		if tc.want != "" {
			got := e.Request
			if res := strings.Join([]string{itoa(got.Width), itoa(got.Height)}, "x"); res != tc.want {
				t.Errorf("%s %dx%d: the view says %s, want %s", tc.model, tc.width, tc.height, res, tc.want)
			}
			cfg, _ := config.Load(s.Workspace.ProjectConfigPath(e.ID))
			if cfg.Defaults.Resolution != tc.want {
				t.Errorf("%s %dx%d: the project draws at %s, want %s", tc.model, tc.width, tc.height, cfg.Defaults.Resolution, tc.want)
			}
		} else if e.Request.Width >= 8192 || e.Request.Width <= 0 {
			t.Errorf("an enormous size must be brought down: %dx%d", e.Request.Width, e.Request.Height)
		}
	}
	// without a size, the model's own, a square
	e := postPicture(t, s, map[string]any{"model": "into", "prompt": "p"})
	if e.Request.Width == 0 || e.Request.Width != e.Request.Height {
		t.Errorf("no size asked: the view must say the one used: %dx%d", e.Request.Width, e.Request.Height)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func TestPictures_TheDefaultModelIsTheOneOfAnEdit(t *testing.T) {
	s := editServer(t)
	if e := postPicture(t, s, map[string]any{"prompt": "p"}); e.Request.Model != "kontext" || e.Request.Variants != 1 {
		t.Errorf("request = %+v", e.Request)
	}
}

func TestPictures_ARefusedRequestCreatesNothing(t *testing.T) {
	s := editServer(t)
	cases := []struct {
		name string
		req  map[string]any
		want int
		text string
	}{
		{"blank prompt", map[string]any{"model": "into", "prompt": "  "}, 422, "blank"},
		{"unknown model", map[string]any{"model": "nope", "prompt": "p"}, 422, "unknown"},
		{"a strength", map[string]any{"model": "into", "prompt": "p", "strength": 0.5}, 422, "strength"},
		{"only a width", map[string]any{"model": "into", "prompt": "p", "width": 512}, 422, "width and height"},
		{"only a height", map[string]any{"model": "into", "prompt": "p", "height": 512}, 422, "width and height"},
		{"a negative size", map[string]any{"model": "into", "prompt": "p", "width": -1, "height": 512}, 422, "pixels"},
		{"an enormous size", map[string]any{"model": "into", "prompt": "p", "width": 100000, "height": 512}, 422, "pixels"},
		{"a negative seed", map[string]any{"model": "into", "prompt": "p", "seed": -3}, 422, "seed"},
		{"a negative prompt on an instruction model", map[string]any{"model": "qwen", "prompt": "p", "negative_prompt": "x"}, 422, "negative prompt"},
		{"too many variants", map[string]any{"model": "into", "prompt": "p", "variants": 9}, 422, "variants"},
		{"variants of an instruction model", map[string]any{"model": "kontext", "prompt": "p", "variants": 2}, 422, "variants"},
		{"adult on a censored server", map[string]any{"model": "into", "prompt": "p", "adult": true}, 422, "adults"},
		{"a client that does not fit", map[string]any{"model": "into", "prompt": "p", "client": "Not Valid!"}, 422, "client"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doJSON(t, s.Handler(), http.MethodPost, "/api/pictures", tc.req)
			if rec.Code != tc.want || !strings.Contains(rec.Body.String(), tc.text) {
				t.Fatalf("status %d, want %d with %q: %s", rec.Code, tc.want, tc.text, rec.Body)
			}
		})
	}
	entries, _ := os.ReadDir(s.ProjectsDir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), editPrefix) {
			t.Errorf("a refused request left %s behind", e.Name())
		}
	}
}

func TestPictures_AModelThatCannotRunIsRefusedWithTheReason(t *testing.T) {
	cat := fullCatalog()
	for i := range cat {
		if cat[i].ID == "qwen" {
			cat[i].Installed = false
		}
	}
	s := genServer(t, cat)
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/pictures", map[string]any{"model": "qwen", "prompt": "p"})
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "not installed") {
		t.Errorf("status %d: %s", rec.Code, rec.Body)
	}
}

// A model whose licence is not accepted on this server is refused naming the licence, as an edit with it is.
func TestPictures_AModelWhoseLicenceIsNotAcceptedIsRefusedNamingIt(t *testing.T) {
	isolateLicences(t)
	s := genServer(t, append(fullCatalog(), tIdeogram()))
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/pictures", map[string]any{"model": "ideogram", "prompt": "p"})
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "licence") {
		t.Errorf("status %d: %s", rec.Code, rec.Body)
	}
}

// Every model of the options draws from a text and the project it makes loads and validates, with no picture in sources/.
func TestPlanPicture_EveryKindWritesAScenesYAMLThePipelineLoads(t *testing.T) {
	cat := fullCatalog()
	m := machine(16384, 32)
	root := t.TempDir()
	touchFiles(t, root, cat)
	_ = os.MkdirAll(filepath.Join(root, "sources"), 0o755)
	for _, id := range []string{"into", "sd-1-5", "kontext", "qwen"} {
		t.Run(id, func(t *testing.T) {
			var mv imageModelView
			for _, v := range buildImageModels(cat, m) {
				if v.ID == id {
					mv = v
				}
			}
			var entry catalogEntry
			for _, e := range cat {
				if e.ID == id {
					entry = e
				}
			}
			defaults, _, err := pictureModelDefaults(cat, m, id)
			if err != nil {
				t.Fatal(err)
			}
			req := imageEditRequest{Prompt: "a fox", Variants: 1, Width: 832, Height: 480}
			cfg := planPicture("api-edit-x", &req, mv, entry, m, defaults)
			yml, err := scenesYAML(cfg)
			if err != nil {
				t.Fatal(err)
			}
			loaded, err := config.LoadBytes(yml)
			if err != nil {
				t.Fatalf("does not load: %v\n%s", err, yml)
			}
			if err := loaded.ValidateInDir(root); err != nil {
				t.Fatalf("does not validate: %v\n%s", err, yml)
			}
			if loaded.Scenes[0].InitImage != "" {
				t.Errorf("a picture from a text has no init_image: %+v", loaded.Scenes[0])
			}
			if res := loaded.Defaults.Resolution; res == "" || req.Width == 0 {
				t.Errorf("the size must be in the project and in the request: %q %dx%d", res, req.Width, req.Height)
			}
		})
	}
}
