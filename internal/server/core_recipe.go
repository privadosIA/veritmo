package server

// core_recipe.go: what the program that has the importer gives the recipe a file carries (change embed-generation-recipe).

import (
	"veritmo/internal/project/config"
	"veritmo/internal/project/importer"
	"veritmo/internal/project/pipeline"
)

// The dataset entry a file carries is what `veritmo export` writes for its scene; the pipeline cannot import the exporter, so it is given here.
func init() {
	pipeline.DatasetExporter = func(cfg *config.Config) ([]byte, error) {
		d, err := importer.ExportDataset(cfg)
		if err != nil {
			return nil, err
		}
		return d.JSON, nil
	}
}
