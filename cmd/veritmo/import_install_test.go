package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/project/installplan"
)

func TestInstallPlan_AsksTheLicenceAndChecksTheHash(t *testing.T) {
	const body = "weights of a model"
	sum := sha256.Sum256([]byte(body))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
	defer srv.Close()
	plan := func(sha string) installplan.Plan {
		return installplan.Plan{Fits: true, Licences: []installplan.LicenceNeed{{ID: "lic-1", Items: []string{"Model"}}},
			Install: []installplan.Item{{Kind: installplan.KindModel, Action: installplan.ActionInstall, ID: "m", Name: "Model", Licence: "lic-1",
				Files: []installplan.File{{Name: "video/m.gguf", URL: srv.URL + "/m.gguf", SHA256: sha, Size: int64(len(body))}}}}}
	}
	run := func(dir, input, sha string, yes bool) (int, string) {
		var out, errb bytes.Buffer
		code := installPlan(context.Background(), plan(sha), dir, yes, strings.NewReader(input), &out, &errb)
		return code, out.String() + errb.String()
	}

	// --yes does not accept a licence: the item is skipped and nothing is downloaded
	dir := t.TempDir()
	if code, out := run(dir, "\n", hex.EncodeToString(sum[:]), true); code != 0 || !strings.Contains(out, "licence") {
		t.Fatalf("yes: %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "video", "m.gguf")); err == nil {
		t.Fatal("a model went in without its licence being accepted")
	}
	// typing the licence id accepts it
	if code, out := run(dir, "lic-1\n", hex.EncodeToString(sum[:]), true); code != 0 {
		t.Fatalf("accepted: %d %s", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "video", "m.gguf")); string(b) != body {
		t.Fatalf("file = %q", b)
	}
	// a wrong hash stops the install and keeps nothing
	dir = t.TempDir()
	if code, out := run(dir, "lic-1\n", strings.Repeat("a", 64), true); code != 1 || !strings.Contains(out, "hash") {
		t.Fatalf("wrong hash: %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "video", "m.gguf")); err == nil {
		t.Fatal("a file with the wrong hash was kept")
	}
	// without --yes the person is asked first, and "no" installs nothing
	dir = t.TempDir()
	if code, out := run(dir, "n\n", hex.EncodeToString(sum[:]), false); code != 0 || !strings.Contains(out, "nothing installed") {
		t.Fatalf("no: %d %s", code, out)
	}
}

func TestInstallPlan_ARefusalWhenItDoesNotFit(t *testing.T) {
	var out, errb bytes.Buffer
	p := installplan.Plan{Fits: false, Install: []installplan.Item{{Name: "x", Kind: installplan.KindModel}}}
	if code := installPlan(context.Background(), p, t.TempDir(), true, strings.NewReader(""), &out, &errb); code != 1 || !strings.Contains(errb.String(), "fit") {
		t.Fatalf("%d %s", code, errb.String())
	}
}
