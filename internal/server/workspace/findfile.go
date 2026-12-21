package workspace

// findfile.go: where a file that an import needs can be had, when the catalog does not know it and the file did not say. `POST /api/import/find` asks Hugging Face
// and, when the person chooses it or Hugging Face has nothing (and this edition downloads from Civitai), Civitai, only when the person asks, which repositories hold a file with that exact name and suggests up to three; the person chooses one and it goes through
// `POST /api/import/plan {urls}` like an address typed by hand (the host allow-list, the licence, the hash from the host). Nothing is downloaded or chosen here, and
// the only thing sent to Hugging Face is the name of the file. The same file offers an installed equivalent for a checkpoint it cannot find (see alternativesOf).

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"veritmo/internal/platform/settings"
	"veritmo/internal/project/comfyimport"
	"veritmo/internal/project/installplan"
	"veritmo/internal/server/api"
)

const (
	findQueries   = 3                // searches by name tried for a file
	findRepos     = 6                // repositories whose files are read for a file
	findLimit     = 3                // suggestions given for a file
	findTotal     = 20 * time.Second // the whole of a call
	findBodyBytes = 4 << 20          // a repository with many files has a long listing
)

// officialPublishers are the accounts that publish the models the catalog's families come from: a repository of theirs is marked official and goes first. The
// list grows with the catalog.
var officialPublishers = map[string]bool{
	"lightricks": true, "comfy-org": true, "black-forest-labs": true, "wan-ai": true, "minimaxai": true, "stabilityai": true, "qwen": true, "runwayml": true,
}

// Suggestion is a place a missing file can be had.
type Suggestion struct {
	// URL is the address of the file itself; Repo the Hugging Face repository that holds it.
	URL  string `json:"url"`
	Repo string `json:"repo"`
	// Official says the repository is the publisher's own, not a copy by someone else.
	Official bool `json:"official"`
	// Licence is the name of the licence the repository is published under ("" when it could not be read) and Gated that Hugging Face asks for an account
	// that accepted its terms.
	Licence string `json:"licence,omitempty"`
	Gated   bool   `json:"gated,omitempty"`
	Size    int64  `json:"size,omitempty"`
	// Source is the site it comes from: huggingface or civitai. A Civitai suggestion also carries the page of the model (where its licence is), its type,
	// whether Civitai marks it for adults and the SHA-256 it publishes for the file, and says it needs the person's Civitai key.
	Source    string `json:"source"`
	Page      string `json:"page,omitempty"`
	Type      string `json:"type,omitempty"`
	Adult     bool   `json:"adult,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
	NeedsKey  bool   `json:"needs_key,omitempty"`
	downloads int
}

// The sites that can be searched.
const (
	SourceHuggingFace = "huggingface"
	SourceCivitai     = "civitai"
)

// civitaiAPI is where Civitai's models are searched (a variable so that a test can point it at its own server).
var civitaiAPI = "https://civitai.com"

// FoundNeed is the answer for one file of the plan.
type FoundNeed struct {
	File        string       `json:"file"`
	Role        string       `json:"role,omitempty"`
	Suggestions []Suggestion `json:"suggestions"`
	// Note says why the list is empty (or short): the search is off, the site could not be reached, nobody has a file of that name.
	Note string `json:"note,omitempty"`
}

// searchTokens are the searches that can find the repository of a file whose name is not the repository's: the name itself, its family (the first two words)
// and the family with its last word (the precision or the size).
func searchTokens(file string) []string {
	stem := strings.TrimSuffix(file, filepath.Ext(file))
	words := strings.FieldsFunc(stem, func(r rune) bool { return r == '-' || r == '_' || r == ' ' })
	out := []string{stem}
	if len(words) > 2 {
		out = append(out, strings.Join(words[:2], "-"))
		out = append(out, strings.Join(words[:2], "-")+" "+words[len(words)-1])
	}
	return out
}

func hfGet(ctx context.Context, rawURL string, into any) error {
	rctx, cancel := context.WithTimeout(ctx, hfLookupTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("answered %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, findBodyBytes)).Decode(into)
}

// findHuggingFace looks for the repositories that hold a file with exactly that name. It answers what it found and a note when it found nothing; a site that
// cannot be reached is an empty list with a note, never an error.
func findHuggingFace(ctx context.Context, file string) ([]Suggestion, string) {
	var repos []string
	seen := map[string]bool{}
	reached := false
	for _, q := range searchTokens(file) {
		var found []struct {
			ID string `json:"id"`
		}
		if err := hfGet(ctx, hfAPI+"/api/models?limit=10&search="+url.QueryEscape(q), &found); err != nil {
			continue
		}
		reached = true
		for _, m := range found {
			if m.ID != "" && !seen[m.ID] {
				seen[m.ID] = true
				repos = append(repos, m.ID)
			}
		}
	}
	if !reached {
		return nil, "Hugging Face could not be reached: give the address by hand or drop the file"
	}
	if len(repos) > findRepos {
		repos = repos[:findRepos]
	}
	var out []Suggestion
	for _, repo := range repos {
		if ctx.Err() != nil {
			break
		}
		var meta struct {
			Downloads int `json:"downloads"`
			Siblings  []struct {
				Name string `json:"rfilename"`
				Size int64  `json:"size"`
			} `json:"siblings"`
		}
		if err := hfGet(ctx, hfAPI+"/api/models/"+repo+"?blobs=true", &meta); err != nil {
			continue
		}
		for _, s := range meta.Siblings {
			if path.Base(s.Name) != file {
				continue
			}
			segs := strings.Split(s.Name, "/")
			for i := range segs {
				segs[i] = url.PathEscape(segs[i])
			}
			out = append(out, Suggestion{URL: "https://huggingface.co/" + repo + "/resolve/main/" + strings.Join(segs, "/"), Repo: repo,
				Official: officialPublishers[strings.ToLower(strings.SplitN(repo, "/", 2)[0])], Size: s.Size, Source: SourceHuggingFace, downloads: meta.Downloads})
			break
		}
	}
	if len(out) == 0 {
		return nil, "no Hugging Face repository has a file with exactly this name: give the address by hand or drop the file"
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Official != out[j].Official {
			return out[i].Official
		}
		return out[i].downloads > out[j].downloads
	})
	if len(out) > findLimit {
		out = out[:findLimit]
	}
	for i := range out {
		if l, ok := modelLicence(out[i].URL); ok {
			out[i].Licence, out[i].Gated = l.Terms.Name, l.Gated
		}
	}
	note := ""
	if !out[0].Official {
		note = "none of these is the publisher's own repository: they are copies by other people, read their page before you accept"
	}
	return out, note
}

// findCivitai looks for the models of Civitai that have a version with a file of exactly that name. The search needs no key and sends only the name; a model marked for
// adults is left out when adult is false (a server that hides adult content).
func findCivitai(ctx context.Context, file string, adult bool) ([]Suggestion, string) {
	type civFile struct {
		Name     string  `json:"name"`
		SizeKB   float64 `json:"sizeKB"`
		Metadata struct {
			Format string `json:"format"`
		} `json:"metadata"`
		Hashes map[string]string `json:"hashes"`
	}
	type civModel struct {
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		Type    string `json:"type"`
		NSFW    bool   `json:"nsfw"`
		Creator struct {
			Username string `json:"username"`
		} `json:"creator"`
		Stats struct {
			Downloads int `json:"downloadCount"`
		} `json:"stats"`
		Versions []struct {
			ID    int64     `json:"id"`
			Files []civFile `json:"files"`
		} `json:"modelVersions"`
	}
	var out []Suggestion
	seen := map[string]bool{}
	reached := false
	hidden := false
	for _, q := range searchTokens(file) {
		var res struct {
			Items []civModel `json:"items"`
		}
		if err := hfGet(ctx, civitaiAPI+"/api/v1/models?limit=10&query="+url.QueryEscape(q), &res); err != nil {
			continue
		}
		reached = true
		for _, m := range res.Items {
			for _, v := range m.Versions {
				for _, f := range v.Files {
					key := fmt.Sprint(v.ID)
					if f.Name != file || seen[key] || strings.EqualFold(f.Metadata.Format, "PickleTensor") {
						continue
					}
					seen[key] = true
					if m.NSFW && !adult {
						hidden = true
						continue
					}
					sha := ""
					for k, h := range f.Hashes {
						if strings.EqualFold(k, "SHA256") {
							sha = strings.ToLower(h)
						}
					}
					out = append(out, Suggestion{
						URL: fmt.Sprintf("https://civitai.com/api/download/models/%d", v.ID), Repo: m.Creator.Username + "/" + m.Name, Source: SourceCivitai,
						Page: fmt.Sprintf("https://civitai.com/models/%d?modelVersionId=%d", m.ID, v.ID), Type: m.Type, Adult: m.NSFW, SHA256: sha, NeedsKey: true,
						Size: int64(f.SizeKB * 1024), downloads: m.Stats.Downloads,
						Licence: "unknown licence (civitai.com): read it on the page of the model before you accept",
					})
				}
			}
		}
	}
	if !reached {
		return nil, "Civitai could not be reached: give the address by hand or drop the file"
	}
	if len(out) == 0 {
		if hidden {
			return nil, "the only models of Civitai with this file are marked for adults, which this server does not show"
		}
		return nil, "no model of Civitai has a file with exactly this name: give the address by hand or drop the file"
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].downloads > out[j].downloads })
	if len(out) > findLimit {
		out = out[:findLimit]
	}
	return out, "Civitai downloads need your Civitai key, and the licence is the one on each model's page"
}

// findFile looks for a file on the sites asked for, in that order. With no sites named it looks on Hugging Face and, when that has nothing, on Civitai if this edition
// downloads from there (civitai says so). A site this edition cannot use gives no suggestion and a note. It answers the suggestions and a note.
func findFile(ctx context.Context, file string, sources []string, civitai, adult bool) ([]Suggestion, string) {
	if !installplan.SafeFormat(file) {
		return nil, "its format is not .safetensors or .gguf: Veritmo does not install it, so it is not looked for"
	}
	auto := len(sources) == 0
	if auto {
		sources = []string{SourceHuggingFace}
		if civitai {
			sources = append(sources, SourceCivitai)
		}
	}
	var all []Suggestion
	var notes []string
	for _, src := range sources {
		var found []Suggestion
		var note string
		switch src {
		case SourceHuggingFace:
			found, note = findHuggingFace(ctx, file)
		case SourceCivitai:
			if !civitai {
				note = "this edition does not download from Civitai, so it is not searched"
			} else {
				found, note = findCivitai(ctx, file, adult)
			}
		}
		if note != "" {
			notes = append(notes, note)
		}
		if len(found) > 0 {
			all = append(all, found...)
			if auto { // the first site that has it is enough
				break
			}
		}
		if ctx.Err() != nil {
			break
		}
	}
	return all, strings.Join(notes, "; ")
}

// POST /api/import/find  {"install_id", "sources"?: ["huggingface", "civitai"]}  -> 200 {"install_id", "needs": [{file, role, suggestions: [{url, repo, official, licence, gated, size}], note}]}
//
// For each file of the plan that has no address (install.unresolved with action drop), the places on Hugging Face (and Civitai, see sources) that hold a file with that
// exact name, the publisher's own first. It is a lookup the person asks for: the name of the file is the only thing sent to Hugging Face. Nothing is downloaded or chosen:
// the address goes to POST /api/import/plan like one typed by hand. With `import_search` off, or with no connection, the lists are empty with a note.
func (h *Handler) handleImportFind(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InstallID string `json:"install_id"`
		// Sources are the sites to search, in order: huggingface and/or civitai. Absent: Hugging Face and, for what it does not have, Civitai (where this edition downloads from there).
		Sources []string `json:"sources"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "invalid JSON body: "+err.Error())
		return
	}
	for _, src := range req.Sources {
		if src != SourceHuggingFace && src != SourceCivitai {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("sources must be %s and/or %s, got %q", SourceHuggingFace, SourceCivitai, src))
			return
		}
	}
	sp, ok := h.plans.getFull(req.InstallID)
	if !ok {
		writePlanError(w, errPlanGone)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), findTotal)
	defer cancel()
	needs := []FoundNeed{}
	for _, u := range sp.plan.Unresolved {
		if u.Action != "drop" {
			continue
		}
		n := FoundNeed{File: u.File, Role: u.Role, Suggestions: []Suggestion{}}
		if !settings.ImportSearch() {
			n.Note = "the search is off (import_search in the settings)"
		} else {
			found, note := findFile(ctx, u.File, req.Sources, civitaiDownloads(), h.host.ShowsAdult())
			if found != nil {
				n.Suggestions = found
			}
			n.Note = note
		}
		needs = append(needs, n)
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{"install_id": req.InstallID, "needs": needs})
}

// --- an installed equivalent --------------------------------------------------------------------

// families are the engines whose files a workflow names under their own names: the prefix of the file and the catalog entries that stand for it.
var families = []struct {
	label    string
	prefixes []string
	idPrefix string
}{
	{"LTX 2.3", []string{"ltx-2", "ltx2", "ltx_2"}, "video-ltx-"},
	{"MiniMax H3", []string{"minimax_h3", "minimax-h3", "minimaxh3"}, "video-minimax-h3-"},
	{"Wan 2.2", []string{"wan2", "wan_2", "wan-2"}, "video-wan-2-2-"},
}

// alternativesOf adds to each unresolved checkpoint of the plan the installed entry of its family that could stand for it, with what differs. It adds nothing
// for a file whose family has no installed entry, and never applies one.
func (h *Handler) alternativesOf(p *installplan.Plan, env installplan.Env) {
	for i := range p.Unresolved {
		u := &p.Unresolved[i]
		if u.Role != comfyimport.RoleCheckpoint && u.Role != comfyimport.RoleDiffusionModel {
			continue
		}
		lower := strings.ToLower(u.File)
		for _, fam := range families {
			match := false
			for _, pre := range fam.prefixes {
				if strings.HasPrefix(lower, pre) {
					match = true
					break
				}
			}
			if !match {
				continue
			}
			for _, e := range h.host.Catalog() {
				if !strings.HasPrefix(e.ID, fam.idPrefix) {
					continue
				}
				model, all := "", true
				for _, f := range e.Files {
					if f.Role == "model" && model == "" {
						model = f.Name
					}
					if !env.Installed(f.Name) {
						all = false
					}
				}
				if model == "" || !all || path.Base(model) == u.File {
					continue
				}
				u.Alternatives = append(u.Alternatives, installplan.Alternative{CatalogID: e.ID, Name: e.Name, File: model, Differs: true,
					Note: fmt.Sprintf("%s is installed here: it is %s, not %s, so the clip will not come out the same", e.Name, path.Base(model), u.File)})
				break
			}
			break
		}
	}
}

// useAlternatives applies the person's choice of an installed equivalent (`use`: {"<file>": "<catalog id>"}) to a stored plan: each file must be one the plan
// offers that entry for. The plan is made again without those files and, when it keeps the scenes.yaml of the opened file, the path of each one is replaced by the
// installed one in it. It answers the scenes.yaml (empty when the plan has none).
func (h *Handler) useAlternatives(id string, use map[string]string) (installplan.Plan, string, error) {
	sp, ok := h.plans.getFull(id)
	if !ok {
		return installplan.Plan{}, "", errPlanGone
	}
	chosen := map[string]string{}
	for file, catalogID := range use {
		found := ""
		for _, u := range sp.plan.Unresolved {
			if u.File != file {
				continue
			}
			for _, a := range u.Alternatives {
				if a.CatalogID == catalogID {
					found = a.File
				}
			}
		}
		if found == "" {
			return installplan.Plan{}, "", fmt.Errorf("%q has no installed equivalent %q in the plan (see install.unresolved[].alternatives)", file, catalogID)
		}
		chosen[file] = found
	}
	again := sp.again
	for file, installed := range chosen {
		for _, from := range []string{"models/" + file, "models/loras/" + file} {
			again = strings.ReplaceAll(again, from, "models/"+installed)
		}
	}
	used := map[string]bool{}
	for k := range sp.used {
		used[k] = true
	}
	for file := range chosen {
		used[file] = true
	}
	needs := make([]installplan.Need, 0, len(sp.needs))
	for _, n := range sp.needs {
		if !used[n.File] {
			needs = append(needs, n)
		}
	}
	for file, addr := range sp.given {
		for i := range needs {
			if needs[i].File == file {
				needs[i].URL = addr
			}
		}
	}
	plan := h.resolveNeeds(needs)
	h.plans.replaceUsed(id, plan, used, again)
	return plan, again, nil
}
