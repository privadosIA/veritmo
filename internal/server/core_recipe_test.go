package server

import (
	"encoding/json"
	"testing"

	"veritmo/internal/project/config"
	"veritmo/internal/project/pipeline"
	"veritmo/internal/project/recipe"
)

func TestTheRecipeOfAFileGetsTheRealExporterAndTheCatalogHashes(t *testing.T) {
	if pipeline.DatasetExporter == nil {
		t.Fatal("the pipeline has no dataset exporter: a file would carry no dataset entry")
	}
	cfg := &config.Config{Project: "p", Defaults: config.Defaults{SubjectPrompt: "two cats"}, Scenes: []config.Scene{{ID: "s01", Prompt: "dancing", SilenceSeconds: ptrF(2)}}}
	raw, err := pipeline.DatasetExporter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var tuples [][]string
	if err := json.Unmarshal(raw, &tuples); err != nil || len(tuples) != 1 || tuples[0][0] != "s01" {
		t.Errorf("%v %v", err, tuples)
	}
	if recipe.ModelInfo == nil {
		t.Fatal("the recipe has no model information from the catalog")
	}
	for _, e := range catalog {
		if e.LicenceID == "" || len(e.Files) == 0 {
			continue
		}
		name := e.Files[0].Name
		if _, lic := recipe.ModelInfo(name); lic != e.LicenceID {
			t.Errorf("%s: the licence of its file is %q, want %q", name, lic, e.LicenceID)
		}
		return
	}
}

func ptrF(f float64) *float64 { return &f }
