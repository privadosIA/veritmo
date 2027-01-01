package agecheck

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"veritmo/internal/platform/agegate"
	"veritmo/internal/platform/settings"
	"veritmo/internal/platform/store"
	"veritmo/internal/project/recipe"
)

// drawn writes a picture whose recipe says it was drawn from refs, and gives its hash.
func drawn(t *testing.T, path, kind string, shade uint8, refs ...string) string {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 4, 4))
	img.Pix[0] = shade
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if kind != "" {
		r := recipe.Recipe{Kind: kind}
		for _, ref := range refs {
			r.References = append(r.References, recipe.Reference{Role: "init", SHA256: ref})
		}
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if err := recipe.WritePNG(path, map[string]string{recipe.KeyRecipe: string(data)}); err != nil {
			t.Fatal(err)
		}
	}
	sha, err := agegate.SumFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha
}

// What the projects had drawn from text is own; what was drawn from a picture that is not, what has no recipe and what a person uploaded are not.
func TestBackfillKeepsAsOwnOnlyWhatWasDrawnFromText(t *testing.T) {
	projects := t.TempDir()
	at := func(p string) string { return filepath.Join(projects, p) }
	text := drawn(t, at("a/out/1.png"), "picture", 1)
	fromText := drawn(t, at("a/cache/2.png"), "picture", 2, text)
	twice := drawn(t, at("b/out/3.png"), "picture", 3, fromText)
	upload := drawn(t, at("b/sources/up.png"), "picture", 4) // a source is not read, whatever it says
	fromUpload := drawn(t, at("b/out/5.png"), "picture", 5, upload)
	plain := drawn(t, at("b/out/6.png"), "", 6)
	// with a media directory the folders of a project are links into it
	media := t.TempDir()
	linked := drawn(t, filepath.Join(media, "c", "out", "7.png"), "picture", 7)
	if err := os.MkdirAll(at("c"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(media, "c", "out"), at("c/out")); err != nil {
		t.Fatal(err)
	}

	reg := store.NewRegistry()
	RegisterStore(reg, projects)
	st, err := store.Open(filepath.Join(t.TempDir(), "o.db"), settings.Database{}, reg)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RunImports(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	records := agegate.NewStore(st)
	for name, c := range map[string]struct {
		sha string
		own bool
	}{"from text": {text, true}, "from own": {fromText, true}, "twice removed": {twice, true}, "a source": {upload, false},
		"from a source": {fromUpload, false}, "no recipe": {plain, false}, "behind a link": {linked, true}} {
		r, ok, err := records.Get(c.sha)
		if err != nil || ok != c.own || ok && r.Verdict != agegate.Own {
			t.Errorf("%s: kept=%v %+v err=%v", name, ok, r, err)
		}
	}
}
