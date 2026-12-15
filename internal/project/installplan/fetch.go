package installplan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// ErrHashMismatch says a downloaded file is not the one the plan expected: it was deleted.
var ErrHashMismatch = errors.New("the downloaded file is not the one expected (its hash differs)")

// Fetch downloads one file of the plan to dst, checking it: the format is a safe one, an address outside the catalog points to an allowed host (also after a
// redirect), the size stays within max (0: no bound) and the content has the SHA-256 the plan expects (or, for Hugging Face without one, the hash it
// publishes). A file that does not match is deleted and ErrHashMismatch is returned: nothing partial is left. token, when not empty, is sent as a bearer
// token to the host of the address only.
func Fetch(ctx context.Context, client *http.Client, f File, outside bool, allowed []string, dst, token string, max int64) error {
	if UnsafeFormat(f.Name) || (outside && UnsafeFormat(f.URL)) {
		return fmt.Errorf("%s: a pickled format is never installed", f.Name)
	}
	u, err := url.Parse(f.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("%s: not a web address", f.Name)
	}
	if outside && !HostAllowed(u.Hostname(), allowed) {
		return fmt.Errorf("%s: %s is not an allowed host", f.Name, u.Hostname())
	}
	if client == nil {
		client = http.DefaultClient
	}
	c := *client
	home := u.Hostname()
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 8 {
			return errors.New("too many redirects")
		}
		if outside && !HostAllowed(req.URL.Hostname(), allowed) && !HostAllowed(req.URL.Hostname(), cdnOf(home)) {
			return fmt.Errorf("redirected to %s, which is not an allowed host", req.URL.Hostname())
		}
		req.Header.Del("Authorization") // the key goes to the host it was set for, not to wherever it redirects
		return nil
	}
	want := strings.ToLower(f.SHA256)
	if want == "" && isHuggingFace(home) {
		want = HostHash(ctx, &c, f.URL, token)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: the host answered %s", f.Name, resp.Status)
	}
	if max > 0 && resp.ContentLength > max {
		return fmt.Errorf("%s: it is %d bytes, over the %d allowed", f.Name, resp.ContentLength, max)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	h := sha256.New()
	var body io.Reader = resp.Body
	if max > 0 {
		body = io.LimitReader(body, max+1)
	}
	n, err := io.Copy(io.MultiWriter(out, h), body)
	cerr := out.Close()
	if err == nil {
		err = cerr
	}
	if err == nil && max > 0 && n > max {
		err = fmt.Errorf("%s: it is larger than the %d bytes allowed", f.Name, max)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if want != "" && got != want {
		_ = os.Remove(tmp)
		return fmt.Errorf("%s: %w (got %s, expected %s)", f.Name, ErrHashMismatch, got[:12], want[:12])
	}
	return os.Rename(tmp, dst)
}

// cdnOf are the hosts a download of the given host may be redirected to: Hugging Face serves the files from its own content hosts.
func cdnOf(host string) []string {
	if isHuggingFace(host) {
		return []string{"huggingface.co", "hf.co", "cloudfront.net"}
	}
	return nil
}

// HostHash asks Hugging Face for the SHA-256 of a file it stores in LFS (the X-Linked-Etag of the address); empty when it does not say.
func HostHash(ctx context.Context, c *http.Client, raw, token string) string {
	cc := *c
	cc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, raw, nil)
	if err != nil {
		return ""
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := cc.Do(req)
	if err != nil {
		return ""
	}
	_ = resp.Body.Close()
	etag := strings.ToLower(strings.Trim(resp.Header.Get("X-Linked-Etag"), `"W/ `))
	if len(etag) == 64 {
		if _, err := hex.DecodeString(etag); err == nil {
			return etag
		}
	}
	return ""
}
