package server

// generation_http_test.go: the tests of the generation API that need the whole server: its authentication, the
// content mode and the contract in openapi.yaml.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"veritmo/internal/platform/edition"
	"veritmo/internal/platform/events"
	"veritmo/internal/project/config"
	"veritmo/internal/server/generation"
	"veritmo/internal/server/workspace"
)

func TestImageEdits_ATokenIsNeeded(t *testing.T) {
	s := editServer(t)
	s.auth = newAuthenticator(testToken)
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/image-edits"}, {http.MethodPost, "/api/pictures"}, {http.MethodGet, "/api/image-edits/x"}, {http.MethodDelete, "/api/image-edits/x"},
	} {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}")))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: %d", tc.method, tc.path, rec.Code)
		}
	}
}

func TestContract_AnImageEditFitsItsDescription(t *testing.T) {
	c := newContractChecker(t)
	s := editServer(t)
	e := decodeEdit(t, postEdit(t, s, map[string]any{"model": "into", "prompt": "p", "strength": 0.5, "variants": 2, "negative_prompt": "x"}, pngBytes(16, 9)))
	done := waitEdit(t, s, e.ID, generation.GenDone)
	body := get(t, s, "/api/image-edits/"+e.ID)
	expectFits(t, c, "/api/image-edits/{id}", body)
	if len(done.Results) == 0 || !strings.Contains(body, `"results"`) {
		t.Errorf("the case must carry the results: %.300s", body)
	}
}

func TestContract_APictureFromATextFitsItsDescription(t *testing.T) {
	c := newContractChecker(t)
	s := editServer(t)
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/pictures", map[string]any{"model": "into", "prompt": "p", "seed": 3, "width": 512, "height": 320, "negative_prompt": "x"})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	expectFits(t, c, "/api/image-edits/{id}", rec.Body.String()) // the answer of the POST has the shape of an edit
	e := decodeEdit(t, rec)
	waitEdit(t, s, e.ID, generation.GenDone)
	expectFits(t, c, "/api/image-edits/{id}", get(t, s, "/api/image-edits/"+e.ID))
}

func TestGenerationOptions_AskForTheTokenAndListTheOptions(t *testing.T) {
	s := genServer(t, fullCatalog())
	s.auth = newAuthenticator(testToken)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/generation/options", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("without a token: %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/generation/options", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("with the token: %d %s", rec.Code, rec.Body)
	}
	var got generation.GenerationOptions
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Video) != 12 || len(got.ImageModels) == 0 || len(got.AspectRatios) == 0 || len(got.Qualities) != 3 {
		t.Errorf("options = %+v", got)
	}
	if !got.Video[0].Default || !got.ImageModels[0].Default {
		t.Errorf("the first available of each list is the default: %+v / %+v", got.Video[0], got.ImageModels[0])
	}
}

func TestContract_AGenerationFitsItsDescription(t *testing.T) {
	c := newContractChecker(t)
	s := genServer(t, fullCatalog())
	g := decodeGeneration(t, postGeneration(t, s, map[string]any{"prompt": "p", "option": "ltx"}))
	done := waitGeneration(t, s, g.ID, generation.GenDone)
	expectFits(t, c, "/api/generations/{id}", get(t, s, "/api/generations/"+g.ID))
	expectFits(t, c, "/api/generations", get(t, s, "/api/generations"))
	if done.Video == "" {
		t.Error("the case must carry the video")
	}
}

func TestContract_TheGenerationOptionsFitTheirDescription(t *testing.T) {
	c := newContractChecker(t)
	// An option that cannot run carries its reason; the others carry their estimate.
	s := genServer(t, baseCatalog())
	body := get(t, s, "/api/generation/options")
	expectFits(t, c, "/api/generation/options", body)
	for _, field := range []string{`"reason"`, `"estimate"`} {
		if !strings.Contains(body, field) {
			t.Errorf("the case must carry %s, which is optional: %.400s", field, body)
		}
	}
}

func TestGenerations_AdultContentIsAllowedWhereTheServerKeepsIt(t *testing.T) {
	if !edition.ContentAll() {
		t.Skip("this build cannot start in the mode that keeps adult content")
	}
	s, _ := newProjectsServerMode(t, ContentAll)
	s.generation.GenCatalog = func() []catalogEntry { return fullCatalog() }
	s.generation.GenMachine = func() generation.Machine { return generation.Machine{VRAMMB: 16384, RAMGB: 32, Speed: 1} }
	touchFiles(t, ".", fullCatalog())
	s.workspace.SetPipelineLookPath(fakeLook)
	s.workspace.Execute = func(ctx context.Context, rn workspace.ExecRun, em *events.Emitter) (string, error) {
		return "out/x.mp4", nil
	}
	t.Cleanup(s.workspace.Shutdown)
	rec := postGeneration(t, s, map[string]any{"prompt": "p", "option": "ltx", "adult": true})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	cfg, _ := config.Load(s.workspace.ProjectConfigPath(decodeGeneration(t, rec).ID))
	if cfg.Adult == nil || !*cfg.Adult {
		t.Errorf("the label was not kept: %+v", cfg.Adult)
	}
}

func TestGenerations_AGenerationIsLabelledSoAStrictServerShowsIt(t *testing.T) {
	s, _ := newProjectsServerMode(t, ContentStrict)
	s.generation.GenCatalog = func() []catalogEntry { return fullCatalog() }
	s.generation.GenMachine = func() generation.Machine { return generation.Machine{VRAMMB: 16384, RAMGB: 32, Speed: 1} }
	touchFiles(t, ".", fullCatalog())
	s.workspace.SetPipelineLookPath(fakeLook)
	s.workspace.Execute = func(ctx context.Context, rn workspace.ExecRun, em *events.Emitter) (string, error) {
		return "out/x.mp4", nil
	}
	t.Cleanup(s.workspace.Shutdown)
	rec := postGeneration(t, s, map[string]any{"prompt": "p", "option": "ltx"})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	g := decodeGeneration(t, rec)
	if rec := doJSON(t, s.Handler(), http.MethodGet, "/api/generations/"+g.ID, nil); rec.Code != http.StatusOK {
		t.Errorf("a strict server hides a generation: %d", rec.Code)
	}
}

func TestGenerations_ATokenIsNeeded(t *testing.T) {
	s := genServer(t, fullCatalog())
	s.auth = newAuthenticator(testToken)
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/generations"}, {http.MethodGet, "/api/generations"},
		{http.MethodGet, "/api/generations/x"}, {http.MethodDelete, "/api/generations/x"},
	} {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}")))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: %d", tc.method, tc.path, rec.Code)
		}
	}
}

// the lists a selector reads say what each model does on this machine, with the same `fit` as the catalog for the same id.
func TestGenerationOptions_EachModelCarriesWhatItDoesOnThisMachine(t *testing.T) {
	s := genServer(t, fullCatalog())
	var got generation.GenerationOptions
	if err := json.Unmarshal([]byte(get(t, s, "/api/generation/options")), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.ImageModels) == 0 {
		t.Fatal("no image models")
	}
	for _, m := range got.ImageModels {
		if m.Fit == nil || m.Fit.Status == "" {
			t.Errorf("the image model %s has no fit: %+v", m.ID, m.Fit)
		}
	}
	withModel := 0
	for _, v := range got.Video {
		if v.CatalogID != "" {
			withModel++
			if v.Fit == nil || v.Fit.Status == "" {
				t.Errorf("the video option %s draws with %s and has no fit", v.ID, v.CatalogID)
			}
		}
	}
	if withModel == 0 {
		t.Error("some video option names the model it draws with")
	}
}

// an option whose model is not installed still names it and says what it would do here: that is what a selector shows next to «not installed».
func TestGenerationOptions_AnOptionWhoseModelIsNotInstalledStillNamesItAndSaysWhatItWouldDo(t *testing.T) {
	cat := fullCatalog()
	for i := range cat {
		if cat[i].Kind == "video" {
			cat[i].Installed = false
		}
	}
	s := genServer(t, cat)
	var got generation.GenerationOptions
	if err := json.Unmarshal([]byte(get(t, s, "/api/generation/options")), &got); err != nil {
		t.Fatal(err)
	}
	named := 0
	for _, v := range got.Video {
		if v.ModelMissing && v.CatalogID != "" {
			named++
			if v.Fit == nil || v.Fit.Status == "" {
				t.Errorf("%s names %s, which is not installed, and has no fit", v.ID, v.CatalogID)
			}
		}
	}
	if named == 0 {
		t.Error("some option whose model is not installed names it (the catalog of this test has more than one)")
	}
}
