package folders

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestResolve_TheChoiceBeatsFlagsAndEnvironmentAndTheLockReversesIt(t *testing.T) {
	db := filepath.Join(t.TempDir(), ".orchestrator", "orchestrator.db")
	var c Choice
	c.Set(Models, "/srv/b", "", time.Now())
	c.Set(Media, "/srv/m2", LayoutLinks, time.Now())
	if err := c.Write(db); err != nil {
		t.Fatal(err)
	}
	e := env(map[string]string{"MODELS_DIR": "/srv/a", "MEDIA_DIR": "/srv/m1"})

	r := Resolve(Inputs{DBPath: db, ModelsFlag: "/srv/flag", MediaFlag: "/srv/mflag", Getenv: e})
	if r.Models.Dir != "/srv/b" || r.Models.Source != FromChoice || r.Media.Dir != "/srv/m2" || r.Media.Source != FromChoice {
		t.Fatalf("the choice must win over the flag and the environment: %+v", r)
	}
	if r.Locked {
		t.Fatal("nothing locks the folders")
	}

	for name, in := range map[string]Inputs{
		"flag":     {DBPath: db, ModelsFlag: "/srv/flag", MediaFlag: "/srv/mflag", Getenv: e, LockFlag: true},
		"variable": {DBPath: db, ModelsFlag: "/srv/flag", MediaFlag: "/srv/mflag", Getenv: env(map[string]string{LockEnv: "1", "MODELS_DIR": "/srv/a"})},
	} {
		r := Resolve(in)
		if !r.Locked || r.LockedBy == "" {
			t.Errorf("%s: it must be locked and say by what: %+v", name, r)
		}
		if r.Models.Source != FromFlag || r.Models.Dir != "/srv/flag" {
			t.Errorf("%s: locked, the flag is the folder and the choice is ignored: %+v", name, r.Models)
		}
	}
}

func TestResolve_WithoutAChoiceItIsTheOldOrderAndSaysWhereFromEach(t *testing.T) {
	db := filepath.Join(t.TempDir(), "orchestrator.db")
	cfg := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cfg, "veritmo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "veritmo", "models-dir"), []byte("/from/file\nnot this\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		in     Inputs
		models string
		src    Source
	}{
		{"flag", Inputs{ModelsFlag: "/f", Getenv: env(map[string]string{"MODELS_DIR": "/e"}), ConfigDir: cfg}, "/f", FromFlag},
		{"env", Inputs{Getenv: env(map[string]string{"MODELS_DIR": "/e"}), ConfigDir: cfg}, "/e", FromEnv},
		{"file", Inputs{Getenv: env(nil), ConfigDir: cfg}, "/from/file", FromUserFile},
		{"off ignores the file", Inputs{Getenv: env(map[string]string{"MODELS_DIR": "off"}), ConfigDir: cfg}, "", FromInstall},
		{"nothing", Inputs{Getenv: env(nil)}, "", FromInstall},
	}
	for _, c := range cases {
		c.in.DBPath = db
		r := Resolve(c.in)
		if r.Models.Dir != c.models || r.Models.Source != c.src {
			t.Errorf("%s: got %+v, want %q from %s", c.name, r.Models, c.models, c.src)
		}
	}
	r := Resolve(Inputs{DBPath: db, MediaFlag: "/m", Getenv: env(map[string]string{"MEDIA_DIR": "/menv"})})
	if r.Media.Dir != "/m" || r.Media.Source != FromFlag {
		t.Errorf("media flag: %+v", r.Media)
	}
	r = Resolve(Inputs{DBPath: db, Getenv: env(map[string]string{"MEDIA_DIR": "/menv"})})
	if r.Media.Dir != "/menv" || r.Media.Source != FromEnv {
		t.Errorf("media env: %+v", r.Media)
	}
	r = Resolve(Inputs{DBPath: db, Getenv: env(nil)})
	if r.Media.Dir != "" || r.Media.Source != FromInstall || r.Media.Layout != LayoutInside {
		t.Errorf("media nothing: %+v", r.Media)
	}
}

func TestResolve_WholeProjectsMoveTheProjectsDirectory(t *testing.T) {
	db := filepath.Join(t.TempDir(), "o.db")
	var c Choice
	c.Set(Media, `D:\Mis proyectos`, LayoutWhole, time.Now())
	if err := c.Write(db); err != nil {
		t.Fatal(err)
	}
	r := Resolve(Inputs{DBPath: db, MediaFlag: "/ignored", Getenv: env(nil)})
	if r.ProjectsDir != `D:\Mis proyectos` || r.Media.Layout != LayoutWhole {
		t.Fatalf("a whole layout is the projects directory itself: %+v", r)
	}
}

func TestChoice_ABrokenFileIsIgnoredWithAWarningAndAWriteIsAtomic(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "o.db")
	if err := os.WriteFile(ChoicePath(db), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := Resolve(Inputs{DBPath: db, ModelsFlag: "/f", Getenv: env(nil)})
	if r.Warning == nil || r.Models.Dir != "/f" {
		t.Fatalf("a broken file must not stop the server: %+v", r)
	}
	var c Choice
	c.Set(Models, "/a", "", time.Now())
	c.Set(Models, "/b", "", time.Now())
	if err := c.Write(db); err != nil {
		t.Fatal(err)
	}
	got, err := ReadChoice(db)
	if err != nil || got.Models.Dir != "/b" || got.Previous[Models] != "/a" {
		t.Fatalf("the choice keeps the previous one: %+v %v", got, err)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.Name() != ChoiceFile && e.Name() != "o.db" {
			t.Errorf("a temporary file stayed: %s", e.Name())
		}
	}
}
