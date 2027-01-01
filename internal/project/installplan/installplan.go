// Package installplan turns what a file says it was made with (its models, LoRAs and engines) into the plan of what to install on this machine to make it
// again (change embed-generation-recipe, design D3b). It resolves like a package manager: each need is matched by hash against what is installed, then
// against the catalog; a catalog entry brings its own set of files, the entries it requires and the components its engine needs, recursively and without
// duplicates. The plan is pure: the same needs and the same machine give the same plan, and nothing is read or written. It never accepts a licence on
// anyone's behalf and never fetches an address by itself: an address recorded in a file is only a proposal, shown to the person first.
package installplan

import (
	"fmt"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"

	"veritmo/internal/platform/licence"
)

// Needs of a file, by kind.
const (
	KindModel     = "model"
	KindLoRA      = "lora"
	KindComponent = "component"
)

// Actions of an item of the plan.
const (
	ActionInstall = "install"
	ActionUpgrade = "upgrade"
)

// Need is something a file was made with.
type Need struct {
	// File is the base name of a model or LoRA; for a component, its id.
	File string `json:"file"`
	Kind string `json:"kind,omitempty"` // model (the default), lora or component
	Role string `json:"role,omitempty"`
	// SHA256 is the content hash of the file when the recipe knows it; Size its length in bytes when known.
	SHA256 string `json:"sha256,omitempty"`
	Size   int64  `json:"size,omitempty"`
	// URL is an address the file said it can be had at (the `models` list of a ComfyUI workflow): a proposal, never followed by itself.
	URL string `json:"url,omitempty"`
	// Base is the base model of a LoRA, by file name, when it is known.
	Base string `json:"base,omitempty"`
	// Version is the minimum version of a component.
	Version string `json:"version,omitempty"`
	// AutoV2 (the first 10 hex characters of the SHA-256), ShortHash (another prefix, 8 or more) and CivitaiVersionID are what a picture from another generator
	// says of the model: they find it among the installed files and, when it is not there, name it.
	AutoV2           string `json:"autov2,omitempty"`
	ShortHash        string `json:"short_hash,omitempty"`
	CivitaiVersionID int64  `json:"civitai_version_id,omitempty"`
}

// CatalogFile is one file of a catalog entry.
type CatalogFile struct {
	Name   string
	SHA256 string
	Size   int64
	URL    string
	// Convert says the downloaded file is not the one installed: it has to be converted after the download (only the server does that).
	Convert string
}

// Entry is a model of the catalog with the set of files it is installed as.
type Entry struct {
	ID, Name  string
	Files     []CatalogFile
	SizeBytes int64
	// LicenceID is the licence that has to be accepted before the files are downloaded; RequiresToken names the account whose key the download needs.
	LicenceID     string
	RequiresToken string
	// Requires are the ids of other entries this one needs (its LoRA's base, a shared encoder); Components the ids of the components its engine needs.
	Requires   []string
	Components []string
}

// ComponentState is what the machine has of a component.
type ComponentState struct {
	Name      string
	Installed bool
	Version   string
	SizeBytes int64
}

// Env is the machine and the rules the plan is made for.
type Env struct {
	Entries []Entry
	// Installed says a file of the catalog (by the name it has there) is on this machine.
	Installed func(name string) bool
	// ByHash finds an installed file by its content hash, whatever it is called (nil: no index of hashes). A hash shorter than 64 characters (8 or more) is a
	// prefix of the SHA-256: A1111's AutoV2 is its first 10.
	ByHash func(sha string) (name string, ok bool)
	// CivitaiDownloads says the program downloads from Civitai: a model that is not found and whose file gave its Civitai version id is then
	// offered from there, under its licence. Without it the plan names the model, its hash and its id, says so, and nothing is fetched.
	CivitaiDownloads bool
	// Component says what the machine has of a component (nil: every component is taken to be there).
	Component func(id string) ComponentState
	// AllowedHosts are the hosts an address outside the catalog may point to (huggingface.co, civitai.com, github.com): a host matches itself and its subdomains.
	AllowedHosts []string
	// LicenceAccepted says a licence was accepted by the person (nil: none was).
	LicenceAccepted func(id string) bool
	// LicenceTerms gives the terms of a licence by its id (nil, or ok false: the plan names the licence by its id only).
	LicenceTerms func(id string) (licence.Terms, bool)
	// OutsideLicence says under what licence a file outside the catalog is published, from the address its workflow recorded (nil: nothing is known). It is how
	// a model that arrives by a ComfyUI workflow gets the same licence check as a catalog entry: ok false leaves the item with no licence line.
	OutsideLicence func(rawURL string) (OutsideLicence, bool)
	// Tokens says which accounts have a key set ("huggingface", "civitai").
	Tokens map[string]bool
	// FreeBytes is the room on the disk the models go to; 0 when unknown.
	FreeBytes int64
	// Verdict says how the result runs on this machine ("yes", "tight", "slow", "no"); nil leaves it empty.
	Verdict func(needs []Need) string
}

// OutsideLicence is what is known of the licence of a file outside the catalog. ID is what the person's acceptance is recorded under (one per model page);
// Accept says the licence has to be accepted before the download (a permissive one is only shown); Gated says the host asks for an account that agreed to the
// model's terms, so the download needs that account's key.
type OutsideLicence struct {
	ID     string
	Terms  licence.Terms
	Accept bool
	Gated  bool
}

// File is a file an item installs.
type File struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256,omitempty"`
	Size   int64  `json:"size,omitempty"`
	URL    string `json:"url,omitempty"`
	// Convert, when set, says the file is converted after it is downloaded.
	Convert string `json:"convert,omitempty"`
}

// Item is one thing to install or upgrade.
type Item struct {
	Kind   string `json:"kind"`   // model or component
	Action string `json:"action"` // install or upgrade
	// ID is the id of the catalog entry or component; empty for a file outside the catalog.
	ID    string `json:"id,omitempty"`
	Name  string `json:"name"`
	Files []File `json:"files,omitempty"`
	Size  int64  `json:"size"`
	// Licence is the licence to accept first and Token the account whose key it needs ("" none).
	Licence string `json:"licence,omitempty"`
	Token   string `json:"token,omitempty"`
	// LicenceName and LicenceURL say under what licence a file outside the catalog is published (shown even when it needs no acceptance); Role is what the file is
	// for in the workflow that named it (lora, vae, text_encoder…).
	LicenceName string `json:"licence_name,omitempty"`
	LicenceURL  string `json:"licence_url,omitempty"`
	Role        string `json:"role,omitempty"`
	// For lists the files of the recipe this item gives.
	For []string `json:"for,omitempty"`
	// Outside says the file is not in the catalog: it comes from the address the file recorded, on Host, once the person has seen both.
	Outside bool   `json:"outside,omitempty"`
	Host    string `json:"host,omitempty"`
	// Unverified says there is no hash to check the file against; HashFromHost says the host's own published hash will be used.
	Unverified   bool `json:"unverified,omitempty"`
	HashFromHost bool `json:"hash_from_host,omitempty"`
	// Differs says the catalog's file is not byte for byte the one the recipe was made with.
	Differs bool `json:"differs,omitempty"`
}

// Unresolved is a need that cannot be met by an install, with what to do.
type Unresolved struct {
	File             string `json:"file"`
	Role             string `json:"role,omitempty"`
	SHA256           string `json:"sha256,omitempty"`
	AutoV2           string `json:"autov2,omitempty"`
	ShortHash        string `json:"short_hash,omitempty"`
	CivitaiVersionID int64  `json:"civitai_version_id,omitempty"`
	Reason           string `json:"reason"`
	// Action is "drop" (give the file: any file with that hash is accepted under its name) or "none".
	Action string `json:"action"`
	// Alternatives are installed files of the same family that could stand for it; a client offers them, nothing applies one by itself.
	Alternatives []Alternative `json:"alternatives,omitempty"`
}

// Alternative is an installed catalog entry that can stand for a file the plan cannot get. It is never the same file: Differs is always true and Note says what
// changes.
type Alternative struct {
	CatalogID string `json:"catalog_id"`
	Name      string `json:"name"`
	// File is the installed file that takes its place, relative to the models folder.
	File    string `json:"file"`
	Differs bool   `json:"differs"`
	Note    string `json:"note"`
}

// LicenceNeed is a licence the person has to accept for the plan to go through.
type LicenceNeed struct {
	ID    string   `json:"id"`
	Items []string `json:"items"`
	// Terms are what the person reads before accepting: the name, where the text is, its conditions in a line and, where the licence has them, its territory and
	// acceptable-use policy. Every licence of a plan has them (when nothing else is known, the name is the id), so a client never has to look for them elsewhere.
	Terms licence.Terms `json:"terms"`
}

// Plan is what to do, shown before anything is downloaded.
type Plan struct {
	Install    []Item        `json:"install"`
	Present    []string      `json:"present,omitempty"`
	Licences   []LicenceNeed `json:"licences,omitempty"`
	Tokens     []string      `json:"tokens,omitempty"`
	Unresolved []Unresolved  `json:"unresolved,omitempty"`
	Notes      []string      `json:"notes,omitempty"`
	// DiskBytes is what the items take and FreeBytes the room there is (0 when unknown); Fits says the first is within the second.
	DiskBytes int64  `json:"disk_bytes"`
	FreeBytes int64  `json:"free_bytes,omitempty"`
	Fits      bool   `json:"fits"`
	Verdict   string `json:"verdict,omitempty"`
}

// Empty says there is nothing to install.
func (p Plan) Empty() bool { return len(p.Install) == 0 }

// UnsafeFormat says a file name is a format that can run code when it is loaded (a pickle): it is never installed.
func UnsafeFormat(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".ckpt", ".pt", ".pth", ".bin", ".pkl", ".pickle", ".npy", ".npz":
		return true
	}
	return false
}

// SafeFormat says a file name is a format that holds only tensors.
func SafeFormat(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".safetensors", ".gguf":
		return true
	}
	return false
}

// HostAllowed says a host is one of the allowed ones or a subdomain of one.
func HostAllowed(host string, allowed []string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, a := range allowed {
		a = strings.ToLower(strings.TrimSpace(a))
		if a != "" && (host == a || strings.HasSuffix(host, "."+a)) {
			return true
		}
	}
	return false
}

// Resolve makes the plan for the needs on the machine.
func Resolve(needs []Need, env Env) Plan {
	r := &resolver{env: env, done: map[string]bool{}, items: map[string]*Item{}, present: map[string]bool{}}
	byID := map[string]Entry{}
	for _, e := range env.Entries {
		byID[e.ID] = e
	}
	r.byID = byID
	seen := map[string]bool{}
	for _, n := range needs {
		key := strings.ToLower(n.Kind + "|" + n.File + "|" + n.SHA256)
		if n.File == "" || seen[key] {
			continue
		}
		seen[key] = true
		if n.Kind == KindComponent {
			r.component(n)
			continue
		}
		r.model(n)
		if n.Base != "" { // a LoRA's base model is resolved too
			r.model(Need{File: n.Base, Role: "base"})
		}
	}
	return r.plan(needs)
}

type resolver struct {
	env     Env
	byID    map[string]Entry
	done    map[string]bool // entries and components already handled
	items   map[string]*Item
	order   []string
	present map[string]bool
	unres   []Unresolved
	notes   []string
	terms   map[string]licence.Terms // the terms of the licences of files outside the catalog, by id
}

func (r *resolver) installed(name string) bool {
	return r.env.Installed != nil && r.env.Installed(name)
}

// model resolves a model or LoRA need: by hash against what is installed, then against the catalog, then by its recorded address.
func (r *resolver) model(n Need) {
	e, f, found := r.find(n)
	sameHash := !found || f.SHA256 == "" || n.SHA256 == "" || strings.EqualFold(f.SHA256, n.SHA256)
	// a file of the catalog that is on this machine: cheap to tell, and the rest of its set is still checked
	if found && sameHash && r.installed(f.Name) {
		r.entry(e, n.File, false)
		return
	}
	if r.env.ByHash != nil {
		for _, h := range []string{n.SHA256, n.AutoV2, n.ShortHash} {
			if h == "" {
				continue
			}
			if name, ok := r.env.ByHash(h); ok {
				r.present[n.File] = true
				if name != "" && name != n.File {
					r.notes = append(r.notes, fmt.Sprintf("%s is already installed as %s (same content)", n.File, name))
				}
				return
			}
		}
	}
	if found {
		if !sameHash {
			r.notes = append(r.notes, fmt.Sprintf("%s in the catalog is not byte for byte the file the item was made with: the result may differ", n.File))
		}
		r.entry(e, n.File, !sameHash)
		return
	}
	if r.installed(n.File) {
		r.present[n.File] = true
		return
	}
	r.outside(n)
}

// find looks for a catalog entry that has the file, by hash first and by name next.
func (r *resolver) find(n Need) (Entry, CatalogFile, bool) {
	if n.SHA256 != "" {
		for _, e := range r.env.Entries {
			for _, f := range e.Files {
				if f.SHA256 != "" && strings.EqualFold(f.SHA256, n.SHA256) {
					return e, f, true
				}
			}
		}
	}
	for _, h := range []string{n.AutoV2, n.ShortHash} {
		if len(h) < 8 {
			continue
		}
		for _, e := range r.env.Entries {
			for _, f := range e.Files {
				if f.SHA256 != "" && strings.HasPrefix(strings.ToLower(f.SHA256), strings.ToLower(h)) {
					return e, f, true
				}
			}
		}
	}
	for _, e := range r.env.Entries {
		for _, f := range e.Files {
			if path.Base(f.Name) == n.File {
				return e, f, true
			}
		}
	}
	return Entry{}, CatalogFile{}, false
}

// entry adds a catalog entry: its missing files, and recursively what it requires.
func (r *resolver) entry(e Entry, forFile string, differs bool) {
	if it, ok := r.items[e.ID]; ok {
		it.For = appendOnce(it.For, forFile)
		return
	}
	if r.done[e.ID] {
		r.present[forFile] = true
		return
	}
	r.done[e.ID] = true
	var missing []File
	var size int64
	for _, f := range e.Files {
		if r.installed(f.Name) {
			continue
		}
		missing = append(missing, File{Name: f.Name, SHA256: f.SHA256, Size: f.Size, URL: f.URL, Convert: f.Convert})
		size += f.Size
	}
	if len(missing) == 0 {
		r.present[forFile] = true
	} else {
		if size == 0 {
			size = e.SizeBytes
		}
		it := &Item{Kind: KindModel, Action: ActionInstall, ID: e.ID, Name: e.Name, Files: missing, Size: size, Licence: e.LicenceID, Token: e.RequiresToken,
			For: []string{forFile}, Differs: differs}
		r.items[e.ID] = it
		r.order = append(r.order, e.ID)
	}
	for _, id := range e.Requires {
		if dep, ok := r.byID[id]; ok {
			r.entry(dep, e.Name, false)
		} else {
			r.notes = append(r.notes, fmt.Sprintf("%s needs %q, which this catalog does not have", e.Name, id))
		}
	}
	for _, id := range e.Components {
		r.component(Need{File: id, Kind: KindComponent})
	}
}

// component adds an engine or a program that is missing or older than the file needs.
func (r *resolver) component(n Need) {
	key := "component:" + n.File
	if r.done[key] {
		return
	}
	r.done[key] = true
	if r.env.Component == nil {
		return
	}
	st := r.env.Component(n.File)
	name := st.Name
	if name == "" {
		name = n.File
	}
	switch {
	case !st.Installed:
		r.items[key] = &Item{Kind: KindComponent, Action: ActionInstall, ID: n.File, Name: name, Size: st.SizeBytes, For: []string{n.File}}
	case n.Version != "" && versionLess(st.Version, n.Version):
		r.items[key] = &Item{Kind: KindComponent, Action: ActionUpgrade, ID: n.File, Name: name + " " + n.Version, Size: st.SizeBytes, For: []string{n.File}}
	default:
		r.present[n.File] = true
		return
	}
	r.order = append(r.order, key)
}

// outside handles a file the catalog does not have: its recorded address when it is allowed and safe, otherwise it is left for the person to give.
func (r *resolver) outside(n Need) {
	un := Unresolved{File: n.File, Role: n.Role, SHA256: n.SHA256, AutoV2: n.AutoV2, ShortHash: n.ShortHash, CivitaiVersionID: n.CivitaiVersionID, Action: "drop"}
	civitai := false
	if n.URL == "" && n.CivitaiVersionID > 0 {
		if !r.env.CivitaiDownloads {
			un.Reason = fmt.Sprintf("it is a Civitai model (version %d%s) that is not installed and Veritmo does not download from Civitai: drop the file here%s",
				n.CivitaiVersionID, hashText(n), " (any file with the same content is accepted under this name)")
			r.unres = append(r.unres, un)
			return
		}
		n.URL = "https://civitai.com/api/download/models/" + strconv.FormatInt(n.CivitaiVersionID, 10)
		civitai = true
	}
	if UnsafeFormat(n.File) || (n.URL != "" && UnsafeFormat(urlFile(n.URL))) {
		un.Reason, un.Action = "its format (pickle) can run code when it is loaded: Veritmo only installs .safetensors and .gguf; get a safetensors version of it", "none"
		r.unres = append(r.unres, un)
		return
	}
	if n.URL == "" {
		un.Reason = "it is not in the catalog and the file did not say where to get it: drop the file here"
		if n.SHA256 != "" {
			un.Reason += " (any file with the same content is accepted under this name)"
		}
		r.unres = append(r.unres, un)
		return
	}
	u, err := url.Parse(n.URL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		un.Reason = "the address the file gave is not a web address"
		r.unres = append(r.unres, un)
		return
	}
	if !SafeFormat(n.File) {
		un.Reason, un.Action = "its format is not .safetensors or .gguf: Veritmo does not install it", "none"
		r.unres = append(r.unres, un)
		return
	}
	if !r.env.CivitaiDownloads && HostAllowed(u.Hostname(), []string{"civitai.com"}) {
		un.Reason = "it comes from Civitai and Veritmo does not download from Civitai: drop the file here"
		r.unres = append(r.unres, un)
		return
	}
	if !HostAllowed(u.Hostname(), r.env.AllowedHosts) {
		un.Reason = fmt.Sprintf("it comes from %s, which is not one of the allowed hosts (see Settings): add it there or drop the file here", u.Hostname())
		r.unres = append(r.unres, un)
		return
	}
	it := &Item{Kind: KindModel, Action: ActionInstall, Name: n.File, Size: n.Size, For: []string{n.File}, Outside: true, Host: u.Hostname(),
		Files: []File{{Name: n.File, SHA256: n.SHA256, Size: n.Size, URL: n.URL}}, Unverified: n.SHA256 == ""}
	it.Role = n.Role
	if r.env.OutsideLicence != nil {
		if ol, ok := r.env.OutsideLicence(n.URL); ok {
			it.LicenceName, it.LicenceURL = ol.Terms.Name, ol.Terms.URL
			if ol.Accept && ol.ID != "" && (r.env.LicenceAccepted == nil || !r.env.LicenceAccepted(ol.ID)) {
				it.Licence = ol.ID
				if r.terms == nil {
					r.terms = map[string]licence.Terms{}
				}
				r.terms[ol.ID] = ol.Terms
			}
			if ol.Gated {
				it.Token = "huggingface"
			}
		}
	}
	if civitai {
		it.Token = "civitai"
		r.notes = append(r.notes, fmt.Sprintf("%s comes from Civitai (version %d): its licence is the one on its Civitai page, read it before confirming", n.File, n.CivitaiVersionID))
	}
	if HostAllowed(u.Hostname(), []string{"civitai.com"}) {
		it.Token = "civitai" // whatever way the address came: Civitai wants the person's key to download
	}
	it.HashFromHost = n.SHA256 == "" && isHuggingFace(u.Hostname())
	if it.HashFromHost {
		it.Unverified = false
	}
	if it.Unverified {
		r.notes = append(r.notes, fmt.Sprintf("%s could not be verified: there is no hash for it", n.File))
	}
	key := "outside:" + n.File
	r.items[key] = it
	r.order = append(r.order, key)
}

// hashText is how a need's hashes are named in a reason: " , hash abcdef1234".
func hashText(n Need) string {
	for _, h := range []string{n.SHA256, n.AutoV2, n.ShortHash} {
		if h != "" {
			return ", hash " + h
		}
	}
	return ""
}

func isHuggingFace(host string) bool { return HostAllowed(host, []string{"huggingface.co", "hf.co"}) }

func urlFile(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return path.Base(u.Path)
}

func appendOnce(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

func (r *resolver) plan(needs []Need) Plan {
	p := Plan{Notes: r.notes, Unresolved: r.unres}
	lic := map[string][]string{}
	tok := map[string]bool{}
	for _, k := range r.order {
		it := *r.items[k]
		p.Install = append(p.Install, it)
		p.DiskBytes += it.Size
		if it.Licence != "" && (r.env.LicenceAccepted == nil || !r.env.LicenceAccepted(it.Licence)) {
			lic[it.Licence] = append(lic[it.Licence], it.Name)
		}
		if it.Token != "" && !r.env.Tokens[it.Token] {
			tok[it.Token] = true
		}
	}
	for id, items := range lic {
		terms := licence.Terms{ID: id, Name: id, Commercial: licence.Unknown}
		if t, ok := r.terms[id]; ok {
			terms = t
		} else if r.env.LicenceTerms != nil {
			if t, ok := r.env.LicenceTerms(id); ok {
				terms = t
			}
		}
		if terms.ID == "" {
			terms.ID = id
		}
		p.Licences = append(p.Licences, LicenceNeed{ID: id, Items: items, Terms: terms})
	}
	sort.Slice(p.Licences, func(i, j int) bool { return p.Licences[i].ID < p.Licences[j].ID })
	for t := range tok {
		p.Tokens = append(p.Tokens, t)
	}
	sort.Strings(p.Tokens)
	for f := range r.present {
		p.Present = append(p.Present, f)
	}
	sort.Strings(p.Present)
	p.FreeBytes = r.env.FreeBytes
	p.Fits = r.env.FreeBytes <= 0 || p.DiskBytes <= r.env.FreeBytes
	if r.env.Verdict != nil {
		p.Verdict = r.env.Verdict(needs)
	}
	return p
}

// Skipped is an item that cannot go on yet, and why.
type Skipped struct {
	Item   string `json:"item"`
	Reason string `json:"reason"`
}

// Runnable splits the items into those that can be installed now and those that cannot, given what the person accepted: the licences they accepted (by id),
// the addresses outside the catalog they have seen and confirmed, and the accounts that have a key. A licence is never taken as accepted unless it is in
// accepted; an outside address never goes ahead without its confirmation.
func (p Plan) Runnable(accepted, confirmedURLs []string, tokens map[string]bool) (run []Item, skipped []Skipped) {
	acc := map[string]bool{}
	for _, a := range accepted {
		acc[a] = true
	}
	conf := map[string]bool{}
	for _, u := range confirmedURLs {
		conf[u] = true
	}
	for _, it := range p.Install {
		switch {
		case it.Licence != "" && !acc[it.Licence]:
			skipped = append(skipped, Skipped{it.Name, "its licence (" + it.Licence + ") has not been accepted"})
		case it.Token != "" && !tokens[it.Token]:
			skipped = append(skipped, Skipped{it.Name, "it needs a " + it.Token + " key in Settings"})
		case it.Outside && !conf[it.Files[0].URL]:
			skipped = append(skipped, Skipped{it.Name, "its address (" + it.Files[0].URL + ") has not been confirmed"})
		default:
			run = append(run, it)
		}
	}
	return run, skipped
}

// versionLess says version a is older than b when both read as dotted numbers (2.10.0 against 2.9.1); anything else is not comparable and is never older.
func versionLess(a, b string) bool {
	pa, oka := parseVersion(a)
	pb, okb := parseVersion(b)
	if !oka || !okb {
		return false
	}
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x < y
		}
	}
	return false
}

func parseVersion(s string) ([]int, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if s == "" {
		return nil, false
	}
	var out []int
	for _, part := range strings.Split(s, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}
