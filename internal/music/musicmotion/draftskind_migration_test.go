package musicmotion

import (
	"testing"

	"veritmo/internal/platform/store"
)

func TestDraftsKindMigration_FillsTheKindOfTheDraftsThereAreAndRunsTwice(t *testing.T) {
	reg := store.NewRegistry()
	RegisterStore(reg, Folders{})
	st, err := store.OpenMemory(reg)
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
	// only the last one can be undone: those that came after go first
	for _, id := range []string{"202612251500_mm_film_ratios", "202612131010_mm_part_drafts_kind"} {
		if err := st.Rollback(id); err != nil {
			t.Fatal(err)
		}
	}
	docs := map[string]string{
		"d1": `{"id":"d1","scene":{"piece":"api-mm-a","script_piece":"p1"}}`,
		"d2": `{"id":"d2"}`,
		"d3": `not json`,
	}
	for id, doc := range docs {
		if err := st.DB.Exec("INSERT INTO mm_part_drafts (id, state, doc) VALUES (?, 'ready', ?)", id, doc).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := st.Migrate(); err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		var rows []draftRow
		if err := st.DB.Find(&rows).Error; err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			got[r.ID] = r.Kind
		}
		if got["d1"] != DraftKindScene || got["d2"] != DraftKindPart || got["d3"] != DraftKindPart {
			t.Fatalf("pass %d: %v", i, got)
		}
	}
}
