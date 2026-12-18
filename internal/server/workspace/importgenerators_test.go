package workspace

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	recipefile "veritmo/internal/project/recipe"
)

func pictureWith(t *testing.T, texts map[string]string) []byte {
	t.Helper()
	out, err := recipefile.InsertPNG(blankPNG(t, nil), texts)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func answerOf(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

// A picture of A1111 that names a checkpoint by its hash opens as a scene, and the model is found among the installed files whatever the file is called.
func TestImportFile_APictureOfA1111FindsItsModelByHash(t *testing.T) {
	s := newTestServer(t)
	s.assetsRoot = t.TempDir()
	weights := "weights of a checkpoint that was renamed"
	sum := sha256.Sum256([]byte(weights))
	full := hex.EncodeToString(sum[:])
	dir := filepath.Join(s.assetsRoot, "models", "image")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "my-favourite.safetensors"), []byte(weights), 0o644); err != nil {
		t.Fatal(err)
	}
	params := "a lighthouse at dusk\nNegative prompt: blurry\nSteps: 20, Sampler: Euler a, CFG scale: 7, Seed: 99, Size: 512x768, Model hash: " + full[:10] + ", Model: realvisxl_v5"
	out := postFile(t, s, pictureWith(t, map[string]string{"parameters": params}), "image/png")
	if out.Code != http.StatusOK {
		t.Fatalf("status %d: %s", out.Code, out.Body)
	}
	got := answerOf(t, out.Body.Bytes())
	if got["source"] != "a1111" {
		t.Fatalf("source: %v", got["source"])
	}
	again, _ := got["again"].(string)
	if !strings.Contains(again, "a lighthouse at dusk") || !strings.Contains(again, "my-favourite.safetensors") {
		t.Errorf("the scene points to the installed file:\n%s", again)
	}
	models, _ := got["models"].([]any)
	if len(models) != 1 {
		t.Fatalf("models: %v", got["models"])
	}
	m := models[0].(map[string]any)
	if m["state"] != "present" || m["matched_by"] != "autov2" || m["installed_as"] != "my-favourite.safetensors" {
		t.Errorf("the model is found by its hash: %v", m)
	}
}

// A model that is not installed is listed with its name and its hashes; the public edition fetches nothing and the answer carries no download of it.
func TestImportFile_ANotInstalledModelIsListedWithItsHashes(t *testing.T) {
	s := newTestServer(t)
	params := "a cat\nSteps: 20, Sampler: Euler, CFG scale: 7, Seed: 1, Size: 512x512, Model hash: 0123456789, Model: somemodel, Civitai resources: [{\"type\":\"checkpoint\",\"modelVersionId\":4242,\"modelName\":\"Some model\"}]"
	out := postFile(t, s, pictureWith(t, map[string]string{"parameters": params}), "image/png")
	if out.Code != http.StatusOK {
		t.Fatalf("status %d: %s", out.Code, out.Body)
	}
	body := out.Body.String()
	got := answerOf(t, out.Body.Bytes())
	models, _ := got["models"].([]any)
	if len(models) == 0 {
		t.Fatalf("no models: %s", body)
	}
	m := models[0].(map[string]any)
	if m["state"] == "present" || m["autov2"] != "0123456789" {
		t.Errorf("the model is missing and carries its hash: %v", m)
	}
	if strings.Contains(body, "civitai.com/api/download") && !civitaiDownloads() {
		t.Errorf("the public edition offers a Civitai download: %s", body)
	}
}

// The pictures of SwarmUI (JSON in `parameters`) and InvokeAI (its own chunks) open as scenes, and a picture of another program with a `parameters` text that
// is no generator's is still refused.
func TestImportFile_PicturesOfSwarmUIAndInvokeAI(t *testing.T) {
	s := newTestServer(t)
	swarm := `{"sui_image_params": {"prompt": "a harbour at dawn", "model": "sdxl_base.safetensors", "seed": 123, "steps": 25, "cfgscale": 7.5, "width": 1024, "height": 768}}`
	out := postFile(t, s, pictureWith(t, map[string]string{"parameters": swarm}), "image/png")
	if out.Code != http.StatusOK {
		t.Fatalf("SwarmUI: %d %s", out.Code, out.Body)
	}
	if got := answerOf(t, out.Body.Bytes()); got["source"] != "swarmui" || !strings.Contains(got["again"].(string), "a harbour at dawn") {
		t.Errorf("SwarmUI: %v", got["source"])
	}
	invoke := `{"generation_mode": "sdxl_txt2img", "positive_prompt": "a lighthouse", "width": 1024, "height": 1024, "seed": 42, "steps": 30, "cfg_scale": 6.5, "scheduler": "dpmpp_2m",
	  "model": {"key": "k1", "hash": "blake3:abcd", "name": "Juggernaut XL", "base": "sdxl", "type": "main"}}`
	out = postFile(t, s, pictureWith(t, map[string]string{"invokeai_metadata": invoke}), "image/png")
	if out.Code != http.StatusOK {
		t.Fatalf("InvokeAI: %d %s", out.Code, out.Body)
	}
	if got := answerOf(t, out.Body.Bytes()); got["source"] != "invokeai" || !strings.Contains(got["again"].(string), "a lighthouse") {
		t.Errorf("InvokeAI: %v", got["source"])
	}
	out = postFile(t, s, pictureWith(t, map[string]string{"parameters": "just a caption"}), "image/png")
	if out.Code == http.StatusOK {
		t.Errorf("a caption is no recipe: %s", out.Body)
	}
}

// The report of an opened file has an entry for each part left out, and the file to send holds counts of names the programs define and nothing the person wrote.
func TestImportFile_TheReportHasEntriesAndTheRedactedFileHoldsNoPromptNamePath(t *testing.T) {
	s := newTestServer(t)
	params := "a portrait of Zebulon Quux in /home/zebulon/secret-dir <lora:zebulonstyle:0.7>\nNegative prompt: blurry\n" +
		"Steps: 30, Sampler: DPM++ 2M, CFG scale: 6, Seed: 7, Size: 832x1216, Model hash: abcdef1234, Model: zebulon_private_model, " +
		"ADetailer model: face_yolov8n.pt, ADetailer prompt: \"zebulon smiling\", Hires upscale: 2, Hires upscaler: 4x-UltraSharp, My odd setting: 12"
	pic := pictureWith(t, map[string]string{"parameters": params})
	out := postFile(t, s, pic, "image/png")
	if out.Code != http.StatusOK {
		t.Fatalf("status %d: %s", out.Code, out.Body)
	}
	got := answerOf(t, out.Body.Bytes())
	entries, _ := got["entries"].([]any)
	kinds := map[string]bool{}
	for _, e := range entries {
		kinds[e.(map[string]any)["kind"].(string)] = true
	}
	if !kinds["untranslated"] || !kinds["approximated"] {
		t.Errorf("entries: %v", entries)
	}

	req := newImportRequest(pic, "/api/import/file?report=export")
	rec := serve(s, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Disposition"), "untranslated.json") {
		t.Fatalf("export: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	body := rec.Body.String()
	for _, secret := range []string{"Zebulon", "zebulon", "secret-dir", "/home", "abcdef1234", "4x-UltraSharp", "face_yolov8n", "portrait"} {
		if strings.Contains(body, secret) {
			t.Errorf("the file to send holds %q:\n%s", secret, body)
		}
	}
	var file map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &file); err != nil {
		t.Fatal(err)
	}
	if file["source"] != "a1111" || !strings.Contains(body, `"ADetailer"`) || !strings.Contains(body, `"My odd setting"`) {
		t.Errorf("the file lists the extensions and settings that were left out:\n%s", body)
	}

	// a picture with nothing left out has nothing to save
	plain := pictureWith(t, map[string]string{"parameters": "a cat\nSteps: 20, Sampler: Euler, CFG scale: 7, Seed: 1, Size: 512x512"})
	if rec := serve(s, newImportRequest(plain, "/api/import/file?report=export")); rec.Code != http.StatusNotFound {
		t.Errorf("nothing left out: %d %s", rec.Code, rec.Body)
	}
}

func newImportRequest(body []byte, url string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	req.Header.Set("Content-Type", "image/png")
	return req
}

func serve(s *testServer, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}
