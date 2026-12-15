package setup

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func embedded(t *testing.T, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	s, _ := newTestServer(t, &fakeEnv{})
	w := httptest.NewRecorder()
	s.Embedded().ServeHTTP(w, httptest.NewRequest(method, target, nil))
	return w
}

func TestEmbeddedServesThePageAndItsFilesUnderSetup(t *testing.T) {
	for _, c := range []struct{ path, want string }{
		{"/setup/", `href="setup.css"`},
		{"/setup/", `src="setup.js"`},
		{"/setup/setup.js", "function api("},
		{"/setup/setup.css", "@font-face"},
	} {
		w := embedded(t, "GET", c.path)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), c.want) {
			t.Errorf("%s: %d, lacks %q", c.path, w.Code, c.want)
		}
	}
	// the fonts the stylesheet names are served under the same folder
	if w := embedded(t, "GET", "/setup/fonts/geist-latin-wght-normal.woff2"); w.Code != http.StatusOK || w.Body.Len() == 0 {
		t.Errorf("the font: %d", w.Code)
	}
}

func TestEmbeddedSetupWithoutTheSlashGoesToTheSlash(t *testing.T) {
	w := embedded(t, "GET", "/setup?t=abc&lang=es")
	if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/setup/?t=abc&lang=es" {
		t.Errorf("%d to %q", w.Code, w.Header().Get("Location"))
	}
}

func TestEmbeddedHasNoGuardOfItsOwn(t *testing.T) {
	// the access rules are the server's: asked with no token, no cookie and a Host that is not the loopback address, the API answers
	s, _ := newTestServer(t, &fakeEnv{})
	s.addr = "127.0.0.1:1"
	r := httptest.NewRequest("GET", "/setup/api/machine", nil)
	r.Host = "veritmo.example.org:4666"
	w := httptest.NewRecorder()
	s.Embedded().ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"report"`) {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
	// and the standalone handler, with the same request, still refuses it
	w = httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("the standalone handler answered %d", w.Code)
	}
}

func TestEmbeddedANameThatIsNotThereIs404NotThePage(t *testing.T) {
	for _, p := range []string{"/setup/api/nothing", "/setup/nothing.js"} {
		if w := embedded(t, "GET", p); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
}

func TestThePageCarriesItsTokenInAHeaderAndAsksForItsFilesRelatively(t *testing.T) {
	js := embedded(t, "GET", "/setup/setup.js").Body.String()
	for _, want := range []string{"X-Setup-Token", "withToken(", "sessionStorage"} {
		if !strings.Contains(js, want) {
			t.Errorf("setup.js lacks %q", want)
		}
	}
	for _, bad := range []string{`href="/setup.css"`, `src="/setup.js"`} {
		if strings.Contains(embedded(t, "GET", "/setup/").Body.String(), bad) {
			t.Errorf("the page asks for its files with an absolute address: %s", bad)
		}
	}
	if strings.Contains(embedded(t, "GET", "/setup/setup.css").Body.String(), "url('/fonts/") {
		t.Error("the stylesheet asks for the fonts with an absolute address")
	}
}

func TestEmbeddedWillNotRemoveTheInstallThatServesIt(t *testing.T) {
	s, _, dir := manageServer(t, twoFiles, twoItems)
	h := s.Embedded()
	post := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/setup/api/remove", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	// asking what would go is fine: the person can look
	if w := post(`{"dry_run":true}`); w.Code != http.StatusOK {
		t.Fatalf("the plan: %d %s", w.Code, w.Body)
	}
	// removing is not: it would stop the server that is answering
	w := post(`{}`)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"served-here"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if !exists(dir, "bin/sd") || !exists(dir, RecordFile) {
		t.Error("something was removed")
	}
	// the same page served on its own (veritmo setup) still removes
	s2, h2, dir2 := manageServer(t, twoFiles, twoItems)
	if w := call(h2, s2, "POST", "/setup/api/remove", removeRequest{}); w.Code != http.StatusOK || exists(dir2, "bin/sd") {
		t.Errorf("the standalone page: %d %s", w.Code, w.Body)
	}
}

func TestThePageKnowsWhatToSayWhenItIsServedHere(t *testing.T) {
	js := embedded(t, "GET", "/setup/setup.js").Body.String()
	if strings.Count(js, "removeServedHere:") != 2 || !strings.Contains(js, "e.code === 'served-here'") {
		t.Error("the page lacks its message for a removal refused because it is served by the install it would remove, in both languages")
	}
}

// A removal that stops the server that serves the page is handed to the helper of the dashboard's uninstall: the plan says so before the person confirms, and
// confirming answers 202 with where the result will be, leaving the install as it was (the helper removes it once the server is gone).
func TestEmbeddedHandsTheRemovalThatStopsItsServerToTheHelper(t *testing.T) {
	s, _, dir := manageServer(t, twoFiles, twoItems)
	var job UninstallJob
	calls := 0
	s.d.HandOff = func(j UninstallJob) (string, error) { calls++; job = j; return "/somewhere/last-uninstall.json", nil }
	h := s.Embedded()
	post := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/setup/api/remove", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	var plan struct {
		HandOff *struct {
			ResultPath string `json:"result_path"`
		} `json:"hand_off"`
	}
	w := post(`{"dry_run":true}`)
	decode(t, w, &plan)
	if w.Code != http.StatusOK || plan.HandOff == nil || plan.HandOff.ResultPath != ResultPath {
		t.Fatalf("the plan tells where the helper will answer: %d %s", w.Code, w.Body)
	}
	if calls != 0 {
		t.Fatal("asking what would go starts nothing")
	}
	var out struct {
		State      string `json:"state"`
		ResultFile string `json:"result_file"`
		ResultPath string `json:"result_path"`
	}
	w = post(`{"with_data":true}`)
	decode(t, w, &out)
	if w.Code != http.StatusAccepted || out.State != "scheduled" || out.ResultPath != ResultPath || out.ResultFile == "" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if calls != 1 || job.Request.Mode != ModeAll || !job.Request.WithData || cleanDir(job.Dir) != cleanDir(dir) {
		t.Errorf("the helper gets the removal to do: %d %+v", calls, job)
	}
	if !exists(dir, "bin/sd") || !exists(dir, RecordFile) {
		t.Error("the server is still running: the helper removes, not this request")
	}
}

// Taking out only the models does not stop the server, so it is done at once from the page.
func TestEmbeddedRemovesOnlyModelsWithoutStoppingAnything(t *testing.T) {
	s, _, dir := manageServer(t, twoFiles, twoItems)
	s.d.HandOff = func(UninstallJob) (string, error) {
		t.Fatal("removing a model does not stop the server")
		return "", nil
	}
	h := s.Embedded()
	r := httptest.NewRequest("POST", "/setup/api/remove", strings.NewReader(`{"keys":["model/sd-1-5/"]}`))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || exists(dir, "models/sd15.safetensors") || !exists(dir, "bin/sd") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
