//go:build !private

package settingsdb

import (
	"testing"
	"time"

	"veritmo/internal/platform/settings"
	"veritmo/internal/platform/store"
)

// A row of the settings table and a key of the key store that the public build has no setting for (the private edition's) are left as they are by Load, Save
// and SyncKeys: a database opens in both editions without losing them.
func TestSource_ARowAndAKeyOfAnotherEditionSurviveLoadAndSave(t *testing.T) {
	src, st := open(t)
	other := "ctx" + "press"
	if err := st.DB.Create(&Setting{Key: other, Value: store.Text(`{"enabled":true,"url":"http://127.0.0.1:8080"}`), UpdatedAt: time.Now()}).Error; err != nil {
		t.Fatal(err)
	}
	if err := settings.SetKey(other, "other-edition-token"); err != nil {
		t.Fatal(err)
	}
	f, err := src.Load()
	if err != nil {
		t.Fatal(err)
	}
	f.OllamaHost, f.ReviewDrafts = "http://changed:11434", true
	if err := src.Save(f); err != nil {
		t.Fatal(err)
	}
	f.OllamaHost, f.ReviewDrafts = "", false // a setting that is gone is deleted, the other edition's row is not
	if err := src.Save(f); err != nil {
		t.Fatal(err)
	}
	var row Setting
	if err := st.DB.Where("setting_key = ?", other).First(&row).Error; err != nil {
		t.Fatalf("the row is gone: %v", err)
	}
	if got := string(row.Value); got != `{"enabled":true,"url":"http://127.0.0.1:8080"}` {
		t.Errorf("the row changed: %s", got)
	}
	if settings.Key(other) != "other-edition-token" {
		t.Error("the key is gone")
	}
}
