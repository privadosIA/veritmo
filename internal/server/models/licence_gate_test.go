package models

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"veritmo/internal/platform/settings"
	"veritmo/internal/server/api"
)

const h3LoRA = "video-minimax-h3-anime2realism-lora"

func isolateSettings(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
}

func TestLicenceGate_TheLoRAOfH3IsUnderAnAcceptanceAndTheCatalogSaysSo(t *testing.T) {
	e := catalogEntryByID(t, h3LoRA)
	if e.LicenceID != "minimax-h3-community" || e.Licence == nil || e.Licence.ID != "minimax-h3-community" || e.Licence.URL == "" {
		t.Fatalf("licence = %+v (id %q)", e.Licence, e.LicenceID)
	}
}

func TestLicenceGate_AnEntryUnderAnAcceptanceIsRefusedWithoutItAndNothingIsRecorded(t *testing.T) {
	isolateSettings(t)
	s := newDLServer(t)
	for _, body := range []string{`{"id":"` + h3LoRA + `"}`, `{"id":"` + h3LoRA + `","accept_licence":"another-licence"}`} {
		rec := call(s.Handler(), "POST", "/api/downloads", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var e api.APIError
		if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		if e.Error.Code != api.CodeInvalid || e.Error.Reason != ReasonLicenceAcceptanceRequired || !strings.Contains(e.Error.Message, "never accepts a licence for anyone") {
			t.Errorf("error = %+v", e.Error)
		}
	}
	if settings.LicenceAccepted("minimax-h3-community") {
		t.Error("a refused request must not record an acceptance")
	}
}

func TestLicenceGate_TheAcceptanceInTheRequestIsRecordedWithItsClient(t *testing.T) {
	isolateSettings(t)
	s := newDLServer(t)
	derr := s.mHandler.licenceGate(downloadRequest{ID: h3LoRA, AcceptLicence: " minimax-h3-community ", Client: "model-studio"})
	if derr != nil {
		t.Fatalf("refused: %+v", derr)
	}
	if !settings.LicenceAccepted("minimax-h3-community") || settings.Load().LicenceAcceptances["minimax-h3-community"].Client != "model-studio" {
		t.Error("the acceptance is recorded with the client's label")
	}
}

func TestLicenceGate_EntriesWithoutAnAcceptanceAreNotAskedForOne(t *testing.T) {
	isolateSettings(t)
	s := newDLServer(t)
	if derr := s.mHandler.licenceGate(downloadRequest{ID: "sdxl-base-1-0"}); derr != nil {
		t.Errorf("an entry with only informative terms downloads as before: %+v", derr)
	}
	if derr := s.mHandler.licenceGate(downloadRequest{URL: "https://example.com/x.safetensors"}); derr != nil {
		t.Errorf("a plain URL has no licence to accept: %+v", derr)
	}
}

// The model of H3 is under the licence of its maker, which excludes four territories and wants whoever passes the model on to bind the person to its terms
// and its acceptable-use policy: both bundles and the LoRA are under one acceptance that carries all three parts and records the version of the text.
func TestLicenceGate_H3AsksForTheWholeLicenceAndRecordsItsVersion(t *testing.T) {
	isolateSettings(t)
	s := newDLServer(t)
	for _, id := range []string{"video-minimax-h3-ref2va-q4", "video-minimax-h3-fl2va-q4", h3LoRA} {
		e := catalogEntryByID(t, id)
		if e.LicenceID != "minimax-h3-community" || e.Licence == nil || e.Licence.Version != "2026-08-02" ||
			!strings.Contains(e.Licence.Territory, "European Union") || !strings.Contains(e.Licence.Territory, "United Kingdom") ||
			!strings.Contains(e.Licence.Territory, "Korea") || !strings.Contains(e.Licence.Territory, "United States") ||
			e.Licence.Policy == "" || e.Licence.PolicyURL == "" || e.Licence.Request == "" {
			t.Errorf("%s: its terms carry the territory, the policy and how to ask for a licence: %+v", id, e.Licence)
		}
		rec := call(s.Handler(), "POST", "/api/downloads", `{"id":"`+id+`"}`)
		var out api.APIError
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusBadRequest || out.Error.Reason != ReasonLicenceAcceptanceRequired {
			t.Fatalf("%s without the acceptance: %d %s", id, rec.Code, rec.Body)
		}
		for _, part := range []string{"Licensed only for the Applicable Territory", "Acceptable Use Policy", "can ask MiniMax for a licence"} {
			if !strings.Contains(out.Error.Message, part) {
				t.Errorf("%s: the refusal says all three parts of what is accepted: missing %q in %q", id, part, out.Error.Message)
			}
		}
	}
	if derr := s.mHandler.licenceGate(downloadRequest{ID: "video-minimax-h3-fl2va-q4", AcceptLicence: "minimax-h3-community", Client: "dash"}); derr != nil {
		t.Fatalf("refused: %+v", derr)
	}
	if got := settings.Load().LicenceAcceptances["minimax-h3-community"]; got.Version != "2026-08-02" || got.Client != "dash" {
		t.Errorf("the acceptance names the version of the licence and the client: %+v", got)
	}
}

func TestLicenceGate_TheCatalogListsWhetherTheLicenceWasAccepted(t *testing.T) {
	isolateSettings(t)
	s := newDLServer(t)
	accepted := func() *bool {
		rec := call(s.Handler(), "GET", "/api/assets/catalog", "")
		var out struct {
			Entries []catalogEntry `json:"entries"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		for _, e := range out.Entries {
			if e.ID == h3LoRA && e.Licence != nil {
				return e.Licence.Accepted
			}
		}
		t.Fatal("the entry is not listed")
		return nil
	}
	if a := accepted(); a == nil || *a {
		t.Fatalf("not accepted yet: %v", a)
	}
	if err := settings.AcceptLicence("minimax-h3-community", "t"); err != nil {
		t.Fatal(err)
	}
	if a := accepted(); a == nil || !*a {
		t.Fatalf("accepted: %v", a)
	}
}

func TestLicenceGate_IdeogramIsAnEditingEngineUnderItsAcceptanceAndOutOfTheStyles(t *testing.T) {
	isolateSettings(t)
	e := catalogEntryByID(t, "image-edit-ideogram-4-6-q4")
	if e.LicenceID != "ideogram-non-commercial" || e.Licence == nil || e.Licence.ID != e.LicenceID || e.Commercial != "conditions" {
		t.Fatalf("licence: %+v", e.Licence)
	}
	if e.Family != "ideogram4" || !e.Edit || len(e.Styles) != 0 || e.Adult {
		t.Errorf("an editing engine of its own family, in no style and never adult: family %q edit %v styles %v adult %v", e.Family, e.Edit, e.Styles, e.Adult)
	}
	roles := map[string]bool{}
	for _, f := range e.Files {
		roles[f.Role] = true
	}
	if !roles["model"] || !roles["llm"] || !roles["vae"] || roles["llm_vision"] || roles["clip_l"] {
		t.Errorf("model, llm and vae only: %v", roles)
	}
	s := newDLServer(t)
	rec := call(s.Handler(), "POST", "/api/downloads", `{"id":"image-edit-ideogram-4-6-q4"}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), ReasonLicenceAcceptanceRequired) {
		t.Fatalf("refused without the acceptance: %d %s", rec.Code, rec.Body)
	}
}

func TestLicenceAccept_RecordsTheAcceptanceWithoutInstallingAndKeepsTheFirstOne(t *testing.T) {
	isolateSettings(t)
	s := newDLServer(t)
	rec := call(s.Handler(), "POST", "/api/licences/minimax-h3-community/accept", `{"accept_licence":"minimax-h3-community","client":"dashboard"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if !settings.LicenceAccepted("minimax-h3-community") || settings.Load().LicenceAcceptances["minimax-h3-community"].Client != "dashboard" {
		t.Error("the acceptance is recorded with its client")
	}
	if !strings.Contains(rec.Body.String(), `"accepted":true`) || strings.Contains(rec.Body.String(), "download") {
		t.Errorf("body = %s", rec.Body)
	}
	if rec := call(s.Handler(), "POST", "/api/licences/minimax-h3-community/accept", `{"accept_licence":"minimax-h3-community","client":"other"}`); rec.Code != http.StatusOK {
		t.Fatalf("repeated: status %d", rec.Code)
	}
	if settings.Load().LicenceAcceptances["minimax-h3-community"].Client != "dashboard" {
		t.Error("a second acceptance keeps the first record")
	}
}

func TestLicenceAccept_NeedsTheLicenceIDInTheBodyAndKnowsOnlyTheCatalogLicences(t *testing.T) {
	isolateSettings(t)
	s := newDLServer(t)
	for _, body := range []string{`{}`, `{"accept_licence":"another-licence"}`, `{"accept_licence":true}`} {
		rec := call(s.Handler(), "POST", "/api/licences/minimax-h3-community/accept", body)
		want := http.StatusBadRequest
		if rec.Code != want {
			t.Errorf("%s: status %d: %s", body, rec.Code, rec.Body)
		}
	}
	rec := call(s.Handler(), "POST", "/api/licences/minimax-h3-community/accept", `{}`)
	var e api.APIError
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil || e.Error.Reason != ReasonLicenceAcceptanceRequired {
		t.Errorf("error = %+v (%v)", e.Error, err)
	}
	if settings.LicenceAccepted("minimax-h3-community") {
		t.Error("a refused request records nothing")
	}
	if rec := call(s.Handler(), "POST", "/api/licences/not-a-licence/accept", `{"accept_licence":"not-a-licence"}`); rec.Code != http.StatusNotFound {
		t.Errorf("an unknown licence: status %d", rec.Code)
	}
	if settings.LicenceAccepted("not-a-licence") {
		t.Error("an id the catalog does not ask for is never recorded")
	}
}

// The three music engines of audio.cpp are never preselected: ACE Music V1 Flash (a community licence with a revenue threshold and a rule against offering it
// as a music service), YuE2 (non-commercial) and Stable Audio 3 (the Stability AI Community License) each need the person's explicit acceptance, which carries
// the version of the text; the server never gives it.
func TestLicenceGate_TheMusicEnginesOfAudioCppAskForAnAcceptanceEach(t *testing.T) {
	isolateSettings(t)
	s := newDLServer(t)
	want := map[string]struct{ licence, commercial string }{
		"music-ace-music-flash-q8":         {"ace-music-v1-flash-community", "conditions"},
		"music-ace-music-flash-q4":         {"ace-music-v1-flash-community", "conditions"},
		"music-yue2-3b-q8":                 {"yue2-cc-by-nc", "no"},
		"music-stable-audio-3-small-music": {"stability-community", "conditions"},
		"music-stable-audio-3-small-sfx":   {"stability-community", "conditions"},
		"music-stable-audio-3-medium":      {"stability-community", "conditions"},
	}
	for id, w := range want {
		e := catalogEntryByID(t, id)
		if e.LicenceID != w.licence || e.Commercial != w.commercial || e.Licence == nil || e.Licence.ID != w.licence || e.Licence.URL == "" || e.Licence.Summary == "" {
			t.Errorf("%s: licence %q commercial %q terms %+v", id, e.LicenceID, e.Commercial, e.Licence)
			continue
		}
		rec := call(s.Handler(), "POST", "/api/downloads", `{"id":"`+id+`"}`)
		var out api.APIError
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusBadRequest || out.Error.Reason != ReasonLicenceAcceptanceRequired {
			t.Errorf("%s without the acceptance: %d %s", id, rec.Code, rec.Body)
		}
		if settings.LicenceAccepted(w.licence) {
			t.Errorf("%s: a refused request must not record an acceptance", id)
		}
	}
	ace := catalogEntryByID(t, "music-ace-music-flash-q8")
	if ace.Licence.Version != "2026-12-08" || !strings.Contains(ace.Licence.Summary, "500,000") || !strings.Contains(ace.Licence.Summary, "music generation service") || ace.Licence.Policy == "" {
		t.Errorf("ACE Music's terms carry the threshold, the service rule and the policy: %+v", ace.Licence)
	}
	yue := catalogEntryByID(t, "music-yue2-3b-q8")
	if !strings.Contains(yue.CommercialNote, "CC BY-NC 4.0") {
		t.Errorf("YuE2 is marked non-commercial: %+v", yue)
	}
	if derr := s.mHandler.licenceGate(downloadRequest{ID: "music-ace-music-flash-q8", AcceptLicence: "ace-music-v1-flash-community", Client: "model-studio"}); derr != nil {
		t.Fatalf("refused with the acceptance: %+v", derr)
	}
	if !settings.LicenceAccepted("ace-music-v1-flash-community") || settings.LicenceAccepted("yue2-cc-by-nc") {
		t.Error("only the licence that was sent is recorded")
	}
}
