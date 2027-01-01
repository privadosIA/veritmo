package setup

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T) string {
	t.Helper()
	return installFolder(t, map[string]string{
		"bin/sd":                    "engine-engine",
		"bin/services/h/a.dll":      "dll",
		"models/sd15.safetensors":   "model-model-model",
		"models/my-own.safetensors": "mine-mine", // in models/, not installed by the setup
		"projects/demo/scenes.yaml": "project: demo",
		"start-veritmo.sh":          "#!/bin/sh",
	}, map[string][]string{
		"archive/sd/cuda": {"bin/sd"},
		"archive/h/mngd":  {"bin/services/h/a.dll"},
		"model/sd-1-5/":   {"models/sd15.safetensors"},
	})
}

func group(in Installed, id string) InstalledGroup {
	for _, g := range in.Groups {
		if g.ID == id {
			return g
		}
	}
	return InstalledGroup{}
}

func TestInspectGroupsWhatIsInstalledAndNeverListsWhatWasThereBefore(t *testing.T) {
	dir := fixture(t)
	in := InspectInstall(dir, func(k string) string {
		if k == "model/sd-1-5/" {
			return "Stable Diffusion 1.5"
		}
		return ""
	})
	if !in.Installed || in.Mode != "native" {
		t.Fatalf("%+v", in)
	}
	progs, models, data := group(in, "programs"), group(in, "models"), group(in, "data")
	if len(progs.Items) != 2 || progs.Items[0].Name != "h (mngd)" || progs.Items[1].Name != "sd (cuda)" {
		t.Errorf("programs: %+v", progs.Items)
	}
	if len(models.Items) != 1 || models.Items[0].Name != "Stable Diffusion 1.5" || models.SizeBytes != int64(len("model-model-model")) {
		t.Errorf("models: %+v", models)
	}
	var paths []string
	for _, d := range data.Items {
		paths = append(paths, d.Path)
	}
	if len(data.Items) != 1 || paths[0] != "projects" {
		t.Errorf("the data is the person's project: a model nobody recorded is not data, it stays and is listed apart: %v", paths)
	}
	if in.TotalBytes != progs.SizeBytes+models.SizeBytes+data.SizeBytes {
		t.Errorf("total: %d", in.TotalBytes)
	}
}

func TestInspectOfAFolderThatIsNotAnInstall(t *testing.T) {
	if in := InspectInstall(t.TempDir(), nil); in.Installed || len(in.Groups) != 0 {
		t.Errorf("%+v", in)
	}
	docker := t.TempDir()
	_ = os.WriteFile(filepath.Join(docker, ".env"), []byte("X=1"), 0o644)
	_ = os.WriteFile(filepath.Join(docker, "compose.yaml"), []byte("services: {}"), 0o644)
	if in := InspectInstall(docker, nil); in.Installed || in.Mode != "docker" {
		t.Errorf("a Compose stack is said to be Docker: %+v", in)
	}
	var ue UninstallError
	if _, err := PlanUninstall(docker, UninstallRequest{Mode: ModeAll}); !errors.As(err, &ue) || ue.Code != CodeDocker {
		t.Errorf("docker: %v", err)
	}
	if _, err := PlanUninstall(t.TempDir(), UninstallRequest{Mode: ModeAll}); !errors.As(err, &ue) || ue.Code != CodeNoRecord {
		t.Errorf("no record: %v", err)
	}
}

func TestKeepProgramsPlansOnlyTheModelsAndDoesNotStopTheServer(t *testing.T) {
	dir := fixture(t)
	p, err := PlanUninstall(dir, UninstallRequest{Mode: ModeKeepPrograms})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 || p.Items[0] != "model/sd-1-5/" || p.StopsServer || p.Everything || p.DataDeleted {
		t.Errorf("%+v", p)
	}
	if len(p.Data) != 1 {
		t.Errorf("the data is listed so the screen can say it stays: %+v", p.Data)
	}
	if !exists(dir, "models/sd15.safetensors") {
		t.Error("a plan touches nothing")
	}
	res, err := ExecuteUninstall(context.Background(), dir, p, false)
	if err != nil || res.RemovedFiles != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if exists(dir, "models/sd15.safetensors") || !exists(dir, "bin/sd") || !exists(dir, "models/my-own.safetensors") || !exists(dir, "projects/demo/scenes.yaml") {
		t.Error("only the model went: programs, libraries and the person's files stay")
	}
	if _, err := PlanUninstall(dir, UninstallRequest{Mode: ModeKeepPrograms}); err == nil {
		t.Error("with no model left there is nothing to remove")
	}
}

func TestEveryModeIsCheckedAndDataNeedsAll(t *testing.T) {
	dir := fixture(t)
	var ue UninstallError
	for name, req := range map[string]UninstallRequest{
		"a mode that does not exist":  {Mode: "wipe"},
		"custom without keys":         {Mode: ModeCustom},
		"data with keep-programs":     {Mode: ModeKeepPrograms, WithData: true},
		"a key that is not installed": {Mode: ModeCustom, Keys: []string{"model/nope/"}},
	} {
		if _, err := PlanUninstall(dir, req); !errors.As(err, &ue) || ue.Code != CodeInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	custom, err := PlanUninstall(dir, UninstallRequest{Mode: ModeCustom, Keys: []string{"archive/sd/cuda"}})
	if err != nil || !custom.StopsServer || custom.Everything {
		t.Errorf("a program stops the server: %+v %v", custom, err)
	}
}

func TestAllWithDataDeletesTheDataOnlyWhenAsked(t *testing.T) {
	dir := fixture(t)
	keep, err := PlanUninstall(dir, UninstallRequest{Mode: ModeAll})
	if err != nil || !keep.Everything || !keep.StopsServer || keep.DataDeleted {
		t.Fatalf("%+v %v", keep, err)
	}
	withData, err := PlanUninstall(dir, UninstallRequest{Mode: ModeAll, WithData: true})
	if err != nil || !withData.DataDeleted {
		t.Fatalf("%+v %v", withData, err)
	}
	if keep.PlanID == withData.PlanID {
		t.Error("the id names the plan: deleting the data is another plan")
	}
	if _, err := ExecuteUninstall(context.Background(), dir, keep, false); err != nil {
		t.Fatal(err)
	}
	if exists(dir, "bin/sd") || exists(dir, "start-veritmo.sh") || !exists(dir, "projects/demo/scenes.yaml") || !exists(dir, "models/my-own.safetensors") {
		t.Error("everything of the install went and the person's data stayed")
	}
}

func TestThePlanIdChangesWhenTheFolderChanges(t *testing.T) {
	dir := fixture(t)
	a, _ := PlanUninstall(dir, UninstallRequest{Mode: ModeAll})
	b, _ := PlanUninstall(dir, UninstallRequest{Mode: ModeAll})
	if a.PlanID != b.PlanID {
		t.Error("the same folder, the same plan")
	}
	if err := os.WriteFile(filepath.Join(dir, "projects/new.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, _ := PlanUninstall(dir, UninstallRequest{Mode: ModeAll}); c.PlanID == a.PlanID {
		t.Error("a new file of the person's changes what the plan says")
	}
}

func TestConfirmOKAcceptsTheWordInEitherLanguage(t *testing.T) {
	for _, s := range []string{"delete my data", "  Delete   My Data ", "borrar mis datos"} {
		if !ConfirmOK(s) {
			t.Errorf("%q", s)
		}
	}
	for _, s := range []string{"", "yes", "delete", "borrar"} {
		if ConfirmOK(s) {
			t.Errorf("%q", s)
		}
	}
}

func TestTheHelperRemovesAndLeavesItsResult(t *testing.T) {
	dir := fixture(t)
	job := filepath.Join(t.TempDir(), "job.json")
	b, _ := json.Marshal(UninstallJob{Dir: dir, Request: UninstallRequest{Mode: ModeAll}, ServerPID: 0})
	if err := os.WriteFile(job, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RunUninstallJob(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	if exists(dir, "bin/sd") || !exists(dir, "projects/demo/scenes.yaml") {
		t.Error("the helper removed the install and kept the data")
	}
	if _, err := os.Stat(job); err == nil {
		t.Error("the job file is consumed")
	}
	var res UninstallResult
	rb, err := os.ReadFile(ResultFile())
	if err != nil || json.Unmarshal(rb, &res) != nil || res.Error != "" || res.RemovedFiles == 0 || res.Mode != ModeAll {
		t.Errorf("the result: %s %v", rb, err)
	}
}
