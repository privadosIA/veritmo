package components

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Fragment is what the packaging of one archive records about it (scripts/package-component.sh writes it next to the archive): the
// entry of the source manifest it belongs to, the file name and its hash and size. The last job of the workflow reads them all.
type Fragment struct {
	ID      string `json:"id"`
	System  string `json:"system"`
	Arch    string `json:"arch"`
	Variant string `json:"variant"`
	File    string `json:"file"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
}

func (f Fragment) key() string { return strings.Join([]string{f.ID, f.System, f.Arch, f.Variant}, "/") }

// ReadFragments reads every *.fragment.json of a folder (the artifacts of the jobs, downloaded side by side).
func ReadFragments(dir string) ([]Fragment, error) {
	var paths []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".fragment.json") {
			paths = append(paths, p)
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("components: %w", err)
	}
	sort.Strings(paths)
	var out []Fragment
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("components: %w", err)
		}
		var f Fragment
		if err := json.Unmarshal(b, &f); err != nil {
			return nil, fmt.Errorf("components: %s: %w", p, err)
		}
		out = append(out, f)
	}
	return out, nil
}

// Assemble makes the manifest of a release from the source manifest and the archives that were built: every entry of origin
// "built" gets the URL of its asset in the release, its SHA-256 and its size, from the fragment of its archive. An entry with no
// archive, or an archive with no entry, is an error: what is published is exactly what the manifest says. The result is validated
// as a release manifest.
func Assemble(src Manifest, frags []Fragment, release, repo string) (Manifest, error) {
	if repo == "" || !strings.Contains(repo, "/") {
		return Manifest{}, fmt.Errorf("components: the repository %q is not owner/name", repo)
	}
	return AssembleAt(src, frags, release, fmt.Sprintf("https://github.com/%s/releases/download/%s", repo, release))
}

// AssembleAt is Assemble with the address the archives are served from (no trailing slash): the release of a repository on GitHub, or, to try a
// build before it is published, a folder served from this machine (http://127.0.0.1:8765).
func AssembleAt(src Manifest, frags []Fragment, release, base string) (Manifest, error) {
	base = strings.TrimRight(base, "/")
	byKey := map[string]Fragment{}
	var errs []string
	for _, f := range frags {
		if _, dup := byKey[f.key()]; dup {
			errs = append(errs, fmt.Sprintf("%s: two archives were built", f.key()))
		}
		byKey[f.key()] = f
	}
	out := Manifest{Release: release}
	used := map[string]bool{}
	for _, e := range src.Components {
		if e.Origin == OriginBuilt {
			f, ok := byKey[e.Key()]
			if !ok {
				errs = append(errs, fmt.Sprintf("%s: no archive was built", e.Key()))
			} else {
				used[e.Key()] = true
				e.URL = base + "/" + f.File
				e.SHA256, e.Size = f.SHA256, f.Size
			}
		}
		out.Components = append(out.Components, e)
	}
	for k := range byKey {
		if !used[k] {
			errs = append(errs, fmt.Sprintf("%s: an archive was built that the manifest does not describe", k))
		}
	}
	if len(errs) > 0 {
		sort.Strings(errs)
		return Manifest{}, fmt.Errorf("components: %s", strings.Join(errs, "; "))
	}
	if err := Validate(out, Release); err != nil {
		return Manifest{}, err
	}
	return out, nil
}

// VerifyUpstream downloads every entry of origin "upstream" and compares its SHA-256 with the manifest's: a program of another project
// that changed, or went away, is named and the release is not published. Nothing is stored.
func VerifyUpstream(ctx context.Context, m Manifest, client *http.Client) error {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Minute}
	}
	var upstream []Entry
	for _, e := range m.Components {
		if e.Origin == OriginUpstream {
			upstream = append(upstream, e)
		}
	}
	// a few downloads at a time: the pinned programs add up to several GB
	results := make([]string, len(upstream))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, e := range upstream {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			got, err := hashURL(ctx, client, e.URL)
			switch {
			case err != nil:
				results[i] = fmt.Sprintf("%s: %v", e.Key(), err)
			case got != e.SHA256:
				results[i] = fmt.Sprintf("%s: upstream file changed: the manifest has %s and %s gives %s", e.Key(), e.SHA256, e.URL, got)
			}
		}()
	}
	wg.Wait()
	var errs []string
	for _, r := range results {
		if r != "" {
			errs = append(errs, r)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("components: %s", strings.Join(errs, "; "))
	}
	return nil
}

func hashURL(ctx context.Context, client *http.Client, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s answered %s", url, resp.Status)
	}
	h := sha256.New()
	if _, err := io.Copy(h, resp.Body); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
