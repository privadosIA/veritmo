package models

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type kindListing struct {
	Kind     string `json:"kind"`
	Note     string `json:"note"`
	NoteText *struct {
		ES string `json:"es"`
		EN string `json:"en"`
	} `json:"note_text"`
	Assets []struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

func listKinds(t *testing.T, s *testServer) map[string]kindListing {
	t.Helper()
	rec := call(s.Handler(), "GET", "/api/assets", "")
	var out struct{ Kinds []kindListing }
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	m := map[string]kindListing{}
	for _, k := range out.Kinds {
		m[k.Kind] = k
	}
	return m
}

// The weights of the services (HeartMuLa, DiffRhythm 2, YuE2) are a few files and folders that are no adapter: each one is listed, whole, with its size. They
// showed 0 because the list of music adapters was used for every kind of units.
func TestAssetsList_TheUnitsOfAServiceAreListedWhole(t *testing.T) {
	s := newAssetServer(t)
	hm, _ := FindKind("heartmula")
	dir := s.KindDir(hm)
	for rel, n := range map[string]int{"config.json": 5, "tokenizer.json": 7, "HeartMuLa-oss-3B/model-00001.safetensors": 100, "HeartMuLa-oss-3B/config.json": 3, "HeartCodec-oss/model.safetensors": 50, ".hidden": 9, "x.partial": 9} {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := map[string]int64{}
	for _, a := range listKinds(t, s)["heartmula"].Assets {
		got[a.Name] = a.Size
	}
	want := map[string]int64{"config.json": 5, "tokenizer.json": 7, "HeartMuLa-oss-3B": 103, "HeartCodec-oss": 50}
	if len(got) != len(want) {
		t.Fatalf("heartmula: %v", got)
	}
	for n, sz := range want {
		if got[n] != sz {
			t.Errorf("%s = %d, want %d (%v)", n, got[n], sz, got)
		}
	}
	// the adapters keep their rule: only a .safetensors or a folder with adapter_model.safetensors
	ad, _ := FindKind("adapter")
	if err := os.MkdirAll(filepath.Join(s.KindDir(ad), "not-an-adapter"), 0o755); err != nil {
		t.Fatal(err)
	}
	if n := len(listKinds(t, s)["adapter"].Assets); n != 0 {
		t.Errorf("a folder without adapter_model.safetensors is no adapter: %d", n)
	}
}

// every note of a kind comes in both languages next to the old English one, and the services are not said to run in a container.
func TestAssetsList_TheNotesComeInBothLanguages(t *testing.T) {
	s := newAssetServer(t)
	for kind, k := range listKinds(t, s) {
		if k.Note == "" {
			continue
		}
		if k.NoteText == nil || k.NoteText.ES == "" || k.NoteText.EN != k.Note {
			t.Errorf("%s: %+v", kind, k.NoteText)
		}
		if strings.Contains(strings.ToLower(k.Note), "container") || (k.NoteText != nil && strings.Contains(strings.ToLower(k.NoteText.ES), "contenedor")) {
			t.Errorf("%s runs as a .NET service, not in a container: %q", kind, k.Note)
		}
	}
}
