package setup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"veritmo/internal/components"
)

// DefaultRepo is where the components releases are published.
const DefaultRepo = "privadosIA/veritmo"

var lockLine = regexp.MustCompile(`^(components-[0-9]{4}\.[0-9]{2}\.[0-9]+) ([0-9a-f]{64})$`)

// ParseLock reads components.lock: the tag of the components release this version of Veritmo was tested with and the SHA-256 of its
// components.json (scripts/lock-components.sh writes it). ok is false when no release is recorded yet.
func ParseLock(text string) (tag, sum string, ok bool) {
	for _, line := range strings.Split(text, "\n") {
		if m := lockLine.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			return m[1], m[2], true
		}
	}
	return "", "", false
}

// LoadRelease reads the components.lock at lockPath, downloads the components.json of that release and refuses it unless its SHA-256 is the one
// the lock records. base replaces https://github.com/<repo>/releases/download for a mirror or a test.
func LoadRelease(ctx context.Context, client *http.Client, lockPath, repo, base string) (components.Manifest, string, error) {
	b, err := os.ReadFile(lockPath)
	if err != nil {
		return components.Manifest{}, "", fmt.Errorf("no components.lock next to this program (%w): it comes with a release of Veritmo", err)
	}
	tag, want, ok := ParseLock(string(b))
	if !ok {
		return components.Manifest{}, "", errors.New("components.lock records no components release yet")
	}
	if repo == "" {
		repo = DefaultRepo
	}
	if base == "" {
		base = "https://github.com/" + repo + "/releases/download"
	}
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	url := strings.TrimRight(base, "/") + "/" + tag + "/components.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return components.Manifest{}, "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return components.Manifest{}, "", fmt.Errorf("cannot download components.json of %s: %w", tag, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return components.Manifest{}, "", fmt.Errorf("cannot download components.json of %s: %s", tag, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return components.Manifest{}, "", err
	}
	got := sha256.Sum256(data)
	if hex.EncodeToString(got[:]) != want {
		return components.Manifest{}, "", fmt.Errorf("the components.json of %s does not match the hash in components.lock: it is not the manifest this version was tested with", tag)
	}
	return parseRelease(data, tag)
}

// LoadBundledManifest reads the components.json that a release archive carries (`components/components.json` next to the program). When components.lock
// records a components release, that file must be exactly its manifest (the same SHA-256 the lock holds): an archive whose manifest is another is
// refused. When the lock records none (a trial archive made before a release exists) the file stands as it is: it came in the archive with the program.
func LoadBundledManifest(lockPath, manifestPath string) (components.Manifest, string, error) {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return components.Manifest{}, "", err
	}
	if b, err := os.ReadFile(lockPath); err == nil {
		if tag, want, ok := ParseLock(string(b)); ok {
			got := sha256.Sum256(data)
			if hex.EncodeToString(got[:]) != want {
				return components.Manifest{}, "", fmt.Errorf("the components.json that comes with this archive is not the manifest of %s that components.lock names", tag)
			}
		}
	}
	return parseRelease(data, manifestPath)
}

// LoadManifestFile reads a components.json from a file (the --manifest option: an offline install or a manifest being tried).
func LoadManifestFile(path string) (components.Manifest, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return components.Manifest{}, "", err
	}
	return parseRelease(data, path)
}

func parseRelease(data []byte, label string) (components.Manifest, string, error) {
	m, err := components.Parse(data)
	if err != nil {
		return components.Manifest{}, "", err
	}
	if err := components.Validate(m, components.Release); err != nil {
		return components.Manifest{}, "", fmt.Errorf("%s is not a complete manifest of a release: %w", label, err)
	}
	return m, label, nil
}
