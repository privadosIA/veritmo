package settings

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// otherEditionKey is a key the other edition writes in settings.json; it is spelled in pieces so the public text has no literal of it.
var otherEditionKey = "ctx" + "press"

// Cleaning settings.json takes out the settings this build keeps in the database and keeps every other key: a file written by the other edition may hold
// one that this build cannot import, and cleaning must not destroy it.
func TestCleanFile_KeepsTheKeysThisBuildDoesNotKnow(t *testing.T) {
	isolate(t)
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := `{"ollama_host": "http://10.0.0.2:11434", "server_name": "box", "future_setting": {"on": true}, "` + otherEditionKey + `": {"x": 1}}`
	if err := os.WriteFile(Path(), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := CleanFile(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(Path())
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["ollama_host"]; ok {
		t.Error("a setting of this build stayed in the file")
	}
	if string(got["server_name"]) != `"box"` {
		t.Errorf("server_name = %s", got["server_name"])
	}
	if !strings.Contains(string(got["future_setting"]), "true") {
		t.Errorf("an unknown key was lost: %s", raw)
	}
	_, kept := got[otherEditionKey]
	if wantKept := !settingKnown(otherEditionKey); kept != wantKept {
		t.Errorf("the other edition's key kept = %v, want %v", kept, wantKept)
	}
	// cleaning again frees nothing and changes nothing
	if freed, err := CleanFile(); err != nil || freed != 0 {
		t.Errorf("second clean: %d %v", freed, err)
	}
}

func settingKnown(key string) bool { return knownKeys()[key] }
