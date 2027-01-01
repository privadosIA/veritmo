package installplan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"veritmo/internal/platform/licence"
)

func sum(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

// catalog: a Wan clip set (model, text encoder, VAE) that needs the sd component, a Krea picture set, an H3 set under a licence, and a LoRA with its base.
func testEnv(installed ...string) Env {
	have := map[string]bool{}
	for _, n := range installed {
		have[n] = true
	}
	return Env{
		Entries: []Entry{
			{ID: "wan", Name: "Wan 2.2", SizeBytes: 100, Components: []string{"sd"},
				Files: []CatalogFile{{Name: "video/wan.gguf", Size: 60}, {Name: "video/umt5.gguf", Size: 30}, {Name: "video/wan-vae.safetensors", Size: 10}}},
			{ID: "krea", Name: "Krea 2", SizeBytes: 50, Components: []string{"sd"},
				Files: []CatalogFile{{Name: "krea.gguf", Size: 30}, {Name: "qwen-encoder.gguf", Size: 20}}},
			{ID: "h3", Name: "MiniMax H3", SizeBytes: 200, LicenceID: "minimax-h3-community", RequiresToken: "huggingface", Components: []string{"sd"},
				Files: []CatalogFile{{Name: "video/h3.gguf", Size: 200}}},
			{ID: "style-lora", Name: "Style LoRA", SizeBytes: 5, Requires: []string{"krea"}, Files: []CatalogFile{{Name: "lora/style.safetensors", Size: 5, SHA256: sum("style")}}},
		},
		Installed: func(n string) bool { return have[n] },
		Component: func(id string) ComponentState {
			if id == "sd" {
				return ComponentState{Name: "stable-diffusion.cpp", SizeBytes: 20}
			}
			return ComponentState{Installed: true, Version: "1.0.0"}
		},
		AllowedHosts:     []string{"huggingface.co", "civitai.com"},
		CivitaiDownloads: true,
		Tokens:           map[string]bool{},
	}
}

func names(items []Item) []string {
	var out []string
	for _, i := range items {
		out = append(out, i.Name)
	}
	return out
}

func TestAWanClipOnAnEmptyServerInstallsTheWholeSetAndTheEngine(t *testing.T) {
	p := Resolve([]Need{{File: "wan.gguf", Role: "video_model"}, {File: "umt5.gguf"}, {File: "wan-vae.safetensors"}}, testEnv())
	if got := names(p.Install); !slices.Equal(got, []string{"Wan 2.2", "stable-diffusion.cpp"}) {
		t.Fatalf("install = %v", got)
	}
	if p.DiskBytes != 120 || !p.Fits {
		t.Fatalf("disk = %d fits=%v", p.DiskBytes, p.Fits)
	}
	if len(p.Install[0].Files) != 3 {
		t.Fatalf("the set must come whole: %+v", p.Install[0].Files)
	}
}

func TestAKreaPictureWhereTheTextEncoderIsAlreadyThereInstallsOnlyWhatIsMissing(t *testing.T) {
	env := testEnv("qwen-encoder.gguf")
	env.Component = func(string) ComponentState { return ComponentState{Installed: true, Version: "1"} }
	p := Resolve([]Need{{File: "krea.gguf"}, {File: "qwen-encoder.gguf", Role: "text_encoder"}}, env)
	if len(p.Install) != 1 || len(p.Install[0].Files) != 1 || p.Install[0].Files[0].Name != "krea.gguf" || p.Install[0].Size != 30 {
		t.Fatalf("plan = %+v", p.Install)
	}
}

func TestAnH3ClipWithoutTheAcceptanceNeedsItsLicenceAndToken(t *testing.T) {
	p := Resolve([]Need{{File: "h3.gguf"}}, testEnv())
	if len(p.Licences) != 1 || p.Licences[0].ID != "minimax-h3-community" {
		t.Fatalf("licences = %+v", p.Licences)
	}
	if !slices.Equal(p.Tokens, []string{"huggingface"}) {
		t.Fatalf("tokens = %v", p.Tokens)
	}
	run, skipped := p.Runnable(nil, nil, map[string]bool{"huggingface": true})
	for _, it := range run {
		if it.ID == "h3" {
			t.Fatal("H3 ran without the licence being accepted")
		}
	}
	if len(skipped) != 1 || !strings.Contains(skipped[0].Reason, "licence") {
		t.Fatalf("skipped = %+v", skipped)
	}
	run, _ = p.Runnable([]string{"minimax-h3-community"}, nil, map[string]bool{"huggingface": true})
	found := false
	for _, it := range run {
		found = found || it.ID == "h3"
	}
	if !found {
		t.Fatal("accepted licence and token: H3 should run")
	}
	// the licence is accepted on this machine: the plan no longer asks for it
	env := testEnv()
	env.LicenceAccepted = func(string) bool { return true }
	if p := Resolve([]Need{{File: "h3.gguf"}}, env); len(p.Licences) != 0 {
		t.Fatalf("licences = %+v", p.Licences)
	}
}

func TestALoRAFromTheCatalogBringsItsBase(t *testing.T) {
	p := Resolve([]Need{{File: "style.safetensors", Kind: KindLoRA, SHA256: sum("style")}}, testEnv())
	got := names(p.Install)
	if !slices.Contains(got, "Style LoRA") || !slices.Contains(got, "Krea 2") {
		t.Fatalf("install = %v", got)
	}
	// resolved once even when the base is also asked for directly
	p = Resolve([]Need{{File: "style.safetensors", Kind: KindLoRA}, {File: "krea.gguf"}}, testEnv())
	n := 0
	for _, it := range p.Install {
		if it.ID == "krea" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("krea listed %d times", n)
	}
}

func TestALoRAFromHuggingFaceAndItsBaseModelOutsideTheCatalog(t *testing.T) {
	url := "https://huggingface.co/someone/lora/resolve/main/my-lora.safetensors"
	p := Resolve([]Need{{File: "my-lora.safetensors", Kind: KindLoRA, URL: url, SHA256: sum("x"), Base: "krea.gguf"}}, testEnv())
	var lora *Item
	for i := range p.Install {
		if p.Install[i].Outside {
			lora = &p.Install[i]
		}
	}
	if lora == nil || lora.Host != "huggingface.co" || lora.Unverified {
		t.Fatalf("plan = %+v", p.Install)
	}
	if !slices.Contains(names(p.Install), "Krea 2") {
		t.Fatalf("the base was not resolved: %v", names(p.Install))
	}
	if _, skipped := p.Runnable(nil, nil, nil); len(skipped) == 0 {
		t.Fatal("an address outside the catalog went ahead without the person confirming it")
	}
	run, _ := p.Runnable(nil, []string{url}, nil)
	if !slices.Contains(names(run), "my-lora.safetensors") {
		t.Fatalf("confirmed address did not run: %v", names(run))
	}
}

func TestAPickledFormatIsRefused(t *testing.T) {
	p := Resolve([]Need{{File: "old.ckpt", URL: "https://huggingface.co/a/b/resolve/main/old.ckpt"}, {File: "other.pt"}}, testEnv())
	if len(p.Install) != 0 || len(p.Unresolved) != 2 {
		t.Fatalf("plan = %+v", p)
	}
	for _, u := range p.Unresolved {
		if u.Action != "none" || !strings.Contains(u.Reason, "safetensors") {
			t.Fatalf("unresolved = %+v", u)
		}
	}
}

func TestAHostThatIsNotAllowedIsListedApart(t *testing.T) {
	p := Resolve([]Need{{File: "m.safetensors", URL: "https://evil.example/m.safetensors"}}, testEnv())
	if len(p.Install) != 0 || len(p.Unresolved) != 1 || !strings.Contains(p.Unresolved[0].Reason, "evil.example") || p.Unresolved[0].Action != "drop" {
		t.Fatalf("plan = %+v", p)
	}
	// a subdomain of an allowed host is allowed, a look-alike is not
	if !HostAllowed("cdn.huggingface.co", []string{"huggingface.co"}) || HostAllowed("nothuggingface.co", []string{"huggingface.co"}) {
		t.Fatal("host matching is wrong")
	}
}

func TestAFileWithNoAddressAsksToDropItAndSaysHashesAreAccepted(t *testing.T) {
	p := Resolve([]Need{{File: "mine.safetensors", SHA256: sum("mine")}}, testEnv())
	if len(p.Unresolved) != 1 || p.Unresolved[0].Action != "drop" || !strings.Contains(p.Unresolved[0].Reason, "same content") {
		t.Fatalf("plan = %+v", p)
	}
}

func TestAFileWithoutHashIsMarkedUnverifiedExceptWhereHuggingFacePublishesOne(t *testing.T) {
	p := Resolve([]Need{{File: "a.safetensors", URL: "https://civitai.com/api/download/models/1"}, {File: "b.safetensors", URL: "https://huggingface.co/x/y/resolve/main/b.safetensors"}}, testEnv())
	if !p.Install[0].Unverified || p.Install[1].Unverified || !p.Install[1].HashFromHost {
		t.Fatalf("items = %+v", p.Install)
	}
}

func TestAFileWithTheSameContentUnderAnotherNameIsReused(t *testing.T) {
	env := testEnv()
	env.ByHash = func(sha string) (string, bool) { return "renamed.safetensors", sha == sum("same") }
	p := Resolve([]Need{{File: "wanted.safetensors", SHA256: sum("same")}}, env)
	if len(p.Install) != 0 || !slices.Contains(p.Present, "wanted.safetensors") {
		t.Fatalf("plan = %+v", p)
	}
}

func TestACatalogFileWithAnotherHashIsFlagged(t *testing.T) {
	p := Resolve([]Need{{File: "krea.gguf", SHA256: sum("not the catalog's")}}, func() Env {
		e := testEnv()
		e.Entries[1].Files[0].SHA256 = sum("catalog")
		return e
	}())
	if len(p.Install) == 0 || !p.Install[0].Differs {
		t.Fatalf("plan = %+v", p)
	}
}

func TestAnOlderComponentIsAnUpgrade(t *testing.T) {
	env := testEnv()
	env.Component = func(string) ComponentState { return ComponentState{Installed: true, Version: "2.9.1", SizeBytes: 7} }
	p := Resolve([]Need{{File: "sd", Kind: KindComponent, Version: "2.10.0"}}, env)
	if len(p.Install) != 1 || p.Install[0].Action != ActionUpgrade {
		t.Fatalf("plan = %+v", p)
	}
	if p := Resolve([]Need{{File: "sd", Kind: KindComponent, Version: "2.9.0"}}, env); len(p.Install) != 0 {
		t.Fatalf("a newer component was upgraded: %+v", p)
	}
}

func TestTheDiskVerdictAndTheCapabilityVerdictAreInThePlan(t *testing.T) {
	env := testEnv()
	env.FreeBytes = 50
	env.Verdict = func([]Need) string { return "tight" }
	p := Resolve([]Need{{File: "wan.gguf"}}, env)
	if p.Fits || p.Verdict != "tight" {
		t.Fatalf("fits=%v verdict=%q", p.Fits, p.Verdict)
	}
}

// ---- Fetch ------------------------------------------------------------------------------------------------------------------------------------------

func serve(t *testing.T, body string) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
	t.Cleanup(s.Close)
	return s
}

func TestFetchInstallsAFileWhoseHashMatches(t *testing.T) {
	s := serve(t, "weights")
	dst := filepath.Join(t.TempDir(), "m", "a.safetensors")
	err := Fetch(context.Background(), nil, File{Name: "a.safetensors", URL: s.URL + "/a.safetensors", SHA256: sum("weights")}, true, []string{"127.0.0.1"}, dst, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "weights" {
		t.Fatalf("file = %q", b)
	}
}

func TestFetchDeletesAFileWithAWrongHash(t *testing.T) {
	s := serve(t, "weights")
	dst := filepath.Join(t.TempDir(), "a.safetensors")
	err := Fetch(context.Background(), nil, File{Name: "a.safetensors", URL: s.URL, SHA256: sum("other")}, true, []string{"127.0.0.1"}, dst, "", 0)
	if !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("err = %v", err)
	}
	for _, p := range []string{dst, dst + ".part"} {
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("%s was left", p)
		}
	}
}

func TestFetchRefusesAHostThatIsNotAllowedAndAPickle(t *testing.T) {
	s := serve(t, "x")
	dir := t.TempDir()
	if err := Fetch(context.Background(), nil, File{Name: "a.safetensors", URL: s.URL}, true, []string{"huggingface.co"}, filepath.Join(dir, "a"), "", 0); err == nil {
		t.Fatal("a host that is not allowed was fetched")
	}
	if err := Fetch(context.Background(), nil, File{Name: "a.ckpt", URL: s.URL}, false, nil, filepath.Join(dir, "b"), "", 0); err == nil {
		t.Fatal("a pickle was fetched")
	}
}

func TestFetchRefusesARedirectToAnotherHostAndABodyOverTheBound(t *testing.T) {
	other := serve(t, "x")
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, strings.Replace(other.URL, "127.0.0.1", "localhost", 1), http.StatusFound)
	}))
	defer redirect.Close()
	dir := t.TempDir()
	if err := Fetch(context.Background(), nil, File{Name: "a.safetensors", URL: redirect.URL}, true, []string{"127.0.0.1"}, filepath.Join(dir, "a"), "", 0); err == nil {
		t.Fatal("a redirect to a host that is not allowed was followed")
	}
	big := serve(t, strings.Repeat("a", 100))
	if err := Fetch(context.Background(), nil, File{Name: "a.safetensors", URL: big.URL}, true, []string{"127.0.0.1"}, filepath.Join(dir, "b"), "", 10); err == nil {
		t.Fatal("a body over the bound was kept")
	}
}

func TestHostHashReadsTheLinkedEtag(t *testing.T) {
	want := sum("lfs")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Linked-Etag", `"`+want+`"`)
	}))
	defer s.Close()
	if got := HostHash(context.Background(), http.DefaultClient, s.URL, ""); got != want {
		t.Fatalf("hash = %q", got)
	}
}

// From an empty server to one that has everything: the plan is made, every file of it is fetched and checked, and the plan of the same file is then empty.
func TestEndToEnd_AFakeCatalogIsInstalledAndThePlanBecomesEmpty(t *testing.T) {
	files := map[string]string{"/a.gguf": "model weights", "/b.safetensors": "vae weights"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(files[r.URL.Path])) }))
	defer srv.Close()
	dir := t.TempDir()
	env := Env{
		Entries: []Entry{{ID: "tiny", Name: "Tiny", Files: []CatalogFile{
			{Name: "tiny/a.gguf", URL: srv.URL + "/a.gguf", SHA256: sum("model weights"), Size: 13},
			{Name: "tiny/b.safetensors", URL: srv.URL + "/b.safetensors", SHA256: sum("vae weights"), Size: 11}}}},
		Installed: func(n string) bool { _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(n))); return err == nil },
		Tokens:    map[string]bool{},
	}
	needs := []Need{{File: "a.gguf", SHA256: sum("model weights")}}
	p := Resolve(needs, env)
	if len(p.Install) != 1 || len(p.Install[0].Files) != 2 {
		t.Fatalf("plan = %+v", p)
	}
	run, skipped := p.Runnable(nil, nil, nil)
	if len(skipped) != 0 || len(run) != 1 {
		t.Fatalf("run = %+v skipped = %+v", run, skipped)
	}
	for _, f := range run[0].Files {
		if err := Fetch(context.Background(), nil, f, false, nil, filepath.Join(dir, filepath.FromSlash(f.Name)), "", 0); err != nil {
			t.Fatal(err)
		}
	}
	if p := Resolve(needs, env); len(p.Install) != 0 || len(p.Present) != 1 {
		t.Fatalf("after the install: %+v", p)
	}
}

// Every licence of a plan has its terms: the ones the environment knows, or at least the id as the name, so a client never has to look for them elsewhere.
func TestEveryLicenceOfThePlanCarriesItsTerms(t *testing.T) {
	p := Resolve([]Need{{File: "h3.gguf"}}, testEnv())
	if len(p.Licences) != 1 || p.Licences[0].Terms.ID != "minimax-h3-community" || p.Licences[0].Terms.Name == "" {
		t.Fatalf("without terms from the environment: %+v", p.Licences)
	}
	env := testEnv()
	env.LicenceTerms = func(id string) (licence.Terms, bool) {
		return licence.Terms{ID: id, Name: "MiniMax H3 Community License", Territory: "worldwide but the EU", Commercial: licence.Conditions}, true
	}
	p = Resolve([]Need{{File: "h3.gguf"}}, env)
	if tm := p.Licences[0].Terms; tm.Name != "MiniMax H3 Community License" || tm.Territory == "" {
		t.Fatalf("with terms: %+v", p.Licences[0])
	}
}

// A file outside the catalog takes the licence check of a catalog entry: a permissive licence is shown, any other (or an unreadable one) is asked for, and a
// gated model needs the key of the account that agreed to its terms.
func TestResolve_OutsideLicences(t *testing.T) {
	lic := map[string]OutsideLicence{
		"https://huggingface.co/a/open/resolve/main/open.safetensors":     {ID: "hf:a/open", Terms: licence.Terms{ID: "hf:a/open", Name: "Apache License 2.0", Commercial: licence.Yes}},
		"https://huggingface.co/b/closed/resolve/main/closed.safetensors": {ID: "hf:b/closed", Accept: true, Gated: true, Terms: licence.Terms{ID: "hf:b/closed", Name: "Some Licence", URL: "https://x", Commercial: licence.Conditions}},
	}
	env := Env{AllowedHosts: []string{"huggingface.co"}, OutsideLicence: func(u string) (OutsideLicence, bool) { l, ok := lic[u]; return l, ok }}
	p := Resolve([]Need{
		{File: "open.safetensors", Role: "vae", URL: "https://huggingface.co/a/open/resolve/main/open.safetensors"},
		{File: "closed.safetensors", Role: "lora", URL: "https://huggingface.co/b/closed/resolve/main/closed.safetensors"},
	}, env)
	byName := map[string]Item{}
	for _, it := range p.Install {
		byName[it.Name] = it
	}
	open, closed := byName["open.safetensors"], byName["closed.safetensors"]
	if open.Licence != "" || open.LicenceName != "Apache License 2.0" || open.Role != "vae" {
		t.Errorf("a permissive licence is shown, not asked for: %+v", open)
	}
	if closed.Licence != "hf:b/closed" || closed.LicenceName != "Some Licence" || closed.Token != "huggingface" || closed.Role != "lora" {
		t.Errorf("a restrictive one is asked for and a gated model needs the key: %+v", closed)
	}
	if len(p.Licences) != 1 || p.Licences[0].ID != "hf:b/closed" || p.Licences[0].Terms.Name != "Some Licence" || p.Licences[0].Terms.URL != "https://x" {
		t.Errorf("the licence the person has to accept: %+v", p.Licences)
	}
	confirmed := []string{open.Files[0].URL, closed.Files[0].URL}
	run, skipped := p.Runnable(nil, confirmed, map[string]bool{"huggingface": true})
	if len(run) != 1 || run[0].Name != "open.safetensors" || len(skipped) != 1 || !strings.Contains(skipped[0].Reason, "has not been accepted") {
		t.Errorf("without the acceptance only the permissive one goes: run %+v skipped %+v", run, skipped)
	}
	if run, _ := p.Runnable([]string{"hf:b/closed"}, confirmed, map[string]bool{"huggingface": true}); len(run) != 2 {
		t.Errorf("accepted, both go: %+v", run)
	}
	// already accepted on this server: nothing is asked again
	env.LicenceAccepted = func(id string) bool { return id == "hf:b/closed" }
	if p2 := Resolve([]Need{{File: "closed.safetensors", URL: "https://huggingface.co/b/closed/resolve/main/closed.safetensors"}}, env); p2.Install[0].Licence != "" || len(p2.Licences) != 0 {
		t.Errorf("an accepted licence is not asked again: %+v", p2)
	}
}

// An address of Civitai that a file recorded is not proposed where the edition does not download from it, even when the host is on the list.
func TestACivitaiAddressIsNotProposedWithoutCivitai(t *testing.T) {
	env := Env{AllowedHosts: []string{"civitai.com"}, Installed: func(string) bool { return false }}
	p := Resolve([]Need{{File: "x.safetensors", URL: "https://civitai.com/api/download/models/1"}}, env)
	if len(p.Install) != 0 || len(p.Unresolved) != 1 || !strings.Contains(p.Unresolved[0].Reason, "does not download from Civitai") {
		t.Errorf("install %+v, unresolved %+v", p.Install, p.Unresolved)
	}
}
