package workspace

// importplan.go: the install plan of a file that was opened for its recipe (change embed-generation-recipe, design D3b). POST /api/import/file answers with
// the plan of what is missing, with its dependencies, and POST /api/import/install carries out the part of it the person accepted: through the downloads of
// the server, checking every file's SHA-256, and never accepting a licence or following an address on anyone's behalf.

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
	"veritmo/internal/platform/licence"
	"veritmo/internal/platform/settings"
	"veritmo/internal/project/comfyimport"
	"veritmo/internal/project/config"
	"veritmo/internal/project/installplan"
	"veritmo/internal/project/recipeimport"
	"veritmo/internal/server/api"
	"veritmo/internal/server/modelcat"
)

// DownloadSpec is a download the install plan asks the server for: a catalog entry (ID) or one file at an address (URL).
type DownloadSpec struct {
	Kind, ID, URL, Name string
	SHA256              string
	Hashes              map[string]string
	AcceptLicence       string
	Client              string
	// Origin, Licence and LicenceURL are recorded next to a file that was downloaded from an address a workflow named (see fileorigin.go).
	Origin, Licence, LicenceURL string
}

const (
	planTTL   = time.Hour
	planLimit = 20
)

type storedPlan struct {
	plan  installplan.Plan
	needs []installplan.Need // what the plan was made from: it is made again when the person gives an address (see applyURLs)
	given map[string]string  // the addresses the person gave, by file name (applied over needs)
	// again is the scenes.yaml of the opened file, and used the files the person chose an installed equivalent for (they are no longer needs of the plan)
	again string
	used  map[string]bool
	at    time.Time
}

// planStore keeps the plans answered for a while, so the person can accept them without sending the file again.
type planStore struct {
	mu    sync.Mutex
	plans map[string]*storedPlan
}

func (s *planStore) put(p installplan.Plan, needs []installplan.Need, again string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.plans == nil {
		s.plans = map[string]*storedPlan{}
	}
	now := time.Now()
	for id, sp := range s.plans {
		if now.Sub(sp.at) > planTTL {
			delete(s.plans, id)
		}
	}
	for len(s.plans) >= planLimit { // the oldest goes
		oldest, at := "", now
		for id, sp := range s.plans {
			if sp.at.Before(at) {
				oldest, at = id, sp.at
			}
		}
		delete(s.plans, oldest)
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	id := "plan-" + hex.EncodeToString(b[:])
	s.plans[id] = &storedPlan{plan: p, needs: needs, again: again, at: now}
	return id
}

func (s *planStore) get(id string) (installplan.Plan, bool) {
	sp, ok := s.getFull(id)
	return sp.plan, ok
}

func (s *planStore) getFull(id string) (storedPlan, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sp, ok := s.plans[id]
	if !ok || time.Since(sp.at) > planTTL {
		return storedPlan{}, false
	}
	return *sp, true
}

// replace keeps a plan made again under the same id (and the same hour it had).
func (s *planStore) replace(id string, p installplan.Plan, given map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sp, ok := s.plans[id]; ok {
		sp.plan, sp.given = p, given
	}
}

// replaceUsed keeps a plan made again after the person chose installed equivalents, with the scenes.yaml rewritten.
func (s *planStore) replaceUsed(id string, p installplan.Plan, used map[string]bool, again string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sp, ok := s.plans[id]; ok {
		sp.plan, sp.used, sp.again = p, used, again
	}
}

// componentProgram is the program on the PATH that stands for a component of the manifest; a component that is not here is taken to be installed (the
// plan does not claim what it cannot check).
var componentProgram = map[string]string{"sd": "sd", "acestep": "ace-server", "whisper-cli": "whisper-cli", "demucs": "demucs", "piper": "piper", "kimodo": "kmd-generate"}

// componentOfKind is the program a catalog entry of that kind runs on.
func componentOfKind(kind string) []string {
	switch kind {
	case "model", "video", "lora", "vision":
		return []string{"sd"}
	case "music", "adapter":
		return []string{"acestep"}
	case "voice":
		return []string{"piper"}
	case "transcription":
		return []string{"whisper-cli"}
	case "gesture":
		return []string{"kimodo"}
	case "heartmula", "diffrhythm2":
		return []string{kind}
	case "ace-music", "yue2", "stable-audio":
		return []string{"audiocpp"}
	}
	return nil
}

// EntriesOf is the catalog in the terms of the install plan: each entry with its files, its licence and token and the programs its kind runs on.
func EntriesOf(catalog []modelcat.Entry) []installplan.Entry {
	var entries []installplan.Entry
	for _, e := range catalog {
		ie := installplan.Entry{ID: e.ID, Name: e.Name, SizeBytes: e.SizeBytes, LicenceID: e.LicenceID, RequiresToken: e.RequiresToken, Components: componentOfKind(e.Kind)}
		for _, f := range e.Files {
			ie.Files = append(ie.Files, installplan.CatalogFile{Name: f.Name, SHA256: f.SHA256, Size: f.Size, URL: f.URL, Convert: f.Convert})
		}
		entries = append(entries, ie)
	}
	return entries
}

// LicenceTermsOf gives the terms of a licence by its id: the ones Veritmo has written down (MiniMax H3, Krea 2, FLUX…) or those of the first catalog entry that
// asks for it.
func LicenceTermsOf(catalog []modelcat.Entry, id string) (licence.Terms, bool) {
	if known, ok := licence.Known(id); ok {
		return known, true
	}
	for _, e := range catalog {
		if e.LicenceID != id {
			continue
		}
		if e.Licence != nil {
			t := *e.Licence
			t.ID = id
			return t, true
		}
		if e.License != "" {
			return licence.Terms{ID: id, Name: e.License, Commercial: licence.Unknown}, true
		}
	}
	return licence.Terms{}, false
}

// planEnv is the machine the plan is made for: this server's catalog, models folder, accepted licences, keys and disk.
func (h *Handler) planEnv() installplan.Env {
	root := filepath.Join(h.host.AssetsRoot(), "models")
	env := installplan.Env{
		Entries: EntriesOf(h.host.Catalog()),
		Installed: func(name string) bool {
			fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
			return err == nil && fi.Mode().IsRegular()
		},
		ByHash:           h.findByHash,
		CivitaiDownloads: civitaiDownloads(),
		AllowedHosts:     settings.ImportHosts(),
		LicenceAccepted:  settings.LicenceAccepted,
		LicenceTerms:     func(id string) (licence.Terms, bool) { return LicenceTermsOf(h.host.Catalog(), id) },
		OutsideLicence:   modelLicence,
		Component: func(id string) installplan.ComponentState {
			prog, ok := componentProgram[id]
			if !ok {
				return installplan.ComponentState{Installed: true}
			}
			_, err := h.host.LookPath(prog)
			return installplan.ComponentState{Name: id, Installed: err == nil}
		},
	}
	t := h.host.Tokens()
	env.Tokens = map[string]bool{"huggingface": t.HuggingFace, "civitai": t.Civitai}
	if free, err := FreeDiskBytes(root); err == nil {
		env.FreeBytes = int64(free)
	}
	return env
}

// planVerdict is how the result runs on this machine, from the most demanding catalog entry of the plan.
func planVerdict(p installplan.Plan, catalog []modelcat.Entry, vramMB int) string {
	if vramMB <= 0 {
		return ""
	}
	need := 0
	for _, it := range p.Install {
		for _, e := range catalog {
			if e.ID == it.ID && e.VRAMMB > need {
				need = e.VRAMMB
			}
		}
	}
	switch {
	case need == 0:
		return ""
	case need > vramMB:
		return "no"
	case float64(need) > 0.85*float64(vramMB):
		return "tight"
	}
	return "yes"
}

// hashIndex finds an installed model file by its content hash, whatever it is called. It hashes the safe-format files under the models folder the first
// time it is asked and remembers them (by path, size and modification time) for the next.
type hashIndex struct {
	root string
	mu   sync.Mutex
}

var hashCache sync.Map // "path|size|mtime" -> sha

const maxIndexedBytes = 40 << 30

func (x *hashIndex) find(sha string) (string, bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	var total int64
	var found string
	_ = filepath.WalkDir(x.root, func(p string, d os.DirEntry, err error) error {
		if err != nil || found != "" {
			return nil
		}
		if d.IsDir() || !installplan.SafeFormat(d.Name()) {
			return nil
		}
		fi, err := d.Info()
		if err != nil || !fi.Mode().IsRegular() {
			return nil
		}
		key := fmt.Sprintf("%s|%d|%d", p, fi.Size(), fi.ModTime().UnixNano())
		got, ok := hashCache.Load(key)
		if !ok {
			if total += fi.Size(); total > maxIndexedBytes {
				return filepath.SkipAll
			}
			f, err := os.Open(p)
			if err != nil {
				return nil
			}
			h := sha256.New()
			_, err = io.Copy(h, f)
			_ = f.Close()
			if err != nil {
				return nil
			}
			got = hex.EncodeToString(h.Sum(nil))
			hashCache.Store(key, got)
		}
		if g := got.(string); strings.EqualFold(g, sha) || len(sha) >= 8 && len(sha) < 64 && strings.HasPrefix(g, strings.ToLower(sha)) {
			found = d.Name()
		}
		return nil
	})
	return found, found != ""
}

// importAnswer is what POST /api/import/file answers: the plan of the file and, when it needs models or programs, the plan to install them.
type importAnswer struct {
	*recipeimport.Plan
	Install   *installplan.Plan `json:"install,omitempty"`
	InstallID string            `json:"install_id,omitempty"`
}

func (h *Handler) answerWithInstall(p *recipeimport.Plan) importAnswer {
	h.settleAgain(p)
	a := importAnswer{Plan: p}
	needs := recipeimport.NeedsOf(p)
	if len(needs) == 0 {
		return a
	}
	ip := h.resolveNeeds(needs)
	a.Install = &ip
	// a plan with nothing to install is kept too when it leaves a file to be given: the person may say where it is (POST /api/import/plan)
	if len(ip.Install) > 0 || len(ip.Unresolved) > 0 {
		a.InstallID = h.plans.put(ip, needs, p.Again)
	}
	return a
}

// resolveNeeds makes the install plan of the needs of a file on this machine.
func (h *Handler) resolveNeeds(needs []installplan.Need) installplan.Plan {
	env := h.planEnv()
	ip := installplan.Resolve(needs, env)
	h.alternativesOf(&ip, env)
	if gpus, err := h.QueryGPUs(); err == nil {
		vram, _ := h.host.MachineOf(h.withMeasuredSpeed(gpus))
		ip.Verdict = planVerdict(ip, h.host.Catalog(), vram)
	}
	return ip
}

// applyURLs makes the plan of install_id again with the addresses the person gives for the files it could not resolve ({"<file name>": "<address>"}) and keeps
// it under the same id, with the addresses given so far. A name that already has an address of the person's can be given another one, and an empty address takes
// it back: the file goes back to install.unresolved as it was when the file was opened. A name the plan does not know (neither waiting for an address nor with one
// of the person's), an address that is not a web address, or a change of the address of a file that is already on this machine (downloaded or dropped) is a 400
// (the returned message). The files whose address the plan still cannot follow (a host that is not allowed, a format that is not installed) come back in skipped
// with the reason the plan gave.
func (h *Handler) applyURLs(id string, urls map[string]string) (installplan.Plan, []installplan.Skipped, error) {
	sp, ok := h.plans.getFull(id)
	if !ok {
		return installplan.Plan{}, nil, errPlanGone
	}
	if len(urls) == 0 {
		return sp.plan, nil, nil
	}
	waiting := map[string]bool{}
	for _, u := range sp.plan.Unresolved {
		if u.Action == "drop" {
			waiting[u.File] = true
		}
	}
	given := map[string]string{}
	for name, addr := range sp.given {
		given[name] = addr
	}
	changed := map[string]bool{}
	for name, raw := range urls {
		_, had := sp.given[name]
		if !waiting[name] && !had {
			return installplan.Plan{}, nil, fmt.Errorf("%q is not a file the plan is waiting for an address of (see install.unresolved with action drop)", name)
		}
		if had && h.modelOnDisk(name) {
			return installplan.Plan{}, nil, fmt.Errorf("%q is already on this server (downloaded or given): delete it first to change its address", name)
		}
		if strings.TrimSpace(raw) == "" {
			delete(given, name)
			continue
		}
		addr, err := cleanAddress(raw)
		if err != nil {
			return installplan.Plan{}, nil, fmt.Errorf("the address of %q: %w", name, err)
		}
		given[name] = addr
		changed[name] = true
	}
	needs := make([]installplan.Need, 0, len(sp.needs))
	for _, n := range sp.needs {
		if !sp.used[n.File] { // the person chose an installed equivalent for it
			needs = append(needs, n)
		}
	}
	for i := range needs {
		if addr, ok := given[needs[i].File]; ok && needs[i].Kind != installplan.KindComponent {
			needs[i].URL = addr
		}
	}
	plan := h.resolveNeeds(needs)
	h.plans.replace(id, plan, given)
	var skipped []installplan.Skipped
	names := make([]string, 0, len(changed))
	for name := range changed {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		for _, u := range plan.Unresolved {
			if u.File == name {
				skipped = append(skipped, installplan.Skipped{Item: name, Reason: u.Reason})
				break
			}
		}
	}
	return plan, skipped, nil
}

// modelOnDisk says a model file of that name is in the models folder or in the LoRAs folder.
func (h *Handler) modelOnDisk(name string) bool {
	root := filepath.Join(h.host.AssetsRoot(), "models")
	for _, dir := range []string{root, filepath.Join(root, "loras")} {
		if fi, err := os.Stat(filepath.Join(dir, filepath.Base(name))); err == nil && fi.Mode().IsRegular() {
			return true
		}
	}
	return false
}

var errPlanGone = errors.New("that plan is not there (it is kept for an hour): open the file again")

// cleanAddress checks an address a person typed for a model and turns the page of a Hugging Face file ("…/blob/main/x.safetensors") into the address of the file
// itself ("…/resolve/main/…").
func cleanAddress(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("it is not a web address (https://…)")
	}
	if host := strings.ToLower(u.Hostname()); host == "huggingface.co" || host == "hf.co" {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 5 && parts[2] == "blob" {
			parts[2] = "resolve"
			u.Path = "/" + strings.Join(parts, "/")
		}
	}
	return u.String(), nil
}

func writePlanError(w http.ResponseWriter, err error) {
	if errors.Is(err, errPlanGone) {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, err.Error())
		return
	}
	api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
}

// POST /api/import/plan  {"install_id", "urls": {"<file name>": "<address>"}}  -> 200 {"install": Plan, "install_id", "skipped": [{"item", "reason"}]}
//
// Makes the plan of an opened file again with the addresses the person gives for the models the file only names (the ones in install.unresolved with action
// drop): they come back as items outside the catalog, with their host, licences and terms, to be read before anything is confirmed. Nothing is downloaded.
func (h *Handler) handleImportPlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InstallID string            `json:"install_id"`
		URLs      map[string]string `json:"urls"`
		// Use is the person's choice of an installed equivalent for a file the plan cannot get: {"<file name>": "<catalog id>"}, from install.unresolved[].alternatives.
		Use map[string]string `json:"use"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "invalid JSON body: "+err.Error())
		return
	}
	var again string
	if len(req.Use) > 0 {
		var err error
		if _, again, err = h.useAlternatives(req.InstallID, req.Use); err != nil {
			writePlanError(w, err)
			return
		}
	}
	plan, skipped, err := h.applyURLs(req.InstallID, req.URLs)
	if err != nil {
		writePlanError(w, err)
		return
	}
	if skipped == nil {
		skipped = []installplan.Skipped{}
	}
	out := map[string]any{"install": plan, "install_id": req.InstallID, "skipped": skipped}
	if again != "" {
		out["again"] = again
	}
	api.WriteJSON(w, http.StatusOK, out)
}

// POST /api/import/install  {"install_id", "accept_licences": ["id"...], "confirm_urls": ["https://..."...], "urls"?: {"<file name>": "<address>"}, "client"?}
//
//	-> 202 {"downloads": [{"id", "item"}], "skipped": [{"item", "reason"}]}
//
// Installs what the plan says that the person accepted: a licence only if its id is in accept_licences, an address outside the catalog only if it is in
// confirm_urls (the person saw its host). What is skipped is listed with the reason. Programs are not installed here: the Environment page and `veritmo setup` do that.
func (h *Handler) handleImportInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InstallID      string   `json:"install_id"`
		AcceptLicences []string `json:"accept_licences"`
		ConfirmURLs    []string `json:"confirm_urls"`
		// URLs are addresses for the files the plan could not resolve; they are confirmed like any other (in confirm_urls).
		URLs   map[string]string `json:"urls"`
		Client string            `json:"client"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "invalid JSON body: "+err.Error())
		return
	}
	plan, unfollowed, err := h.applyURLs(req.InstallID, req.URLs)
	if err != nil {
		writePlanError(w, err)
		return
	}
	for _, u := range req.ConfirmURLs { // the person may confirm the page of a Hugging Face file as they typed it: the plan follows its file
		if c, err := cleanAddress(u); err == nil && c != u {
			req.ConfirmURLs = append(req.ConfirmURLs, c)
		}
	}
	t := h.host.Tokens()
	run, skipped := plan.Runnable(req.AcceptLicences, req.ConfirmURLs, map[string]bool{"huggingface": t.HuggingFace, "civitai": t.Civitai})
	skipped = append(unfollowed, skipped...)
	type started struct {
		ID   string `json:"id"`
		Item string `json:"item"`
	}
	var downloads []started
	for _, it := range run {
		if it.Kind == installplan.KindComponent {
			skipped = append(skipped, installplan.Skipped{Item: it.Name, Reason: "a program is installed from the Environment page or with `veritmo setup`"})
			continue
		}
		spec := DownloadSpec{Client: req.Client}
		hashes := map[string]string{}
		for _, f := range it.Files {
			if f.SHA256 != "" {
				hashes[f.Name] = f.SHA256
			}
		}
		if it.Outside {
			f := it.Files[0]
			spec.Kind, spec.URL, spec.Name, spec.SHA256 = "model", f.URL, f.Name, f.SHA256
			if it.Role == "lora" || strings.Contains(strings.ToLower(f.Name), "lora") {
				spec.Kind = "lora"
			}
			// the only address outside the catalog that a plan follows is one a ComfyUI workflow recorded
			spec.Origin, spec.Licence, spec.LicenceURL = OriginComfyUI, it.LicenceName, it.LicenceURL
			if spec.SHA256 == "" && it.HashFromHost {
				spec.SHA256 = installplan.HostHash(r.Context(), http.DefaultClient, f.URL, "")
			}
		} else {
			spec.ID, spec.Hashes = it.ID, hashes
			if it.Licence != "" {
				spec.AcceptLicence = it.Licence // it is in accept_licences: Runnable skipped it otherwise
			}
		}
		id, err := h.host.StartDownload(spec)
		if err != nil {
			skipped = append(skipped, installplan.Skipped{Item: it.Name, Reason: err.Error()})
			continue
		}
		downloads = append(downloads, started{ID: id, Item: it.Name})
	}
	api.WriteJSON(w, http.StatusAccepted, map[string]any{"downloads": downloads, "skipped": skipped})
}

// POST /api/import/drop?install_id=plan-…[&name=<file name>]  (the file as the body, or as the `file` part of a form)
//
//	-> 200 {"name", "sha256", "unverified"?} when the file is one the plan could not resolve
//
// A model that is not in the catalog and has no address is asked to be dropped: any file with the same SHA-256 is accepted under the name the recipe gave it
// (a LoRA goes to models/loras, the rest to models/). When the recipe recorded no hash (a ComfyUI workflow in API format only names its files), the file is given
// by that name instead (`name`): it is accepted only for a name the plan waits for, and only if it is a complete .safetensors or .gguf file (checkTensorFile),
// since there is no hash to compare it with; the answer says so with `unverified`. A file that matches nothing the plan lists is refused, so this is no way to
// put arbitrary files in the models folder.
func (h *Handler) handleImportDrop(w http.ResponseWriter, r *http.Request) {
	plan, ok := h.plans.get(r.URL.Query().Get("install_id"))
	if !ok {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "that plan is not there (it is kept for an hour): open the file again")
		return
	}
	byName := r.URL.Query().Get("name")
	if byName != "" {
		waiting := false
		for _, u := range plan.Unresolved {
			if u.Action == "drop" && u.File == byName {
				if u.SHA256 != "" {
					api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, byName+" has a hash the recipe recorded: drop the file without `name` and its content is checked against it")
					return
				}
				waiting = true
			}
		}
		if !waiting {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, byName+" is not a file the plan is waiting for (see install.unresolved with action drop)")
			return
		}
	}
	path, ok := receiveFile(w, r)
	if !ok {
		return
	}
	defer os.Remove(path)
	f, err := os.Open(path)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	hh := sha256.New()
	_, err = io.Copy(hh, f)
	_ = f.Close()
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	got := hex.EncodeToString(hh.Sum(nil))
	for _, u := range plan.Unresolved {
		if u.Action != "drop" {
			continue
		}
		if byName != "" {
			if u.File != byName {
				continue
			}
		} else if u.SHA256 == "" || !strings.EqualFold(u.SHA256, got) {
			continue
		}
		if !installplan.SafeFormat(u.File) || u.File != filepath.Base(u.File) {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "the file is not in a format that is installed (.safetensors or .gguf)")
			return
		}
		if byName != "" {
			if err := checkTensorFile(path, u.File); err != nil {
				api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "that is not a complete "+filepath.Ext(u.File)+" file: "+err.Error())
				return
			}
		}
		dir := filepath.Join(h.host.AssetsRoot(), "models")
		if u.Role == "lora" {
			dir = filepath.Join(dir, "loras")
		}
		dst := filepath.Join(dir, u.File)
		if _, err := os.Stat(dst); err == nil {
			api.WriteError(w, http.StatusConflict, api.CodeConflict, u.File+" is already installed")
			return
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
		if err := moveFile(path, dst); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
		answer := map[string]any{"name": u.File, "sha256": got}
		if byName != "" {
			answer["unverified"] = true
		}
		api.WriteJSON(w, http.StatusOK, answer)
		return
	}
	api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "that file is not one the plan is waiting for (its SHA-256 matches none of them)")
}

// moveFile renames, or copies when the temporary folder is on another disk.
func moveFile(from, to string) error {
	if err := os.Rename(from, to); err == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := to + ".partial"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, to)
}

// settleAgain makes Again (the scenes.yaml of an opened file) a project that can be created on this machine: the model files a ComfyUI graph names by their
// bare names become the paths under the project's models folder (a file of the catalog where the catalog puts it, any other where a download or a drop puts it),
// and the files of its animation engine that the graph does not name are completed from the installed entry. What the graph names stays as it names it (the
// checkpoint and the LoRAs are needs of the install plan); the engine not being installed is said in Notes and Again keeps its paths without the completion.
func (h *Handler) settleAgain(p *recipeimport.Plan) {
	if p.Again == "" {
		return
	}
	var cfg config.Config
	if err := yaml.Unmarshal([]byte(p.Again), &cfg); err != nil {
		return
	}
	lookup := h.modelLookup()
	changed := settleModelPaths(&cfg, lookup)
	if p.Kind == comfyimport.KindClip {
		notes, err := h.host.CompleteAnimation(&cfg)
		if err != nil {
			p.Notes = append(p.Notes, err.Error())
		} else if len(notes) > 0 {
			p.Notes = append(p.Notes, notes...)
			changed = true
		}
	}
	if !changed {
		return
	}
	if raw, err := yaml.Marshal(&cfg); err == nil {
		p.Again = string(raw)
	}
}

// settleModelPaths gives the model files of cfg that are bare names the path they have on this machine; it says whether it changed any.
func settleModelPaths(cfg *config.Config, lookup recipeimport.Lookup) bool {
	changed := false
	fix := func(f *string, lora bool) {
		if *f == "" || strings.Contains(*f, "/") {
			return
		}
		switch info := lookup(*f); {
		case info.Path != "":
			*f = "models/" + info.Path
		case lora:
			*f = "models/loras/" + *f
		default:
			*f = "models/" + *f
		}
		changed = true
	}
	loras := func(list []config.LoRA) {
		for i := range list {
			fix(&list[i].File, true)
		}
	}
	d := &cfg.Defaults
	fix(&d.Model, false)
	if ms := d.ModelSet; ms != nil {
		for _, f := range []*string{&ms.DiffusionModel, &ms.LLM, &ms.VAE, &ms.ClipL, &ms.T5XXL, &ms.LLMVision} {
			fix(f, false)
		}
	}
	loras(d.LoRAs)
	if a := d.Animate; a != nil {
		for _, f := range []*string{&a.DiffusionModel, &a.HighNoiseDiffusionModel, &a.T5XXL, &a.VAE, &a.LLM, &a.AudioVAE, &a.Connectors, &a.Checkpoint, &a.MotionModule} {
			fix(f, false)
		}
		fix(&a.LoRA, true)
		loras(a.LoRAs)
	}
	for i := range cfg.Scenes {
		fix(&cfg.Scenes[i].Lora, true)
		loras(cfg.Scenes[i].LoRAs)
	}
	return changed
}
