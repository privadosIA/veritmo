package workspace

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/edition"
	"veritmo/internal/platform/settings"
	"veritmo/internal/project/installplan"
)

// fakeHub is a Hugging Face with the repositories given (name -> file names it holds, with the downloads it has), that answers every search with all of them
// and counts what it was asked.
type fakeHub struct {
	repos     map[string][]string
	downloads map[string]int
	asked     []string
	// civitai are the models Civitai answers every search with (nil: none); civitaiAsked counts its requests
	civitai      []map[string]any
	civitaiAsked []string
}

func serveHub(t *testing.T, hub *fakeHub, status int) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hub.asked = append(hub.asked, r.URL.RequestURI())
		if status != http.StatusOK {
			http.Error(w, "down", status)
			return
		}
		if r.URL.Path == "/api/models" {
			var list []map[string]string
			for repo := range hub.repos {
				list = append(list, map[string]string{"id": repo})
			}
			_ = json.NewEncoder(w).Encode(list)
			return
		}
		repo := strings.TrimPrefix(r.URL.Path, "/api/models/")
		files, ok := hub.repos[repo]
		if !ok {
			http.NotFound(w, r)
			return
		}
		var sib []map[string]any
		for _, f := range files {
			sib = append(sib, map[string]any{"rfilename": f, "size": 1234})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"downloads": hub.downloads[repo], "siblings": sib, "cardData": map[string]any{"license": "apache-2.0"}})
	}))
	civ := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hub.civitaiAsked = append(hub.civitaiAsked, r.URL.RequestURI())
		if status != http.StatusOK {
			http.Error(w, "down", status)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": hub.civitai})
	}))
	oldCiv := civitaiAPI
	civitaiAPI = civ.URL
	t.Cleanup(func() { civitaiAPI = oldCiv; civ.Close() })
	old := hfAPI
	hfAPI = srv.URL
	hfCache.Lock()
	hfCache.m = map[string]keptLicence{}
	hfCache.Unlock()
	t.Cleanup(func() { hfAPI = old; srv.Close() })
}

// planWithMissing keeps a plan that waits for the files given (none in the catalog, none with an address) and returns its id.
func planWithMissing(t *testing.T, s *testServer, again string, files ...string) string {
	t.Helper()
	var needs []installplan.Need
	for _, f := range files {
		needs = append(needs, installplan.Need{File: f, Role: "diffusion_model"})
	}
	return s.plans.put(s.resolveNeeds(needs), needs, again)
}

type foundAnswer struct {
	Needs []FoundNeed `json:"needs"`
}

func find(t *testing.T, s *testServer, id string) (int, foundAnswer) {
	t.Helper()
	return findFrom(t, s, id, nil)
}

// findFrom is find with the sites the person chose (nil: automatic).
func findFrom(t *testing.T, s *testServer, id string, sources []string) (int, foundAnswer) {
	t.Helper()
	body := map[string]any{"install_id": id}
	if sources != nil {
		body["sources"] = sources
	}
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/find", body)
	var out foundAnswer
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// The repository of the publisher goes before a copy that has more downloads, and the suggestion is the address of the file itself.
func TestImportFind_ThePublishersOwnRepositoryGoesFirst(t *testing.T) {
	s, _ := newProjectsServer(t)
	const file = "ltx-2.3-22b-distilled-fp8.safetensors"
	hub := &fakeHub{repos: map[string][]string{"someone/ltx-copy": {file}, "Lightricks/LTX-2.3-fp8": {"README.md", file}, "other/unrelated": {"x.safetensors"}},
		downloads: map[string]int{"someone/ltx-copy": 50000, "Lightricks/LTX-2.3-fp8": 10}}
	serveHub(t, hub, http.StatusOK)

	code, got := find(t, s, planWithMissing(t, s, "", file))
	if code != http.StatusOK || len(got.Needs) != 1 || got.Needs[0].File != file {
		t.Fatalf("%d %+v", code, got)
	}
	sug := got.Needs[0].Suggestions
	if len(sug) != 2 || sug[0].Repo != "Lightricks/LTX-2.3-fp8" || !sug[0].Official || sug[1].Official {
		t.Fatalf("suggestions = %+v", sug)
	}
	if sug[0].URL != "https://huggingface.co/Lightricks/LTX-2.3-fp8/resolve/main/"+file || sug[0].Size != 1234 || sug[0].Licence == "" {
		t.Errorf("suggestion = %+v", sug[0])
	}
	if got.Needs[0].Note != "" {
		t.Errorf("note = %q", got.Needs[0].Note)
	}
	// only the name of the file was sent
	for _, q := range hub.asked {
		if strings.Contains(strings.ToLower(q), "jesus") || strings.Contains(q, "install") {
			t.Errorf("a request carried more than the name: %s", q)
		}
	}
}

// The suggestion is only a suggestion: it goes through the plan like an address typed by hand, and nothing was kept before that.
func TestImportFind_ASuggestionGoesThroughThePlanLikeATypedAddress(t *testing.T) {
	s, _ := newProjectsServer(t)
	const file = "ltx-2.3-22b-distilled-lora-384-1.1.safetensors"
	serveHub(t, &fakeHub{repos: map[string][]string{"Lightricks/LTX-2.3": {file}}}, http.StatusOK)
	id := planWithMissing(t, s, "", file)
	_, got := find(t, s, id)
	if len(got.Needs[0].Suggestions) != 1 {
		t.Fatalf("%+v", got)
	}
	if sp, _ := s.plans.getFull(id); len(sp.plan.Install) != 0 || len(sp.given) != 0 {
		t.Fatalf("the search changed the plan: %+v", sp.plan.Install)
	}
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/plan", map[string]any{"install_id": id, "urls": map[string]string{file: got.Needs[0].Suggestions[0].URL}})
	var out struct {
		Install installplan.Plan `json:"install"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil || len(out.Install.Install) != 1 || out.Install.Install[0].Host != "huggingface.co" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestImportFind_ANameNobodyHasANoConnectionAndTheSwitchOffAreEmptyListsWithANote(t *testing.T) {
	s, _ := newProjectsServer(t)
	const file = "nobody-has-this.safetensors"
	id := planWithMissing(t, s, "", file)

	serveHub(t, &fakeHub{repos: map[string][]string{"a/b": {"other.safetensors"}}}, http.StatusOK)
	if code, got := find(t, s, id); code != http.StatusOK || len(got.Needs[0].Suggestions) != 0 || !strings.Contains(got.Needs[0].Note, "no Hugging Face repository") {
		t.Errorf("a name nobody has: %d %+v", code, got)
	}
	serveHub(t, &fakeHub{}, http.StatusServiceUnavailable)
	if code, got := find(t, s, id); code != http.StatusOK || len(got.Needs[0].Suggestions) != 0 || !strings.Contains(got.Needs[0].Note, "could not be reached") {
		t.Errorf("no connection: %d %+v", code, got)
	}

	hub := &fakeHub{repos: map[string][]string{"a/b": {file}}}
	serveHub(t, hub, http.StatusOK)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := settings.Save(settings.File{NoImportSearch: true}); err != nil {
		t.Fatal(err)
	}
	if code, got := find(t, s, id); code != http.StatusOK || len(got.Needs[0].Suggestions) != 0 || !strings.Contains(got.Needs[0].Note, "search is off") || len(hub.asked) != 0 {
		t.Errorf("switch off: %d %+v asked %v", code, got, hub.asked)
	}
	if code, _ := find(t, s, "plan-gone"); code != http.StatusNotFound {
		t.Errorf("an unknown plan: %d", code)
	}
}

func TestImportFind_APickledFormatIsNotLookedFor(t *testing.T) {
	if got, note := findFile(t.Context(), "model.ckpt", nil, true, true); got != nil || !strings.Contains(note, "not installed") && !strings.Contains(note, "does not install") {
		t.Errorf("%v %q", got, note)
	}
}

// An installed entry of the family is offered with what differs, only for a checkpoint; choosing it rewrites the paths of the scenes.yaml and the file leaves the plan.
func TestImportPlan_AnInstalledEquivalentIsOfferedAndUsedOnlyWhenChosen(t *testing.T) {
	s, projects := newProjectsServer(t)
	repo := filepath.Dir(projects)
	var ltx string
	for _, e := range s.catalog {
		if strings.HasPrefix(e.ID, "video-ltx-") {
			for _, f := range e.Files {
				p := filepath.Join(repo, "models", filepath.FromSlash(f.Name))
				_ = os.MkdirAll(filepath.Dir(p), 0o755)
				if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
					t.Fatal(err)
				}
				if f.Role == "model" {
					ltx = f.Name
				}
			}
			break
		}
	}
	if ltx == "" {
		t.Skip("no LTX entry in the catalog of this edition")
	}
	const file = "ltx-2.3-22b-distilled-fp8.safetensors"
	again := "defaults:\n  animate:\n    diffusion_model: models/" + file + "\n    vae: models/video/keep.safetensors\n"
	id := planWithMissing(t, s, again, file, "other-model.safetensors")

	sp, _ := s.plans.getFull(id)
	var offered, other int
	for _, u := range sp.plan.Unresolved {
		if u.File == file {
			offered = len(u.Alternatives)
			if offered == 1 && (!u.Alternatives[0].Differs || u.Alternatives[0].File != ltx || u.Alternatives[0].Note == "") {
				t.Errorf("alternative = %+v", u.Alternatives[0])
			}
		} else {
			other = len(u.Alternatives)
		}
	}
	if offered != 1 || other != 0 {
		t.Fatalf("offered %d for the checkpoint and %d for another family", offered, other)
	}
	if sp.again != again || len(sp.used) != 0 {
		t.Fatal("offering changed something")
	}

	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/plan", map[string]any{"install_id": id, "use": map[string]string{file: "not-an-entry"}})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("an entry that was not offered: %d %s", rec.Code, rec.Body)
	}
	catalogID := sp.plan.Unresolved[0].Alternatives[0].CatalogID
	rec = doJSON(t, s.Handler(), http.MethodPost, "/api/import/plan", map[string]any{"install_id": id, "use": map[string]string{file: catalogID}})
	var out struct {
		Install installplan.Plan `json:"install"`
		Again   string           `json:"again"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(out.Again, "diffusion_model: models/"+ltx) || !strings.Contains(out.Again, "vae: models/video/keep.safetensors") || strings.Contains(out.Again, file) {
		t.Errorf("again = %q", out.Again)
	}
	for _, u := range out.Install.Unresolved {
		if u.File == file {
			t.Errorf("the chosen file is still waiting: %+v", u)
		}
	}
}

// civitaiModel is a model of Civitai with a version that has the file.
func civitaiModel(file string, version int64, nsfw bool, downloads int, format string) map[string]any {
	return map[string]any{"id": version * 10, "name": "A model", "type": "Checkpoint", "nsfw": nsfw, "creator": map[string]string{"username": "maker"},
		"stats":         map[string]int{"downloadCount": downloads},
		"modelVersions": []map[string]any{{"id": version, "files": []map[string]any{{"name": file, "sizeKB": 2.0, "metadata": map[string]string{"format": format}, "hashes": map[string]string{"SHA256": "ABCD"}}}}}}
}

func sourcesOf(got foundAnswer) []string {
	var out []string
	for _, sg := range got.Needs[0].Suggestions {
		out = append(out, sg.Source)
	}
	return out
}

// Without sources the search is Hugging Face and, only for what it does not have and where this edition downloads from Civitai, Civitai.
func TestImportFind_CivitaiBacksUpHuggingFaceWhereTheEditionDownloadsFromIt(t *testing.T) {
	s, _ := newProjectsServer(t)
	const file = "only-on-civitai.safetensors"
	hub := &fakeHub{repos: map[string][]string{"a/b": {"other.safetensors"}}, civitai: []map[string]any{civitaiModel(file, 77, false, 5, "SafeTensor")}}
	serveHub(t, hub, http.StatusOK)
	_, got := find(t, s, planWithMissing(t, s, "", file))
	if !civitaiDownloads() {
		if len(got.Needs[0].Suggestions) != 0 || len(hub.civitaiAsked) != 0 {
			t.Fatalf("Civitai must not be searched: %+v asked %v", got, hub.civitaiAsked)
		}
		return
	}
	sug := got.Needs[0].Suggestions
	if len(sug) != 1 || sug[0].Source != SourceCivitai || sug[0].URL != "https://civitai.com/api/download/models/77" || !sug[0].NeedsKey || sug[0].Type != "Checkpoint" ||
		sug[0].Page != "https://civitai.com/models/770?modelVersionId=77" || sug[0].Repo != "maker/A model" || sug[0].SHA256 != "abcd" || sug[0].Size != 2048 {
		t.Fatalf("suggestions = %+v", sug)
	}
}

// Hugging Face having the file is enough: Civitai is not asked.
func TestImportFind_CivitaiIsNotAskedWhenHuggingFaceHasTheFile(t *testing.T) {
	s, _ := newProjectsServer(t)
	const file = "on-both.safetensors"
	hub := &fakeHub{repos: map[string][]string{"a/b": {file}}, civitai: []map[string]any{civitaiModel(file, 5, false, 1, "SafeTensor")}}
	serveHub(t, hub, http.StatusOK)
	_, got := find(t, s, planWithMissing(t, s, "", file))
	if srcs := sourcesOf(got); len(srcs) != 1 || srcs[0] != SourceHuggingFace || len(hub.civitaiAsked) != 0 {
		t.Fatalf("sources %v, Civitai asked %v", srcs, hub.civitaiAsked)
	}
}

// The person chooses: only the sites named, in that order, and an unknown name is a 400.
func TestImportFind_ThePersonChoosesTheSites(t *testing.T) {
	if !civitaiDownloads() {
		t.Skip("this edition does not search Civitai")
	}
	s, _ := newProjectsServer(t)
	const file = "on-both.safetensors"
	hub := &fakeHub{repos: map[string][]string{"a/b": {file}}, civitai: []map[string]any{civitaiModel(file, 5, false, 1, "SafeTensor")}}
	serveHub(t, hub, http.StatusOK)
	id := planWithMissing(t, s, "", file)

	_, got := findFrom(t, s, id, []string{"civitai"})
	if srcs := sourcesOf(got); len(srcs) != 1 || srcs[0] != SourceCivitai {
		t.Errorf("civitai only: %v", srcs)
	}
	hub.civitaiAsked = nil
	_, got = findFrom(t, s, id, []string{"huggingface"})
	if srcs := sourcesOf(got); len(srcs) != 1 || srcs[0] != SourceHuggingFace || len(hub.civitaiAsked) != 0 {
		t.Errorf("huggingface only: %v asked %v", srcs, hub.civitaiAsked)
	}
	_, got = findFrom(t, s, id, []string{"huggingface", "civitai"})
	if srcs := sourcesOf(got); len(srcs) != 2 || srcs[0] != SourceHuggingFace || srcs[1] != SourceCivitai {
		t.Errorf("both: %v", srcs)
	}
	if code, _ := findFrom(t, s, id, []string{"gitlab"}); code != http.StatusBadRequest {
		t.Errorf("an unknown source: %d", code)
	}
}

// Without Civitai downloads, a named Civitai gives an empty list with a note and sends nothing to it.
func TestImportFind_PublicEditionNeverSendsAnythingToCivitai(t *testing.T) {
	if civitaiDownloads() {
		t.Skip("this build searches Civitai")
	}
	s, _ := newProjectsServer(t)
	const file = "x.safetensors"
	hub := &fakeHub{civitai: []map[string]any{civitaiModel(file, 5, false, 1, "SafeTensor")}}
	serveHub(t, hub, http.StatusOK)
	_, got := findFrom(t, s, planWithMissing(t, s, "", file), []string{"civitai"})
	if len(got.Needs[0].Suggestions) != 0 || !strings.Contains(got.Needs[0].Note, "does not download from Civitai") || len(hub.civitaiAsked) != 0 {
		t.Fatalf("%+v asked %v", got, hub.civitaiAsked)
	}
}

// Pickled files are never suggested, and a model marked for adults is left out by a server that hides them.
func TestFindCivitai_LeavesOutPickledFilesAndAdultModelsOfACensoredServer(t *testing.T) {
	const file = "m.safetensors"
	hub := &fakeHub{civitai: []map[string]any{civitaiModel(file, 1, false, 9, "PickleTensor"), civitaiModel(file, 2, true, 8, "SafeTensor"), civitaiModel(file, 3, false, 7, "SafeTensor")}}
	serveHub(t, hub, http.StatusOK)
	got, _ := findCivitai(t.Context(), file, false)
	if len(got) != 1 || got[0].URL != "https://civitai.com/api/download/models/3" {
		t.Fatalf("censored: %+v", got)
	}
	got, _ = findCivitai(t.Context(), file, true)
	if len(got) != 2 || !got[0].Adult || got[0].URL != "https://civitai.com/api/download/models/2" {
		t.Fatalf("shows everything: %+v", got)
	}
	got, note := findCivitai(t.Context(), "nothing.safetensors", true)
	if got != nil || !strings.Contains(note, "no model of Civitai") {
		t.Errorf("%v %q", got, note)
	}
	serveHub(t, &fakeHub{}, http.StatusServiceUnavailable)
	if got, note := findCivitai(t.Context(), file, true); got != nil || !strings.Contains(note, "could not be reached") {
		t.Errorf("%v %q", got, note)
	}
}

// A Civitai address given by the person needs the key where the edition downloads from Civitai; elsewhere it is not proposed, since the download would be refused.
func TestImportPlan_ACivitaiAddressNeedsTheKey(t *testing.T) {
	s, _ := newProjectsServer(t)
	const file = "from-civitai.safetensors"
	id := planWithMissing(t, s, "", file)
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/plan", map[string]any{"install_id": id, "urls": map[string]string{file: "https://civitai.com/api/download/models/77"}})
	var out struct {
		Install installplan.Plan `json:"install"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if edition.CivitaiEnabled() {
		if len(out.Install.Install) != 1 || out.Install.Install[0].Token != "civitai" {
			t.Fatalf("with Civitai: %s", rec.Body)
		}
		return
	}
	if len(out.Install.Install) != 0 || len(out.Install.Unresolved) != 1 || !strings.Contains(out.Install.Unresolved[0].Reason, "does not download from Civitai") {
		t.Fatalf("without Civitai: %s", rec.Body)
	}
}
