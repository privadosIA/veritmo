package workspace

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/licence"
	recipefile "veritmo/internal/project/recipe"
)

type installAnswer struct {
	InstallID string `json:"install_id"`
	Install   struct {
		Install []struct {
			ID      string   `json:"id"`
			Name    string   `json:"name"`
			Kind    string   `json:"kind"`
			Licence string   `json:"licence"`
			Outside bool     `json:"outside"`
			Host    string   `json:"host"`
			For     []string `json:"for"`
			Files   []struct {
				Name string `json:"name"`
				URL  string `json:"url"`
			} `json:"files"`
		} `json:"install"`
		Licences []struct {
			ID    string `json:"id"`
			Terms struct {
				Name      string `json:"name"`
				Territory string `json:"territory"`
			} `json:"terms"`
		} `json:"licences"`
		Unresolved []struct {
			File, Reason, Action string
		} `json:"unresolved"`
		Fits bool `json:"fits"`
	} `json:"install"`
}

// An H3 clip opened on a server that has none of its models: the plan installs its set, asks for the licence, and the install goes ahead only with it.
func TestImportInstall_AnH3ClipOnAnEmptyServerNeedsItsLicenceAndInstallsThroughTheDownloads(t *testing.T) {
	s := newTestServer(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	s.assetsRoot = t.TempDir()
	rec, file := recipeNamingModel(t, s, licence.MiniMaxH3Community)
	out := postFile(t, s, blankPNG(t, rec), "application/octet-stream")
	if out.Code != http.StatusOK {
		t.Fatalf("%d %s", out.Code, out.Body)
	}
	var a installAnswer
	if err := json.Unmarshal(out.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	if a.InstallID == "" || len(a.Install.Licences) != 1 || a.Install.Licences[0].ID != licence.MiniMaxH3Community {
		t.Fatalf("answer = %s", out.Body)
	}
	if tm := a.Install.Licences[0].Terms; tm.Name == "" || tm.Name == licence.MiniMaxH3Community || tm.Territory == "" {
		t.Errorf("the plan must carry the terms to read: %+v", a.Install.Licences[0])
	}
	found := false
	for _, it := range a.Install.Install {
		for _, f := range it.Files {
			found = found || filepath.Base(f.Name) == file
		}
	}
	if !found {
		t.Fatalf("%s is not in the plan: %s", file, out.Body)
	}

	var asked []DownloadSpec
	s.startDownload = func(sp DownloadSpec) (string, error) { asked = append(asked, sp); return "dl-1", nil }
	// without the acceptance nothing starts
	res := postJSON(t, s, "/api/import/install", map[string]any{"install_id": a.InstallID})
	if res.Code != http.StatusAccepted || len(asked) != 0 || !strings.Contains(res.Body.String(), "licence") {
		t.Fatalf("without the licence: %d %s (asked %+v)", res.Code, res.Body, asked)
	}
	// with it, the entry goes to the downloads with the licence the person sent
	res = postJSON(t, s, "/api/import/install", map[string]any{"install_id": a.InstallID, "accept_licences": []string{licence.MiniMaxH3Community}, "client": "test"})
	if res.Code != http.StatusAccepted || len(asked) == 0 {
		t.Fatalf("accepted: %d %s", res.Code, res.Body)
	}
	for _, sp := range asked {
		if sp.ID == "" || sp.AcceptLicence != licence.MiniMaxH3Community || sp.Client != "test" {
			t.Errorf("download = %+v", sp)
		}
	}
	if res := postJSON(t, s, "/api/import/install", map[string]any{"install_id": "plan-nope"}); res.Code != http.StatusNotFound {
		t.Errorf("an unknown plan: %d", res.Code)
	}
}

// A ComfyUI picture whose workflow says where its LoRAs are: only an allowed host is proposed, and nothing is fetched until the person confirms the address.
func TestImportInstall_AComfyUIWorkflowProposesItsAddressesAndFollowsOnlyTheConfirmedOnes(t *testing.T) {
	s := newTestServer(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	s.assetsRoot = t.TempDir()
	graph, err := os.ReadFile(filepath.Join("..", "..", "project", "comfyimport", "testdata", "t2i_two_loras.json"))
	if err != nil {
		t.Fatal(err)
	}
	const good = "https://huggingface.co/someone/styles/resolve/main/watercolor.safetensors"
	wf := `{"nodes":[{"properties":{"models":[{"name":"watercolor.safetensors","url":"` + good + `","directory":"loras"},{"name":"detail.safetensors","url":"https://evil.example/detail.safetensors"},{"name":"juggernautXL_v9.safetensors","url":"https://huggingface.co/x/y/resolve/main/old.ckpt"}]}}]}`
	p := filepath.Join(t.TempDir(), "c.png")
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := recipefile.WritePNG(p, map[string]string{"prompt": string(graph), "workflow": wf}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	out := postFile(t, s, data, "image/png")
	if out.Code != http.StatusOK {
		t.Fatalf("%d %s", out.Code, out.Body)
	}
	var a installAnswer
	_ = json.Unmarshal(out.Body.Bytes(), &a)
	var proposed bool
	for _, it := range a.Install.Install {
		if it.Outside {
			proposed = it.Host == "huggingface.co" && it.Name == "watercolor.safetensors"
		}
	}
	if !proposed {
		t.Fatalf("the allowed address was not proposed: %s", out.Body)
	}
	reasons := map[string]string{}
	for _, u := range a.Install.Unresolved {
		reasons[u.File] = u.Reason
	}
	if !strings.Contains(reasons["detail.safetensors"], "evil.example") || !strings.Contains(reasons["juggernautXL_v9.safetensors"], "pickle") {
		t.Errorf("unresolved = %+v", a.Install.Unresolved)
	}

	var asked []DownloadSpec
	s.startDownload = func(sp DownloadSpec) (string, error) { asked = append(asked, sp); return "dl-2", nil }
	if res := postJSON(t, s, "/api/import/install", map[string]any{"install_id": a.InstallID}); len(asked) != 0 {
		t.Fatalf("an address nobody confirmed was followed: %d %s", res.Code, res.Body)
	}
	postJSON(t, s, "/api/import/install", map[string]any{"install_id": a.InstallID, "confirm_urls": []string{good}})
	if len(asked) != 1 || asked[0].URL != good || asked[0].Kind != "lora" && asked[0].Kind != "model" {
		t.Fatalf("asked = %+v", asked)
	}
}

// A LoRA of the person's own, with no address: the plan asks for the file and accepts any file with the hash the recipe recorded, under the recipe's name.
func TestImportDrop_AFileWithTheRecordedHashIsAcceptedUnderTheRecipesName(t *testing.T) {
	s := newTestServer(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	s.assetsRoot = t.TempDir()
	content := []byte("lora weights")
	sum := sha256.Sum256(content)
	rec, _ := recipeNamingModel(t, s, "")
	rec.LoRAs = []recipefile.LoRA{{File: "mine.safetensors", SHA256: hex.EncodeToString(sum[:]), Weight: 0.8}}
	out := postFile(t, s, blankPNG(t, rec), "image/png")
	var a installAnswer
	_ = json.Unmarshal(out.Body.Bytes(), &a)
	if a.InstallID == "" {
		t.Fatalf("no plan: %s", out.Body)
	}
	drop := func(body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/import/drop?install_id="+a.InstallID, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/octet-stream")
		rr := httptest.NewRecorder()
		s.Handler().ServeHTTP(rr, req)
		return rr
	}
	if rr := drop([]byte("some other file")); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a file that matches nothing: %d %s", rr.Code, rr.Body)
	}
	if rr := drop(content); rr.Code != http.StatusOK {
		t.Fatalf("the right file: %d %s", rr.Code, rr.Body)
	}
	if b, err := os.ReadFile(filepath.Join(s.assetsRoot, "models", "loras", "mine.safetensors")); err != nil || !bytes.Equal(b, content) {
		t.Fatalf("installed = %q (%v)", b, err)
	}
	if rr := drop(content); rr.Code != http.StatusConflict {
		t.Errorf("twice: %d", rr.Code)
	}
}

// A ComfyUI workflow in the editor format cannot be made again, but its models are offered to download, each under the licence of its model page: a permissive
// licence is shown, any other is asked for before the download, a gated model needs the key, and what is downloaded is labelled as coming from ComfyUI.
func TestImportInstall_AnEditorWorkflowOffersItsModelsUnderTheirLicences(t *testing.T) {
	s := newTestServer(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	s.assetsRoot = t.TempDir()
	fakeHuggingFace(t, map[string]string{
		"Org/Edit":    `{"cardData": {"license": "apache-2.0"}}`,
		"Other/Light": `{"cardData": {"license": "other", "license_name": "Light Licence", "license_link": "https://huggingface.co/Other/Light/blob/main/LICENSE"}, "gated": "auto"}`,
	})
	const edit = "https://huggingface.co/Org/Edit/resolve/main/qwen_edit.safetensors"
	const light = "https://huggingface.co/Other/Light/resolve/main/light.safetensors"
	wf := `{"nodes": [], "links": [], "definitions": {"subgraphs": [{"nodes": [
		{"properties": {"models": [{"name": "qwen_edit.safetensors", "url": "` + edit + `", "directory": "diffusion_models"}]}},
		{"properties": {"models": [{"name": "light.safetensors", "url": "` + light + `", "directory": "loras"}]}}]}]}}`
	out := postFile(t, s, []byte(wf), "application/octet-stream")
	if out.Code != http.StatusOK {
		t.Fatalf("%d %s", out.Code, out.Body)
	}
	var a struct {
		installAnswer
		Kind    string `json:"kind"`
		Refused string `json:"refused"`
		Again   string `json:"again"`
	}
	_ = json.Unmarshal(out.Body.Bytes(), &a)
	if a.Kind != "workflow" || a.Refused == "" || a.Again != "" {
		t.Fatalf("an editor workflow is listed, not made again: %s", out.Body)
	}
	var open, closed, nameOf = "", "", ""
	for _, it := range a.Install.Install {
		nameOf = it.Name
		switch nameOf {
		case "qwen_edit.safetensors":
			open = it.Licence
		case "light.safetensors":
			closed = it.Licence
		}
	}
	if open != "" || closed != "hf:Other/Light" {
		t.Fatalf("only the restrictive licence is asked for: open %q closed %q in %s", open, closed, out.Body)
	}
	if len(a.Install.Licences) != 1 || a.Install.Licences[0].Terms.Name != "Light Licence" {
		t.Fatalf("licences: %+v", a.Install.Licences)
	}

	var asked []DownloadSpec
	s.startDownload = func(sp DownloadSpec) (string, error) { asked = append(asked, sp); return "dl-" + sp.Name, nil }
	s.tokens = TokenInfo{HuggingFace: true}
	postJSON(t, s, "/api/import/install", map[string]any{"install_id": a.InstallID, "confirm_urls": []string{edit, light}})
	if len(asked) != 1 || asked[0].Name != "qwen_edit.safetensors" || asked[0].Origin != OriginComfyUI {
		t.Fatalf("without the acceptance only the permissive one goes, labelled as ComfyUI's: %+v", asked)
	}
	asked = nil
	postJSON(t, s, "/api/import/install", map[string]any{"install_id": a.InstallID, "confirm_urls": []string{edit, light}, "accept_licences": []string{"hf:Other/Light"}})
	var lora DownloadSpec
	for _, sp := range asked {
		if sp.Name == "light.safetensors" {
			lora = sp
		}
	}
	if len(asked) != 2 || lora.Kind != "lora" || lora.Licence != "Light Licence" || lora.LicenceURL == "" {
		t.Fatalf("accepted: the LoRA goes to the LoRAs folder with its licence: %+v", asked)
	}
}

// A file that only names its LoRA (no address, no hash): the person says where it is, the plan is made again with it as a file outside the catalog, under the
// licence of its page, and it is followed only when confirmed.
func TestImportPlan_AnAddressForAFileTheRecipeOnlyNamesBecomesAnOutsideItem(t *testing.T) {
	s := newTestServer(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	s.assetsRoot = t.TempDir()
	fakeHuggingFace(t, map[string]string{"Org/Styles": `{"cardData": {"license": "other", "license_name": "Light Licence"}}`})
	rec, _ := recipeNamingModel(t, s, "")
	rec.LoRAs = []recipefile.LoRA{{File: "mine.safetensors", Weight: 0.8}}
	out := postFile(t, s, blankPNG(t, rec), "image/png")
	var a installAnswer
	_ = json.Unmarshal(out.Body.Bytes(), &a)
	if a.InstallID == "" || len(a.Install.Unresolved) == 0 {
		t.Fatalf("no plan waiting for a file: %s", out.Body)
	}
	const page = "https://huggingface.co/Org/Styles/blob/main/mine.safetensors"
	const file = "https://huggingface.co/Org/Styles/resolve/main/mine.safetensors"

	if res := postJSON(t, s, "/api/import/plan", map[string]any{"install_id": a.InstallID, "urls": map[string]string{"other.safetensors": file}}); res.Code != http.StatusBadRequest {
		t.Errorf("a name the plan does not wait for: %d %s", res.Code, res.Body)
	}
	if res := postJSON(t, s, "/api/import/plan", map[string]any{"install_id": a.InstallID, "urls": map[string]string{"mine.safetensors": "not an address"}}); res.Code != http.StatusBadRequest {
		t.Errorf("not an address: %d %s", res.Code, res.Body)
	}
	if res := postJSON(t, s, "/api/import/plan", map[string]any{"install_id": "plan-none", "urls": map[string]string{"mine.safetensors": file}}); res.Code != http.StatusNotFound {
		t.Errorf("unknown plan: %d", res.Code)
	}

	// a host that is not allowed is skipped with the reason, and the file stays to be given
	res := postJSON(t, s, "/api/import/plan", map[string]any{"install_id": a.InstallID, "urls": map[string]string{"mine.safetensors": "https://evil.example/mine.safetensors"}})
	var bad struct {
		Skipped []struct{ Item, Reason string } `json:"skipped"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &bad)
	if res.Code != http.StatusOK || len(bad.Skipped) != 1 || !strings.Contains(bad.Skipped[0].Reason, "evil.example") {
		t.Fatalf("a host that is not allowed: %d %s", res.Code, res.Body)
	}

	res = postJSON(t, s, "/api/import/plan", map[string]any{"install_id": a.InstallID, "urls": map[string]string{"mine.safetensors": page}})
	var again struct {
		installAnswer
		Skipped []struct{ Item, Reason string } `json:"skipped"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &again)
	var found bool
	for _, it := range again.Install.Install {
		if it.Outside && it.Name == "mine.safetensors" {
			found = it.Host == "huggingface.co" && it.Files[0].URL == file && it.Licence == "hf:Org/Styles"
		}
	}
	if res.Code != http.StatusOK || !found || len(again.Skipped) != 0 || again.InstallID != a.InstallID {
		t.Fatalf("the address entered the plan: %d %s", res.Code, res.Body)
	}
	if len(again.Install.Licences) == 0 || again.Install.Licences[0].Terms.Name != "Light Licence" {
		t.Errorf("its licence is shown to be read: %+v", again.Install.Licences)
	}

	var asked []DownloadSpec
	s.startDownload = func(sp DownloadSpec) (string, error) { asked = append(asked, sp); return "dl-" + sp.Name, nil }
	postJSON(t, s, "/api/import/install", map[string]any{"install_id": a.InstallID, "accept_licences": []string{"hf:Org/Styles"}})
	for _, sp := range asked {
		if sp.Name == "mine.safetensors" {
			t.Fatalf("an address nobody confirmed was followed: %+v", asked)
		}
	}
	// the same call, sending the address with the confirmation (the page as it was typed)
	postJSON(t, s, "/api/import/install", map[string]any{"install_id": a.InstallID, "accept_licences": []string{"hf:Org/Styles"}, "confirm_urls": []string{page}})
	var lora DownloadSpec
	for _, sp := range asked {
		if sp.Name == "mine.safetensors" {
			lora = sp
		}
	}
	if lora.URL != file || lora.Kind != "lora" || lora.Origin != OriginComfyUI {
		t.Fatalf("asked = %+v", asked)
	}
}

// `urls` in the install call itself: the address and its confirmation go together, and a host that is not allowed comes back in skipped.
func TestImportInstall_UrlsAreGivenWithTheConfirmation(t *testing.T) {
	s := newTestServer(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	s.assetsRoot = t.TempDir()
	fakeHuggingFace(t, map[string]string{"Org/Styles": `{"cardData": {"license": "apache-2.0"}}`})
	rec, _ := recipeNamingModel(t, s, "")
	rec.LoRAs = []recipefile.LoRA{{File: "mine.safetensors", Weight: 0.8}}
	var a installAnswer
	_ = json.Unmarshal(postFile(t, s, blankPNG(t, rec), "image/png").Body.Bytes(), &a)
	var asked []DownloadSpec
	s.startDownload = func(sp DownloadSpec) (string, error) { asked = append(asked, sp); return "dl-" + sp.Name, nil }
	const file = "https://huggingface.co/Org/Styles/resolve/main/mine.safetensors"

	res := postJSON(t, s, "/api/import/install", map[string]any{"install_id": a.InstallID, "urls": map[string]string{"mine.safetensors": "https://evil.example/m.safetensors"}, "confirm_urls": []string{"https://evil.example/m.safetensors"}})
	if res.Code != http.StatusAccepted || !strings.Contains(res.Body.String(), "evil.example") {
		t.Fatalf("a host that is not allowed: %d %s", res.Code, res.Body)
	}
	for _, sp := range asked {
		if sp.Name == "mine.safetensors" {
			t.Fatalf("followed: %+v", asked)
		}
	}
	if res := postJSON(t, s, "/api/import/install", map[string]any{"install_id": a.InstallID, "urls": map[string]string{"nothing.safetensors": file}}); res.Code != http.StatusBadRequest {
		t.Fatalf("a name the plan does not wait for: %d %s", res.Code, res.Body)
	}
	postJSON(t, s, "/api/import/install", map[string]any{"install_id": a.InstallID, "urls": map[string]string{"mine.safetensors": file}, "confirm_urls": []string{file}})
	var got bool
	for _, sp := range asked {
		got = got || sp.Name == "mine.safetensors" && sp.URL == file
	}
	if !got {
		t.Fatalf("asked = %+v", asked)
	}
}

// With no hash recorded, a file is given by its name: it is accepted only for a name the plan waits for and only when it is a whole file of its format.
func TestImportDrop_AFileWithoutARecordedHashIsGivenByNameAndItsFormatIsChecked(t *testing.T) {
	s := newTestServer(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	s.assetsRoot = t.TempDir()
	rec, _ := recipeNamingModel(t, s, "")
	rec.LoRAs = []recipefile.LoRA{{File: "mine.safetensors", Weight: 0.8}}
	var a installAnswer
	_ = json.Unmarshal(postFile(t, s, blankPNG(t, rec), "image/png").Body.Bytes(), &a)
	drop := func(name string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/import/drop?install_id="+a.InstallID+"&name="+name, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/octet-stream")
		rr := httptest.NewRecorder()
		s.Handler().ServeHTTP(rr, req)
		return rr
	}
	header := `{"w":{"dtype":"F32","shape":[2],"data_offsets":[0,8]}}`
	whole := append(append(le64(len(header)), header...), make([]byte, 8)...)
	if rr := drop("other.safetensors", whole); rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("a name nobody waits for: %d %s", rr.Code, rr.Body)
	}
	if rr := drop("mine.safetensors", []byte("not a model")); rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("not a safetensors file: %d %s", rr.Code, rr.Body)
	}
	if rr := drop("mine.safetensors", whole[:len(whole)-3]); rr.Code != http.StatusUnprocessableEntity {
		t.Errorf("cut short: %d %s", rr.Code, rr.Body)
	}
	rr := drop("mine.safetensors", whole)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"unverified":true`) {
		t.Fatalf("a whole file: %d %s", rr.Code, rr.Body)
	}
	if b, err := os.ReadFile(filepath.Join(s.assetsRoot, "models", "loras", "mine.safetensors")); err != nil || !bytes.Equal(b, whole) {
		t.Fatalf("installed = %v", err)
	}
	if rr := drop("mine.safetensors", whole); rr.Code != http.StatusConflict {
		t.Errorf("twice: %d", rr.Code)
	}
}

func le64(n int) []byte {
	b := make([]byte, 8)
	for i := 0; i < 8; i++ {
		b[i] = byte(n >> (8 * i))
	}
	return b
}

// An address the person gave can be changed or taken back without opening the file again: the file goes back to the plan as it was; once the file is on
// the server its address is no longer theirs to change.
func TestImportPlan_AnAddressGivenCanBeChangedOrTakenBack(t *testing.T) {
	s := newTestServer(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	s.assetsRoot = t.TempDir()
	fakeHuggingFace(t, map[string]string{"Org/Styles": `{"cardData": {"license": "apache-2.0"}}`, "Org/Other": `{"cardData": {"license": "apache-2.0"}}`})
	rec, _ := recipeNamingModel(t, s, "")
	rec.LoRAs = []recipefile.LoRA{{File: "mine.safetensors", Weight: 0.8}}
	var a installAnswer
	_ = json.Unmarshal(postFile(t, s, blankPNG(t, rec), "image/png").Body.Bytes(), &a)
	const first = "https://huggingface.co/Org/Styles/resolve/main/mine.safetensors"
	const second = "https://huggingface.co/Org/Other/resolve/main/mine.safetensors"
	plan := func(urls map[string]string) (int, installAnswer) {
		res := postJSON(t, s, "/api/import/plan", map[string]any{"install_id": a.InstallID, "urls": urls})
		var out installAnswer
		_ = json.Unmarshal(res.Body.Bytes(), &out)
		return res.Code, out
	}
	addressOf := func(p installAnswer) string {
		for _, it := range p.Install.Install {
			if it.Outside && it.Name == "mine.safetensors" {
				return it.Files[0].URL
			}
		}
		return ""
	}
	waiting := func(p installAnswer) bool {
		for _, u := range p.Install.Unresolved {
			if u.File == "mine.safetensors" && u.Action == "drop" {
				return true
			}
		}
		return false
	}

	if code, p := plan(map[string]string{"mine.safetensors": first}); code != 200 || addressOf(p) != first || waiting(p) {
		t.Fatalf("the first address: %d %+v", code, p.Install)
	}
	if code, p := plan(map[string]string{"mine.safetensors": second}); code != 200 || addressOf(p) != second {
		t.Fatalf("changed: %d %+v", code, p.Install)
	}
	if code, p := plan(map[string]string{"mine.safetensors": ""}); code != 200 || addressOf(p) != "" || !waiting(p) {
		t.Fatalf("taken back: %d %+v", code, p.Install)
	}
	if code, p := plan(map[string]string{"mine.safetensors": ""}); code != 200 || !waiting(p) {
		t.Errorf("taking back what was never given changes nothing: %d", code)
	}
	if code, _ := plan(map[string]string{"nothing.safetensors": ""}); code != http.StatusBadRequest {
		t.Errorf("a name the plan does not know: %d", code)
	}
	if code, p := plan(map[string]string{"mine.safetensors": first}); code != 200 || addressOf(p) != first {
		t.Fatalf("given again: %d", code)
	}
	dir := filepath.Join(s.assetsRoot, "models", "loras")
	_ = os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, "mine.safetensors"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"", second} {
		if code, _ := plan(map[string]string{"mine.safetensors": v}); code != http.StatusBadRequest {
			t.Errorf("a file already on the server (%q): %d", v, code)
		}
	}
}
