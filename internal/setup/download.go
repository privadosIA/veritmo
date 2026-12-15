package setup

// download.go: the download of a file that survives a cut and picks up where it stopped. A model of 12 GB that fails at 11 must not start again.
//
// The file goes to <install folder>/.partial/<name> with a sidecar <name>.meta that says which address it comes from and what the server said
// identifies the file (its ETag or Last-Modified). A later attempt, in the same run after a cut or in another run, asks for the rest with
// `Range: bytes=N-` and `If-Range`: if the file on the server is not the same, the server answers the whole file (200) and the download starts over.
// A partial file with no validator is never resumed: there is nothing that says it is the same file.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultRetries = 5
	maxRetryDelay  = 30 * time.Second
)

// defaultRetryDelay is the wait before the first retry when Options does not say (it doubles each time). A variable so that the tests can make it short.
var defaultRetryDelay = 2 * time.Second

// partMeta is the sidecar of a partial file: the address and what identifies the file on the server.
type partMeta struct {
	URL          string `json:"url"`
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
	Total        int64  `json:"total,omitempty"`
}

func metaPath(dst string) string { return dst + ".meta" }

func readMeta(dst string) (partMeta, bool) {
	var m partMeta
	b, err := os.ReadFile(metaPath(dst))
	if err != nil || json.Unmarshal(b, &m) != nil {
		return partMeta{}, false
	}
	return m, true
}

func writeMeta(dst string, m partMeta) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return os.WriteFile(metaPath(dst), b, 0o644)
}

// removePart deletes a partial file and its sidecar.
func removePart(dst string) {
	_ = os.Remove(dst)
	_ = os.Remove(metaPath(dst))
}

// retryable marks an error that another attempt may not have: the connection, a server that is busy. A refusal (404), a full disk or a hash that does
// not match are not.
type retryable struct{ err error }

func (e retryable) Error() string { return e.err.Error() }
func (e retryable) Unwrap() error { return e.err }

// hashMismatch is a download that arrived whole and is not what the manifest says: the partial file is bad and is removed.
type hashMismatch struct{ msg string }

func (e hashMismatch) Error() string { return e.msg }

// download fetches rawURL into dst, resuming what is already there and trying again after a cut. h, when not nil, ends up holding the hash of the whole
// file, whatever part of it was downloaded in which attempt. It returns nil when the file is complete (the length the server declared).
func (r *runner) download(ctx context.Context, key, rawURL, dst string, h hash.Hash, expectSize int64) error {
	retries, delay := r.opts.Retries, r.opts.RetryDelay
	if retries == 0 {
		retries = defaultRetries
	}
	if delay <= 0 {
		delay = defaultRetryDelay
	}
	for attempt := 0; ; attempt++ {
		err := r.downloadOnce(ctx, key, rawURL, dst, h, expectSize)
		var re retryable
		if err == nil || ctx.Err() != nil || !errors.As(err, &re) || attempt >= retries {
			return err
		}
		wait := delay << attempt
		if wait > maxRetryDelay || wait <= 0 {
			wait = maxRetryDelay
		}
		var done int64
		if st, serr := os.Stat(dst); serr == nil {
			done = st.Size()
		}
		r.emit(Progress{Item: key, Phase: PhaseDownload, Step: StepRetry, Done: done, Note: fmt.Sprintf("connection problem, trying again in %s (attempt %d of %d): %v", wait.Round(time.Second), attempt+1, retries, err)})
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

func (r *runner) downloadOnce(ctx context.Context, key, rawURL, dst string, h hash.Hash, expectSize int64) error {
	var have int64
	if st, err := os.Stat(dst); err == nil {
		have = st.Size()
	}
	meta, hasMeta := readMeta(dst)
	resume := have > 0 && hasMeta && meta.URL == rawURL && (meta.ETag != "" || meta.LastModified != "")
	if have > 0 && !resume {
		removePart(dst) // not the same file, or nothing says it is: start over
		have = 0
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	if resume {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(have, 10)+"-")
		if meta.ETag != "" {
			req.Header.Set("If-Range", meta.ETag)
		} else {
			req.Header.Set("If-Range", meta.LastModified)
		}
	}
	r.authorize(req)
	resp, err := r.client.Do(req)
	if err != nil {
		return retryable{fmt.Errorf("download: %w", err)}
	}
	defer resp.Body.Close()

	var total int64
	appendTo := false
	switch resp.StatusCode {
	case http.StatusPartialContent:
		start, tot, ok := parseContentRange(resp.Header.Get("Content-Range"))
		if !resume || !ok || start != have {
			removePart(dst)
			return retryable{errors.New("the server answered a part that is not the one asked for: starting again")}
		}
		total, appendTo = tot, true
	case http.StatusOK:
		total, have = resp.ContentLength, 0 // the whole file: the server did not take the range, or the file is another one now
	case http.StatusRequestedRangeNotSatisfiable:
		if _, tot, ok := parseContentRange(resp.Header.Get("Content-Range")); resume && ok && tot == have {
			if err := seedHash(h, dst, have); err != nil { // it was complete already
				return err
			}
			_ = os.Remove(metaPath(dst))
			return nil
		}
		removePart(dst)
		return retryable{errors.New("the partial file does not fit the file on the server: starting again")}
	default:
		err := fmt.Errorf("download: %s answered %s", req.URL.Host, resp.Status)
		if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusRequestTimeout {
			return retryable{err}
		}
		return err
	}
	if total <= 0 {
		total = expectSize
	}

	if h != nil {
		h.Reset()
		if appendTo {
			if err := seedHash(h, dst, have); err != nil {
				return err
			}
		}
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if appendTo {
		flags = os.O_WRONLY | os.O_APPEND
	}
	f, err := os.OpenFile(dst, flags, 0o644)
	if err != nil {
		return err
	}
	if !appendTo {
		if err := writeMeta(dst, partMeta{URL: rawURL, ETag: resp.Header.Get("ETag"), LastModified: resp.Header.Get("Last-Modified"), Total: total}); err != nil {
			_ = f.Close()
			return err
		}
	}
	var sink io.Writer = f
	if h != nil {
		sink = io.MultiWriter(f, h)
	}
	cw := &countWriter{w: sink, done: have, total: total, report: func(done, total int64, rate float64) {
		r.emit(Progress{Item: key, Phase: PhaseDownload, Step: StepDownload, Done: done, Total: total, Rate: int64(rate)})
	}}
	n, err := io.Copy(cw, resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		var pe *fs.PathError
		if errors.Is(err, context.Canceled) || errors.As(err, &pe) {
			return fmt.Errorf("download interrupted after %d bytes: %w", have+n, err) // the person stopped it, or the disk: not worth another attempt
		}
		return retryable{fmt.Errorf("download interrupted after %d bytes: %w", have+n, err)}
	}
	if total > 0 && have+n != total {
		return retryable{fmt.Errorf("download incomplete: %d of %d bytes", have+n, total)}
	}
	_ = os.Remove(metaPath(dst))
	return nil
}

// seedHash feeds h with the first n bytes of the file: what an earlier attempt already wrote.
func seedHash(h hash.Hash, path string, n int64) error {
	if h == nil {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.CopyN(h, f, n); err != nil {
		return fmt.Errorf("reading what was already downloaded: %w", err)
	}
	return nil
}

// parseContentRange reads "bytes 100-199/1000" (or "bytes */1000"): where the part starts and how long the whole file is.
func parseContentRange(v string) (start, total int64, ok bool) {
	v = strings.TrimSpace(v)
	if !strings.HasPrefix(v, "bytes ") {
		return 0, 0, false
	}
	spec, size, found := strings.Cut(strings.TrimPrefix(v, "bytes "), "/")
	if !found {
		return 0, 0, false
	}
	total, err := strconv.ParseInt(size, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	if spec == "*" {
		return 0, total, true
	}
	first, _, found := strings.Cut(spec, "-")
	if !found {
		return 0, 0, false
	}
	start, err = strconv.ParseInt(first, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	return start, total, true
}
