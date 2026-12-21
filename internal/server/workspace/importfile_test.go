package workspace

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"math/rand"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/licence"
	"veritmo/internal/platform/settings"
	recipefile "veritmo/internal/project/recipe"
	"veritmo/internal/project/recipeimport"
)

// blankPNG is a small picture, with the recipe of `rec` written in it when it is not nil.
func blankPNG(t *testing.T, rec *recipefile.Recipe) []byte {
	t.Helper()
	p := filepath.Join(t.TempDir(), "p.png")
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if rec != nil {
		if err := recipefile.StampPNG(p, recipefile.LevelFull, rec, "a prompt\nSteps: 8, Seed: 5", nil); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func postFile(t *testing.T, s *testServer, body []byte, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/import/file", bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

// The recipe of a picture whose settings and models the catalog knows: a file of the first entry that has the licence (or none when licence is "").
func recipeNamingModel(t *testing.T, s *testServer, licenceID string) (*recipefile.Recipe, string) {
	t.Helper()
	for _, e := range s.catalog {
		if len(e.Files) == 0 || e.LicenceID != licenceID {
			continue
		}
		file := filepath.Base(e.Files[0].Name)
		r := &recipefile.Recipe{V: recipefile.Version, Kind: "picture", Mode: "images", Engine: "sd", Project: &recipefile.Project{Name: "demo", Scene: "s1"},
			Settings: map[string]any{"image": map[string]any{"prompt": "a cat", "seed": 5, "model": "models/" + file, "resolution": "512x512", "sampler": "euler", "steps": 8}},
			Files:    []recipefile.File{{File: file, Role: "diffusion_model"}}}
		return r, file
	}
	t.Skipf("the catalog has no model with licence %q", licenceID)
	return nil, ""
}

func TestImportFile_APictureOfVeritmoOffersToMakeItAgainAndAsADatasetEntry(t *testing.T) {
	s := newTestServer(t)
	rec, file := recipeNamingModel(t, s, "")
	out := postFile(t, s, blankPNG(t, rec), "image/png")
	if out.Code != http.StatusOK {
		t.Fatalf("status %d: %s", out.Code, out.Body)
	}
	var plan recipeimport.Plan
	if err := json.Unmarshal(out.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.Source != "veritmo" || plan.Kind != "picture" || !strings.Contains(plan.Again, "seed: 5") || !strings.Contains(plan.Dataset, "a cat") {
		t.Fatalf("plan = %+v", plan)
	}
	if len(plan.Models) != 1 || plan.Models[0].File != file || plan.Models[0].CatalogID == "" || plan.Models[0].State != recipeimport.StateMissing {
		t.Errorf("models = %+v", plan.Models)
	}
	// What it writes is a project the import accepts as a preview of its dataset, with the same text and seed.
	var content struct{ Dataset string }
	content.Dataset = plan.Dataset
	prev := doJSON(t, s.Handler(), http.MethodPost, "/api/import/preview", map[string]any{"content": plan.Dataset, "project": "x", "output_mode": "images"})
	if prev.Code != http.StatusOK || !strings.Contains(prev.Body.String(), "a cat") {
		t.Errorf("the dataset does not preview: %d %s", prev.Code, prev.Body)
	}
}

func TestImportFile_AModelWithALicenceNobodyAcceptedRefusesTheMakeAgain(t *testing.T) {
	s := newTestServer(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	rec, _ := recipeNamingModel(t, s, licence.MiniMaxH3Community)
	out := postFile(t, s, blankPNG(t, rec), "application/octet-stream")
	var plan recipeimport.Plan
	_ = json.Unmarshal(out.Body.Bytes(), &plan)
	if out.Code != http.StatusOK || plan.Again != "" || !strings.Contains(plan.Refused, licence.MiniMaxH3Community) || plan.Dataset == "" {
		t.Fatalf("%d %+v", out.Code, plan)
	}
	if err := settings.AcceptLicence(licence.MiniMaxH3Community, "test"); err != nil {
		t.Fatal(err)
	}
	out = postFile(t, s, blankPNG(t, rec), "application/octet-stream")
	plan = recipeimport.Plan{}
	_ = json.Unmarshal(out.Body.Bytes(), &plan)
	if plan.Again == "" || plan.Refused != "" {
		t.Errorf("accepted but refused: %+v", plan)
	}
}

func TestImportFile_AFormAndTheFilesItRefuses(t *testing.T) {
	s := newTestServer(t)
	rec, _ := recipeNamingModel(t, s, "")
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	part, _ := mw.CreateFormFile("file", "x.png")
	_, _ = part.Write(blankPNG(t, rec))
	_ = mw.Close()
	if out := postFile(t, s, form.Bytes(), mw.FormDataContentType()); out.Code != http.StatusOK {
		t.Errorf("form: %d %s", out.Code, out.Body)
	}
	if out := postFile(t, s, blankPNG(t, nil), "image/png"); out.Code != http.StatusUnprocessableEntity {
		t.Errorf("a picture with no recipe: %d %s", out.Code, out.Body)
	}
	if out := postFile(t, s, []byte("not a picture at all"), "text/plain"); out.Code != http.StatusUnsupportedMediaType {
		t.Errorf("a text: %d %s", out.Code, out.Body)
	}
	var empty bytes.Buffer
	mw = multipart.NewWriter(&empty)
	_ = mw.Close()
	if out := postFile(t, s, empty.Bytes(), mw.FormDataContentType()); out.Code != http.StatusBadRequest {
		t.Errorf("a form without file: %d", out.Code)
	}
}

// A shared copy of an artifact (?strip=true) has no recipe; the file in the project keeps it.
func TestArtifacts_StripGivesACopyWithoutTheRecipe(t *testing.T) {
	s, projects := newProjectsServer(t)
	createProject(t, s, "demo")
	rec, _ := recipeNamingModel(t, &testServer{catalog: catalogForTest(t)}, "")
	writeArtifact(t, projects, "demo", "out/p.png", blankPNG(t, rec))
	get := func(q string) []byte {
		out := doJSON(t, s.Handler(), http.MethodGet, "/api/projects/demo/artifacts/out/p.png"+q, nil)
		if out.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", q, out.Code, out.Body)
		}
		return out.Body.Bytes()
	}
	if b := recipefile.BlobFromPNG(get("")); b.Recipe == "" {
		t.Fatal("the original has lost its recipe")
	}
	if b := recipefile.BlobFromPNG(get("?strip=true")); !b.Empty() {
		t.Errorf("the shared copy has it: %+v", b)
	}
	if out := doJSON(t, s.Handler(), http.MethodGet, "/api/projects/demo/artifacts/out/p.png?strip=maybe", nil); out.Code != http.StatusBadRequest {
		t.Errorf("a bad value: %d", out.Code)
	}
	if b := recipefile.BlobFromPNG(get("")); b.Recipe == "" {
		t.Error("serving a copy stripped the original")
	}
}

// A file over 1 MiB, which is the body limit every handler has unless it raises it, is opened: a clip or a big picture is always more than that. The test
// server wraps every route in api.LimitBody as the real one does; the other tests here use files of a few bytes and never reached that limit.
func TestImportFile_AFileOverTheDefaultBodyLimitIsOpened(t *testing.T) {
	s := newTestServer(t)
	rec, _ := recipeNamingModel(t, s, "")
	img := image.NewRGBA(image.Rect(0, 0, 700, 700))
	rand.New(rand.NewSource(1)).Read(img.Pix) // noise: it does not compress
	dir := t.TempDir()
	p := filepath.Join(dir, "big.png")
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := recipefile.StampPNG(p, recipefile.LevelFull, rec, "a prompt\nSteps: 8, Seed: 5", nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) <= 1<<20 {
		t.Fatalf("the test file is %d bytes: it must be over 1 MiB", len(data))
	}
	if out := postFile(t, s, data, "image/png"); out.Code != http.StatusOK {
		t.Errorf("a %d-byte picture: %d %s", len(data), out.Code, out.Body)
	}
}

// A ComfyUI workflow saved as .json (what ComfyUI's Save (API format) writes) is opened like the picture that carries the same graph, by its content: the
// content type of the request is the one a browser gives to a file it does not know.
func TestImportFile_AComfyUIWorkflowInJSON(t *testing.T) {
	s := newTestServer(t)
	graph, err := os.ReadFile(filepath.Join("..", "..", "project", "comfyimport", "testdata", "t2i_default.json"))
	if err != nil {
		t.Fatal(err)
	}
	out := postFile(t, s, graph, "application/octet-stream")
	if out.Code != http.StatusOK {
		t.Fatalf("the API graph: %d %s", out.Code, out.Body)
	}
	var got map[string]any
	if err := json.Unmarshal(out.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["source"] != "comfyui" || got["again"] == "" || got["dataset"] == nil {
		t.Errorf("the same shape as for a picture: %v", got)
	}

	editorFile, err := os.ReadFile(filepath.Join("..", "..", "project", "comfyimport", "testdata", "editor", "flat.json"))
	if err != nil {
		t.Fatal(err)
	}
	out = postFile(t, s, editorFile, "application/json")
	if out.Code != http.StatusOK {
		t.Fatalf("the editor format opens like its API export: %d %s", out.Code, out.Body)
	}
	var fromEditor map[string]any
	if err := json.Unmarshal(out.Body.Bytes(), &fromEditor); err != nil {
		t.Fatal(err)
	}
	if fromEditor["source"] != "comfyui" || fromEditor["again"] == "" || !strings.Contains(fromEditor["again"].(string), "a lighthouse at dusk") {
		t.Errorf("the editor format makes the scene: %v", fromEditor)
	}
	for name, body := range map[string]string{"a dataset": `{"scenes": [{"id": "a"}]}`, "a list": `[1, 2]`} {
		if out := postFile(t, s, []byte(body), "application/json"); out.Code != http.StatusUnsupportedMediaType || !strings.Contains(out.Body.String(), "not a ComfyUI workflow") {
			t.Errorf("%s: %d %s", name, out.Code, out.Body)
		}
	}
}

// An LTX 2.3 image-to-video workflow that prepares its picture (ResizeImageMaskNode, ResizeImagesByLongerEdge, LTXVImgToVideoInplace) is opened by the
// route: it asks for its start picture and the answer carries the clip's prompt.
func TestImportFile_AnLTXWorkflowThatPreparesItsPictureAsksForItAndCarriesItsPrompt(t *testing.T) {
	s := newTestServer(t)
	raw, err := os.ReadFile(filepath.Join("..", "..", "project", "comfyimport", "testdata", "ltx_i2v_inplace.json"))
	if err != nil {
		t.Fatal(err)
	}
	out := postFile(t, s, raw, "application/json")
	if out.Code != http.StatusOK {
		t.Fatalf("status %d: %s", out.Code, out.Body)
	}
	var plan recipeimport.Plan
	if err := json.Unmarshal(out.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.Source != "comfyui" || plan.Kind != "clip" || len(plan.Inputs) != 1 || plan.Inputs[0].Name != "start-frame.png" {
		t.Fatalf("plan = %+v", plan)
	}
	if !strings.Contains(plan.Dataset, "a cyclist rides past") || !strings.Contains(plan.Again, "motion_prompt: a calm street at dusk") {
		t.Errorf("the prompt is not in the answer: dataset %q again %q", plan.Dataset, plan.Again)
	}
}
