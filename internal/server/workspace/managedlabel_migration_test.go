package workspace

import (
	"testing"
)

func TestManagedLabelMigration_FillsTheLabelOfTheRecordsThereAreAndRunsTwice(t *testing.T) {
	st, err := openMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if missing, err := st.CheckSchema(); err != nil || len(missing) > 0 {
		t.Fatalf("the models have what the migrations do not create: %v %v", missing, err)
	}
	// (only the last one can be undone: the ones after it go first)
	if err := st.Rollback("202612281500_runs_error_code"); err != nil {
		t.Fatal(err)
	}
	if err := st.Rollback("202612211200_project_versions_reason_64"); err != nil {
		t.Fatal(err)
	}
	if err := st.Rollback("202612171000_projects_has_story"); err != nil {
		t.Fatal(err)
	}
	if err := st.Rollback("202612161300_scene_templates"); err != nil {
		t.Fatal(err)
	}
	if err := st.Rollback("202612161200_model_hashes"); err != nil {
		t.Fatal(err)
	}
	if err := st.Rollback("202612141200_projects_song_source"); err != nil {
		t.Fatal(err)
	}
	if err := st.Rollback("202612131020_managed_records_label"); err != nil {
		t.Fatal(err)
	}
	docs := map[string]string{
		"gen-1":   `{"id":"gen-1","kind":"generation","request":{"prompt":"a  red\nfox   runs"}}`,
		"video-1": `{"id":"video-1","kind":"video_edit","request":{"instruction":"make it slower"}}`,
		"gen-2":   `{"id":"gen-2","kind":"generation","request":{}}`,
	}
	for id, doc := range docs {
		if err := st.DB.Exec("INSERT INTO managed_records (id, kind, doc) VALUES (?, 'generation', ?)", id, doc).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := st.Migrate(); err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		var rows []ManagedRow
		if err := st.DB.Find(&rows).Error; err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			got[r.ID] = r.Label
		}
		if got["gen-1"] != "a red fox runs" || got["video-1"] != "make it slower" || got["gen-2"] != "" {
			t.Fatalf("pass %d: %v", i, got)
		}
	}
}
