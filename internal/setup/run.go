package setup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"veritmo/internal/capability"

	"veritmo/internal/platform/bin"
	"veritmo/internal/platform/fsutil"
)

// Phases a step goes through, as the page shows them.
const (
	PhaseDownload = "download"
	PhaseVerify   = "verify"
	PhaseUnpack   = "unpack"
	PhaseDone     = "done"
	PhaseSkipped  = "skipped"
	PhaseFailed   = "failed"
)

// The steps say what an item is doing right now, finer than its phase: the page writes each one in words, so that "downloading" is never the name of
// something that is not a download (checking, unpacking, moving a file). A step without figures has no percentage: the page shows it as in progress.
const (
	StepDownload    = "download"     // bytes coming in: Done and Total say how many
	StepRetry       = "retry"        // a cut connection: waiting to try again (Note says when)
	StepCopyBundled = "copy-bundled" // copying the programs that come with the release archive and checking their SHA-256
	StepVerify      = "verify"       // checking the SHA-256 of what was downloaded
	StepUnpack      = "unpack"       // unpacking an archive into the install folder (no way to know how far it is)
	StepPackage     = "package"      // unpacking one NuGet package (Note is its name)
	StepStore       = "store"        // taking a model from the local store of models (Note is the file), checking its hash and linking or copying it
	StepMove        = "move"         // moving a model that an earlier version put in another folder (Note is the file)
	StepRecord      = "record"       // installing again a small item to write down which files it puts where
)

// StateFile is where Run records what it finished, inside the install folder.
const StateFile = "setup-state.json"

// Progress is one event of the install: which item, in which phase and how far a download went.
type Progress struct {
	Item  string `json:"item"`
	Phase string `json:"phase"`
	// Step is what it is doing now (the Step constants); empty for waiting, done, skipped and failed.
	Step  string `json:"step,omitempty"`
	Done  int64  `json:"done,omitempty"`
	Total int64  `json:"total,omitempty"`
	// Rate is the speed of a download in bytes per second, smoothed over the last seconds (0 until there is a measure).
	Rate int64 `json:"rate,omitempty"`
	// Note says why a step was skipped or what failed.
	Note string `json:"note,omitempty"`
	// File is the file of the item that the figures (Done, Total, Rate) belong to, when the item has several (a model brings its own files).
	File string `json:"file,omitempty"`
	// Files is the state of each file of the item, filled in by the server from the File of the events: what the page shows folded under the item.
	Files []FileProgress `json:"files,omitempty"`
	// Title is what the person reads for the item (the name of the model, "Image engine · cuda"), not its key (model/sd-1-5/): the server fills it in for the page.
	Title *capability.Text `json:"title,omitempty"`
}

// FileProgress is one file of an item: how big it is (0 when the catalog does not say, until the download tells) and how much came in.
type FileProgress struct {
	Name  string `json:"name"`
	Done  int64  `json:"done,omitempty"`
	Total int64  `json:"total,omitempty"`
	// State is "waiting", "downloading" or "done".
	State string `json:"state"`
}

// Options are what Run needs besides the plan.
type Options struct {
	// Client downloads; nil uses a client with no overall timeout (the files are big) but with timeouts on the connection.
	Client   *http.Client
	Progress func(Progress)
	// NuGetBase is where the packages come from; empty is nuget.org's flat container.
	NuGetBase string
	// Retries is how many times a download that was cut is tried again, picking up where it stopped (0: 5; negative: never) and RetryDelay the wait before
	// the first one, which doubles each time (0: 2 s). The tests make it short.
	Retries    int
	RetryDelay time.Duration
	// ModelsDir is a folder of models on this machine (flat, by file name) that works as a local store: a model file found there is linked or copied into
	// the install instead of downloaded, and one that was downloaded is stored there for the next install. Empty: every model is downloaded.
	ModelsDir string
	// ModelsDirUse is how a folder of the person's is used (ModelsDirRead, ModelsDirKeep); empty is the older behaviour of --models-dir, which keeps what
	// is downloaded in it and replaces a file there that does not match. Read never writes in it; Keep adds files and never replaces one.
	ModelsDirUse string
	// ModelsMirror is the address of a server of your own (http or https, e.g. the repo of the house) that has the model files at <ModelsMirror>/<file name>.
	// Each model file is asked there first (a short HEAD); if it is not there, or the server does not answer, it is downloaded from its own address.
	ModelsMirror string
	// ModelsMirrorToken is the access token of the mirror when it asks for one (the repo of a private organisation does): it is sent as `Authorization: token …`
	// to the mirror's host and to no other, and it is never written anywhere.
	ModelsMirrorToken string
	// ComponentsDir is the folder of a release archive that carries its programs (`components/` next to the executable): an archive the manifest lists
	// is taken from there, by the name it has in its address, when it is there with the size and the SHA-256 the manifest gives, and downloaded as always
	// when it is not (or is another file). Empty: everything is downloaded.
	ComponentsDir string
}

const defaultNuGetBase = "https://api.nuget.org/v3-flatcontainer"

// stripTop are the components whose archive wraps its files in a folder of its own, which is not kept.
var stripTop = map[string]bool{"piper": true, "blender": true, "realesrgan": true, "rife": true}

type stateItem struct {
	Fingerprint string `json:"fingerprint"`
	At          string `json:"at"`
}

type state struct {
	Version int                  `json:"version"`
	Items   map[string]stateItem `json:"items"`
}

func itemKey(it Item) string { return strings.Join([]string{it.Kind, it.ID, it.Variant}, "/") }

// fingerprint says what an item is, so a finished one is skipped only while the plan still asks for the same bytes.
func fingerprint(it Item) string {
	switch it.Kind {
	case "nuget":
		var b strings.Builder
		for _, p := range it.Packages {
			b.WriteString(p.ID + "@" + p.Version + ":" + p.SHA512 + ";")
		}
		return b.String()
	case "files":
		var b strings.Builder
		for _, f := range it.Files {
			b.WriteString(f.Name + "=" + f.SHA256 + ";")
		}
		return b.String()
	case "model":
		var b strings.Builder
		for _, f := range it.Files {
			b.WriteString(f.Name + "=" + f.URL + ";")
		}
		if it.Dest != "" && it.Dest != "models" {
			b.WriteString("dest=" + it.Dest + ";") // another folder is another install: the files are moved there, not downloaded again
		}
		return b.String()
	}
	return it.SHA256
}

// modelRecord is the record of a model: its files are where the plan puts them (Dest/name). found is false when none is there.
func modelRecord(dir string, it Item) (RecordedItem, bool) {
	p := &placed{base: dir}
	dest := filepath.Join(dir, filepath.FromSlash(it.Dest))
	for _, f := range it.Files {
		if target, err := safeJoin(dest, f.Name); err == nil {
			if st, err := os.Stat(target); err == nil && st.Mode().IsRegular() {
				p.add(target)
			}
		}
	}
	ri := p.item(it.Features)
	return ri, len(ri.Files) > 0
}

func loadState(dir string) state {
	st := state{Version: 1, Items: map[string]stateItem{}}
	if b, err := os.ReadFile(filepath.Join(dir, StateFile)); err == nil {
		var read state
		if json.Unmarshal(b, &read) == nil && read.Items != nil {
			st = read
		}
	}
	return st
}

func (s state) save(dir string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, StateFile+".tmp")
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, StateFile))
}

// Run carries out the plan: for each item it downloads to <dir>/.partial/, checks the hash, unpacks into a staging folder and only then moves the
// files into place, and records the item in <dir>/setup-state.json. A run that stops (an error, the context) leaves nothing half-installed as if it
// were installed: the item that was in flight is not recorded, and the next Run skips what is recorded and redoes the rest.
func Run(ctx context.Context, p Plan, o Options) error {
	if !p.Confirmable() {
		return errors.New("setup: the plan has blockers: nothing is installed")
	}
	if p.Dir == "" {
		return errors.New("setup: no install folder")
	}
	r := runner{plan: p, opts: o, client: o.Client}
	if r.client == nil {
		r.client = &http.Client{Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment, TLSHandshakeTimeout: 30 * time.Second, ResponseHeaderTimeout: 60 * time.Second, IdleConnTimeout: 30 * time.Second}}
	}
	// what was in the folder before the first install is the person's: it is written down before anything is put there (a folder that has a record, or
	// the setup-state of an install of a version that kept no record, was already Veritmo's: nothing is claimed about it)
	rec, haveRec := LoadRecord(p.Dir)
	if _, err := os.Stat(filepath.Join(p.Dir, StateFile)); !haveRec && err != nil {
		rec.Preexisting = preexistingIn(p.Dir)
	}
	if err := os.MkdirAll(filepath.Join(p.Dir, ".partial"), 0o755); err != nil {
		return err
	}
	// the device the install is made for: a record from before the choice has none and is read as automatic; engines already installed keep theirs
	if !rec.EnginesInstalled() {
		rec.Device, rec.Backend = p.Device, p.Prefer
		if rec.Device == "auto" {
			rec.Device = ""
		}
	}
	if p.ServerOnly && !rec.ServerOnly {
		rec.ServerOnly = true
		if err := rec.save(p.Dir); err != nil { // kept now: a run that finds everything installed has nothing else to write
			return err
		}
	}
	// what the machine could do at this install: the management screen compares it with what it can do later
	rec.Verdicts = map[string]string{}
	for _, f := range p.Features {
		rec.Verdicts[f.ID] = f.Verdict
	}
	st := loadState(p.Dir)
	for _, it := range p.Items {
		key := itemKey(it)
		if have, ok := st.Items[key]; ok && have.Fingerprint == fingerprint(it) {
			if _, recorded := rec.Items[key]; recorded {
				r.emit(Progress{Item: key, Phase: PhaseSkipped, Note: "already installed"})
				continue
			}
			if it.Kind == "model" { // installed by a version that kept no record: its files are where the plan says, nothing to download to learn them
				if ri, found := modelRecord(p.Dir, it); found {
					rec.Items[key] = ri
					if err := rec.save(p.Dir); err != nil {
						return err
					}
					r.emit(Progress{Item: key, Phase: PhaseSkipped, Note: "already installed"})
					continue
				}
			}
			// an archive that has no record is installed again (it is small), to learn which files it puts where
			r.emit(Progress{Item: key, Phase: PhaseDownload, Step: StepRecord})
		}
		r.placed = &placed{base: p.Dir}
		note, err := r.install(ctx, it)
		if err != nil {
			r.emit(Progress{Item: key, Phase: PhaseFailed, Note: err.Error()})
			return fmt.Errorf("%s: %w", key, err)
		}
		if note != "" { // a step that is not an error but did nothing (a model that needs a key): not recorded as installed
			r.emit(Progress{Item: key, Phase: PhaseSkipped, Note: note})
			continue
		}
		st.Items[key] = stateItem{Fingerprint: fingerprint(it), At: time.Now().UTC().Format(time.RFC3339)}
		if err := st.save(p.Dir); err != nil {
			return err
		}
		if it.Kind == "model" { // some of its files may have been in place already: the record is by the plan, not by what was moved this time
			if ri, found := modelRecord(p.Dir, it); found {
				rec.Items[key] = ri
			}
		} else {
			rec.Items[key] = r.placed.item(it.Features)
		}
		if err := rec.save(p.Dir); err != nil {
			return err
		}
		r.emit(Progress{Item: key, Phase: PhaseDone})
	}
	// the services carry the same .NET runtime (and the same libtorch): the identical files are kept once on the disk. A failure only leaves the copies.
	_, _, _ = shareServiceFiles(filepath.Join(p.Dir, "bin", "services"))
	_ = os.RemoveAll(filepath.Join(p.Dir, ".partial"))
	if p.SharedModels != "" {
		_ = os.Remove(filepath.Join(p.SharedModels, ".partial")) // only when empty: another install may be downloading into it
	}
	return nil
}

type runner struct {
	plan   Plan
	opts   Options
	client *http.Client
	// placed collects the files of the item being installed, for the record.
	placed *placed
	// file is the model file being installed now: the events of the item say which file their figures are for.
	file string
}

func (r *runner) emit(pr Progress) {
	if pr.File == "" && r.file != "" {
		pr.File = r.file
	}
	if r.opts.Progress != nil {
		r.opts.Progress(pr)
	}
}

func (r *runner) partial(name string) string {
	return filepath.Join(r.plan.Dir, ".partial", strings.NewReplacer("/", "_", `\`, "_").Replace(name))
}

// install does one item; the returned note is non-empty when it did nothing without failing.
func (r *runner) install(ctx context.Context, it Item) (string, error) {
	switch it.Kind {
	case "archive", "file":
		return "", r.installArchive(ctx, it)
	case "nuget":
		return "", r.installNuGet(ctx, it)
	case "files":
		return "", r.installFiles(ctx, it)
	case "model":
		return r.installModel(ctx, it)
	}
	return "", fmt.Errorf("unknown kind %q", it.Kind)
}

func (r *runner) installArchive(ctx context.Context, it Item) error {
	key := itemKey(it)
	if it.SHA256 == "" {
		return errors.New("the manifest has no SHA-256 for it: an unchecked download is not installed")
	}
	if err := httpsOnly(it.URL); err != nil {
		return err
	}
	part := r.partial(key)
	if !r.fromArchive(key, it, part) {
		if err := r.fetch(ctx, key, it.URL, part, sha256.New(), it.SHA256, hex.EncodeToString, it.Size); err != nil {
			var bad hashMismatch
			if errors.As(err, &bad) {
				removePart(part) // it arrived whole and wrong: the partial file is no use. Anything else leaves it, to be picked up
			}
			return err
		}
	}
	defer removePart(part)
	r.emit(Progress{Item: key, Phase: PhaseUnpack, Step: StepUnpack})
	stage := part + ".unpack"
	_ = os.RemoveAll(stage)
	defer os.RemoveAll(stage)
	dest := filepath.Join(r.plan.Dir, filepath.FromSlash(it.Dest))
	if it.Kind == "file" {
		return placeFile(part, filepath.Join(dest, bin.Name(it.ID)), r.placed)
	}
	if err := unpack(part, path.Base(it.URL), stage); err != nil {
		return fmt.Errorf("unpacking: %w", err)
	}
	if stripTop[it.ID] {
		if err := stripSingleTop(stage); err != nil {
			return err
		}
	}
	return mergeInto(stage, dest, r.placed)
}

// fromArchive puts in part the file of the programs the release archive carries (Options.ComponentsDir), when it is there under the name the address of
// the manifest gives it and it is the file the manifest describes (its size and its SHA-256). It says whether it did; any doubt (no folder, no file,
// another size, another hash) is false and the file is downloaded from its address, so a damaged or outdated folder never installs anything wrong.
func (r *runner) fromArchive(key string, it Item, part string) bool {
	if r.opts.ComponentsDir == "" || it.URL == "" {
		return false
	}
	src := filepath.Join(r.opts.ComponentsDir, path.Base(it.URL))
	in, err := os.Open(src)
	if err != nil {
		return false
	}
	defer in.Close()
	if st, err := in.Stat(); err != nil || !st.Mode().IsRegular() || (it.Size > 0 && st.Size() != it.Size) {
		return false
	}
	r.emit(Progress{Item: key, Phase: PhaseVerify, Step: StepCopyBundled}) // the copy and the hash take their time: said before, not after
	removePart(part)
	out, err := os.Create(part)
	if err != nil {
		return false
	}
	h := sha256.New()
	_, cerr := io.Copy(io.MultiWriter(out, h), in)
	if cerr != nil || out.Close() != nil || !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), it.SHA256) {
		out.Close()
		removePart(part)
		return false
	}
	return true
}

// installFiles puts the files of a set (GSAP, the libraries of the HyperFrames blocks) under its folder, each downloaded from where its owner publishes it and
// checked against the SHA-256 the manifest pins: a file that does not match is never put in place. One that is there with the right hash is not downloaded again.
func (r *runner) installFiles(ctx context.Context, it Item) error {
	key := itemKey(it)
	dest := filepath.Join(r.plan.Dir, filepath.FromSlash(it.Dest))
	defer func() { r.file = "" }()
	for _, f := range it.Files {
		if f.SHA256 == "" {
			return fmt.Errorf("%s: the manifest has no SHA-256 for it: an unchecked download is not installed", f.Name)
		}
		if err := httpsOnly(f.URL); err != nil {
			return err
		}
		target, err := safeJoin(dest, f.Name)
		if err != nil {
			return err
		}
		r.file = f.Name
		if sum, err := fileSHA256(target); err == nil && strings.EqualFold(sum, f.SHA256) {
			r.placed.add(target)
			continue // it is there and it is the file: not downloaded again
		}
		// named by its hash, not by its path: the path of some of the libraries is longer than a file name may be once it is flattened into one
		part := r.partial(key + "." + f.SHA256)
		if err := r.fetch(ctx, key, f.URL, part, sha256.New(), f.SHA256, hex.EncodeToString, f.Size); err != nil {
			var bad hashMismatch
			if errors.As(err, &bad) {
				removePart(part)
			}
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		if err := placeFile(part, target, r.placed); err != nil {
			return err
		}
		_ = os.Chmod(target, 0o644) // a script or a font, not a program
	}
	return nil
}

func placeFile(from, to string, rec *placed) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	rec.add(to)
	_ = os.Remove(to)
	// across disks it is copied whole beside the target and renamed: a cut leaves no file that looks finished
	if err := fsutil.Move(from, to); err != nil {
		return err
	}
	_ = os.Chmod(to, 0o755) // a network folder may refuse it
	return nil
}

func httpsOnly(u string) error {
	pu, err := url.Parse(u)
	if err != nil || pu.Host == "" {
		return fmt.Errorf("not a download address: %q", u)
	}
	// the loopback is allowed for the tests of this package and a mirror on the machine; every other address must be https
	host := pu.Hostname()
	if pu.Scheme == "https" || (pu.Scheme == "http" && (host == "127.0.0.1" || host == "localhost" || host == "::1")) {
		return nil
	}
	return fmt.Errorf("refusing a download that is not https: %q", u)
}

// fetch downloads url into dst, hashing as it goes, and checks the result against want (hash in the encoding enc makes).
func (r *runner) fetch(ctx context.Context, key, rawURL, dst string, h hash.Hash, want string, enc func([]byte) string, expectSize int64) error {
	if err := r.download(ctx, key, rawURL, dst, h, expectSize); err != nil {
		return err
	}
	r.emit(Progress{Item: key, Phase: PhaseVerify, Step: StepVerify})
	if got := enc(h.Sum(nil)); !strings.EqualFold(got, want) {
		return hashMismatch{fmt.Sprintf("the download does not match the hash of the manifest (expected %s, got %s): it was not unpacked", short(want), short(got))}
	}
	return nil
}

func short(s string) string {
	if len(s) > 16 {
		return s[:16] + "…"
	}
	return s
}

// countWriter reports how many bytes went through it, at most about ten times a second.
type countWriter struct {
	w        io.Writer
	done     int64
	total    int64
	last     time.Time
	lastDone int64
	rate     float64
	report   func(done, total int64, rate float64)
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.done += int64(n)
	if c.last.IsZero() { // the first write: the page learns that it started, with no speed yet (what an earlier attempt wrote is not speed)
		c.last, c.lastDone = time.Now(), c.done-int64(n)
		c.report(c.done, c.total, 0)
		return n, err
	}
	if now := time.Now(); now.Sub(c.last) > 100*time.Millisecond {
		if dt := now.Sub(c.last).Seconds(); dt > 0 {
			inst := float64(c.done-c.lastDone) / dt
			if c.rate == 0 {
				c.rate = inst
			} else {
				c.rate = 0.9*c.rate + 0.1*inst // a few seconds of memory: the speed that decides how long is left
			}
		}
		c.last, c.lastDone = now, c.done
		c.report(c.done, c.total, c.rate)
	}
	return n, err
}

func rid(system, arch string) string {
	switch system {
	case "windows":
		return "win-" + arch
	case "macos":
		return "osx-" + arch
	}
	return "linux-" + arch
}

// installNuGet downloads the packages that hold the native libtorch of the backend, checks each against its SHA-512 of the manifest, takes
// runtimes/<rid>/native/ from every one, joins the fragments of the big libraries and puts the result beside each .NET service of the plan.
func (r *runner) installNuGet(ctx context.Context, it Item) error {
	key := itemKey(it)
	base := r.opts.NuGetBase
	if base == "" {
		base = defaultNuGetBase
	}
	stage := r.partial(key) + ".unpack"
	_ = os.RemoveAll(stage)
	defer os.RemoveAll(stage)
	nat := "runtimes/" + rid(r.plan.System, r.plan.Arch) + "/native/"
	defer func() { r.file = "" }()
	for i, pk := range it.Packages {
		r.file = pk.ID
		if pk.SHA512 == "" {
			return fmt.Errorf("the manifest has no SHA-512 for %s: an unchecked package is not installed", pk.ID)
		}
		id := strings.ToLower(pk.ID)
		u := fmt.Sprintf("%s/%s/%s/%s.%s.nupkg", strings.TrimRight(base, "/"), id, strings.ToLower(pk.Version), id, strings.ToLower(pk.Version))
		if err := httpsOnly(u); err != nil {
			return err
		}
		file := r.partial(fmt.Sprintf("%s.%d.nupkg", key, i))
		err := r.fetch(ctx, key, u, file, sha512.New(), pk.SHA512, func(b []byte) string { return base64.StdEncoding.EncodeToString(b) }, pk.Size)
		if err == nil {
			r.emit(Progress{Item: key, Phase: PhaseUnpack, Step: StepPackage, Note: pk.ID})
			err = extractPrefix(file, nat, stage)
		}
		var bad hashMismatch
		if err == nil || errors.As(err, &bad) {
			removePart(file)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", pk.ID, err)
		}
	}
	if err := assembleFragments(stage); err != nil {
		return fmt.Errorf("joining the fragments: %w", err)
	}
	var served []string
	for _, other := range r.plan.Items {
		if services[other.ID] && !servicesWithoutTorch[other.ID] {
			served = append(served, other.ID)
		}
	}
	if len(served) == 0 {
		return errors.New("no .NET service in the plan to put libtorch beside")
	}
	for _, id := range served {
		if err := copyTree(stage, filepath.Join(r.plan.Dir, "bin", "services", id), r.placed); err != nil {
			return err
		}
	}
	return nil
}

// extractPrefix unpacks from a nupkg (a zip) only the entries under prefix, into dest, without the prefix.
func extractPrefix(nupkg, prefix, dest string) error {
	zr, err := zip.OpenReader(nupkg)
	if err != nil {
		return fmt.Errorf("not a package: %w", err)
	}
	defer func() { _ = zr.Close() }()
	for _, zf := range zr.File {
		rel, ok := strings.CutPrefix(zf.Name, prefix)
		if !ok || rel == "" || strings.HasSuffix(zf.Name, "/") {
			continue
		}
		target, err := safeJoin(dest, rel)
		if err != nil {
			return err
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		err = writeFile(target, rc, 0o755, int64(zf.UncompressedSize64))
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// copyTree copies the files of src into dst (src stays: several services get the same libraries).
func copyTree(src, dst string, rec *placed) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		rec.add(target)
		return copyFile(p, target)
	})
}

// installModel downloads the files of a model, each checked against the catalog's SHA-256 (fetchModel); one without it is only checked to
// have arrived whole (the size the server declared). A model that needs an account key is left for the Models screen, with a note.
func (r *runner) installModel(ctx context.Context, it Item) (string, error) {
	key := itemKey(it)
	if it.NeedsToken != "" {
		return "needs an account key (" + it.NeedsToken + "): install it from the Models screen once the key is saved", nil
	}
	for _, f := range it.Files {
		if f.Convert != "" {
			return "its file has to be converted after the download: install it from the Models screen", nil
		}
	}
	dest := filepath.Join(r.plan.Dir, filepath.FromSlash(it.Dest))
	defer func() { r.file = "" }()
	for _, f := range it.Files {
		r.file = f.Name
		target, err := safeJoin(dest, f.Name)
		if err != nil {
			return "", err
		}
		if err := httpsOnly(f.URL); err != nil {
			return "", err
		}
		if st, err := os.Stat(target); err == nil && st.Mode().IsRegular() && st.Size() > 0 {
			continue // a file of this model that an earlier run finished (it is only put in place whole): not downloaded again
		}
		if r.adoptMisplaced(it, f.Name, target) {
			continue // an older version put it in models/ whatever its kind: it is moved to its folder, not downloaded again
		}
		want := r.expected(ctx, f)
		if r.fromStore(it, f, want, target) {
			continue // a copy of it is in the local store of models: no download
		}
		part := r.partial(key + "." + f.Name)
		if r.plan.SharedModels != "" { // a model that goes to another disk is downloaded there: the small disk of the install does not have to hold it
			part = filepath.Join(r.plan.SharedModels, ".partial", filepath.Base(part))
			if err := os.MkdirAll(filepath.Dir(part), 0o755); err != nil {
				return "", fmt.Errorf("%s: %w", f.Name, err)
			}
		}
		from := r.mirrorFor(ctx, f.Name, f.URL, want)
		if err := r.fetchModel(ctx, key, from, f, part); err != nil {
			if from == f.URL || ctx.Err() != nil {
				return "", fmt.Errorf("%s: %w", f.Name, err) // the partial file stays: the next attempt picks it up
			}
			// the mirror's copy was not the file (its hash does not match) or broke: its own address
			removePart(part)
			if err := r.fetchModel(ctx, key, f.URL, f, part); err != nil {
				return "", fmt.Errorf("%s: %w", f.Name, err)
			}
		}
		if err := placeFile(part, target, r.placed); err != nil {
			return "", err
		}
		_ = os.Chmod(target, 0o644)
		r.toStore(target, f.Name)
	}
	return "", nil
}

// mirrorFor is the address a model file is downloaded from: the mirror's when it has the file (a quick HEAD says so), its own otherwise. A mirror that is
// down or does not have it costs two seconds, not the retries of a download.
func (r *runner) mirrorFor(ctx context.Context, name, own string, want int64) string {
	base := strings.TrimRight(r.opts.ModelsMirror, "/")
	if base == "" || name != filepath.Base(name) {
		return own
	}
	u := base + "/" + url.PathEscape(name)
	if pu, err := url.Parse(u); err != nil || (pu.Scheme != "http" && pu.Scheme != "https") || pu.Host == "" {
		return own
	}
	pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	// a GET of the first byte, not a HEAD: some servers (Gitea's package registry) do not answer HEAD
	req, err := http.NewRequestWithContext(pctx, http.MethodGet, u, nil)
	if err != nil {
		return own
	}
	req.Header.Set("Range", "bytes=0-0")
	r.authorize(req)
	resp, err := r.client.Do(req)
	if err != nil {
		return own
	}
	resp.Body.Close()
	var size int64
	switch {
	case resp.StatusCode == http.StatusPartialContent:
		_, size, _ = parseContentRange(resp.Header.Get("Content-Range"))
	case resp.StatusCode == http.StatusOK:
		size = resp.ContentLength
	}
	if size <= 0 || (want > 0 && size != want) {
		return own // not there, or not the size the file must have (another version, or cut): its own address
	}
	return u
}

// authorize puts the token of the mirror on a request to the mirror's host, and only to it.
func (r *runner) authorize(req *http.Request) {
	if r.opts.ModelsMirrorToken == "" || r.opts.ModelsMirror == "" {
		return
	}
	if mu, err := url.Parse(r.opts.ModelsMirror); err == nil && mu.Host != "" && mu.Host == req.URL.Host && mu.Scheme == req.URL.Scheme {
		req.Header.Set("Authorization", "token "+r.opts.ModelsMirrorToken)
	}
}

// fromStore puts in target the file of the local store of models, when there is one with that name (and it is not empty): a hard link when the store and
// the install are on the same disk (no space used, no time), a copy when not. It is never edited in place: an install replaces a file whole.
func (r *runner) fromStore(it Item, f ModelFile, want int64, target string) bool {
	name := f.Name
	if r.opts.ModelsDir == "" || name != filepath.Base(name) {
		return false
	}
	src := findInModelsFolder(r.opts.ModelsDir, it.Dest, name) // in the folder of its kind, or loose in the root
	if src == "" {
		return false
	}
	st, err := os.Stat(src)
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 || (want > 0 && st.Size() != want) {
		return false // not there, or not the size it must have (half downloaded, another version): it is downloaded
	}
	if tst, err := os.Stat(target); err == nil && os.SameFile(st, tst) {
		return true // the file of the folder is already the one in the install (a link of an earlier run): there is nothing to put, and removing it first would remove both
	}
	r.emit(Progress{Item: itemKey(it), Phase: PhaseUnpack, Step: StepStore, Note: name}) // the hash of a big model takes a while: said before
	if f.SHA256 != "" {
		if sum, err := fileSHA256(src); err != nil || !strings.EqualFold(sum, f.SHA256) {
			return false
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return false
	}
	_ = os.Remove(target)
	if os.Link(src, target) != nil {
		if copyFile(src, target) != nil {
			_ = os.Remove(target)
			return false
		}
	}
	r.placed.add(target)
	return true
}

// toStore keeps a downloaded model file in the local store (if there is one and it does not have it yet): a link, or a copy across disks. A failure here
// is not one of the install: the store is a convenience.
func (r *runner) toStore(target, name string) {
	if r.opts.ModelsDir == "" || name != filepath.Base(name) || r.opts.ModelsDirUse == ModelsDirRead {
		return // a folder that is only read is never written
	}
	dst := filepath.Join(r.opts.ModelsDir, name)
	tst, terr := os.Stat(target)
	if dst2, err := os.Stat(dst); err == nil {
		if terr == nil && dst2.Size() == tst.Size() {
			return // it has it already
		}
		if r.opts.ModelsDirUse == ModelsDirKeep {
			return // a file of the person's under that name stays as it is
		}
		_ = os.Remove(dst) // what the store had under that name was not this file (it was rejected): the one just downloaded takes its place
	}
	if os.MkdirAll(r.opts.ModelsDir, 0o755) != nil {
		return
	}
	if os.Link(target, dst) != nil && copyFile(target, dst) != nil {
		_ = os.Remove(dst)
	}
}

// adoptMisplaced takes to its folder a file that an older version of the installer left in models/ (it put every model there, whatever its kind: the
// music and video ones were not found). It is moved, unless another model of the plan that lives in models/ needs the same file: then it is copied.
func (r *runner) adoptMisplaced(it Item, name, target string) bool {
	if it.Dest == "" || it.Dest == "models" {
		return false
	}
	legacy := filepath.Join(r.plan.Dir, "models", name)
	st, err := os.Stat(legacy)
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		return false
	}
	shared := false
	for _, other := range r.plan.Items {
		if other.Kind != "model" || other.ID == it.ID || (other.Dest != "" && other.Dest != "models") {
			continue
		}
		for _, f := range other.Files {
			if f.Name == name {
				shared = true
			}
		}
	}
	r.emit(Progress{Item: itemKey(it), Phase: PhaseUnpack, Step: StepMove, Note: name})
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return false
	}
	if shared {
		if copyFile(legacy, target) != nil {
			return false
		}
	} else if err := os.Rename(legacy, target); err != nil {
		if copyFile(legacy, target) != nil {
			return false
		}
		_ = os.Remove(legacy)
	}
	r.placed.add(target)
	return true
}

// fetchPlain is fetch without a hash: it only requires the body to be as long as the server said.
func (r *runner) fetchPlain(ctx context.Context, key, rawURL, dst string) error {
	return r.download(ctx, key, rawURL, dst, nil, 0)
}

// expected is the size a model file must have: the catalog's when it has it, else what its own address says (a HEAD, a few seconds at most). 0 is "not
// known": the copy of the store or the mirror is accepted then, as the catalog itself has nothing to check it against.
func (r *runner) expected(ctx context.Context, f ModelFile) int64 {
	if f.Size > 0 || (r.opts.ModelsDir == "" && r.opts.ModelsMirror == "") {
		return f.Size
	}
	hctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(hctx, http.MethodHead, f.URL, nil)
	if err != nil {
		return 0
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return 0
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength <= 0 {
		return 0
	}
	return resp.ContentLength
}

// fetchModel downloads a model file, checking its SHA-256 when the catalog has one.
func (r *runner) fetchModel(ctx context.Context, key, rawURL string, f ModelFile, dst string) error {
	if f.SHA256 == "" {
		return r.fetchPlain(ctx, key, rawURL, dst)
	}
	h := sha256.New()
	if err := r.download(ctx, key, rawURL, dst, h, f.Size); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, f.SHA256) {
		removePart(dst)
		return hashMismatch{fmt.Sprintf("%s: the SHA-256 is %s, not the %s the catalog says", f.Name, got, f.SHA256)}
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	in, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer in.Close()
	h := sha256.New()
	if _, err := io.Copy(h, in); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
