package workspace

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"

	"veritmo/internal/platform/machine"
)

const (
	fakeMachineFile = "../../capability/testdata/machine-8gb-nvidia.json"
	goldenReport    = "../../capability/testdata/report-8gb-nvidia.json"
)

// GET /api/machine gives the same report as `veritmo machine --json` (cmd/veritmo), whose output is the golden file.
func TestMachine_TheAPIAnswersWhatTheCLIPrints(t *testing.T) {
	b, err := os.ReadFile(fakeMachineFile)
	if err != nil {
		t.Fatal(err)
	}
	var m machine.Machine
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	// Read the golden file first: the test server changes the working directory.
	golden, err := os.ReadFile(goldenReport)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := newProjectsServer(t)
	s.Overrides.Machine = func(context.Context) machine.Machine { return m }

	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/machine", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var got, want any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(golden, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the API differs from %s:\n%s", goldenReport, rec.Body.String())
	}
}

func TestMachine_DeviceQuery(t *testing.T) {
	s, _ := newProjectsServer(t)
	s.Overrides.Machine = func(context.Context) machine.Machine {
		return machine.Machine{OS: "linux", RAMMB: 32768, GPUs: []machine.GPU{}}
	}
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/machine?device=cpu", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("cpu: %d %s", rec.Code, rec.Body.String())
	}
	var rep struct {
		Device  struct{ Resolved string }
		CPUNote *struct{ EN string } `json:"cpu_note"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil || rep.Device.Resolved != "cpu" || rep.CPUNote == nil {
		t.Fatalf("%v %+v", err, rep)
	}
	for _, bad := range []string{"gpu:3", "tpu"} {
		if rec := doJSON(t, s.Handler(), http.MethodGet, "/api/machine?device="+bad, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("device=%s: status %d, want 400", bad, rec.Code)
		}
	}
}

func TestMachine_ATierThatRestsOnVulkanSaysSo(t *testing.T) {
	s, _ := newProjectsServer(t)
	vram := 16384
	s.Overrides.Machine = func(context.Context) machine.Machine {
		return machine.Machine{OS: "linux", RAMMB: 32768, Vulkan: true,
			GPUs: []machine.GPU{{Vendor: machine.VendorAMD, Name: "AMD", VRAMMB: &vram, Backend: machine.BackendVulkan, Experimental: true}}}
	}
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/machine", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var rep struct {
		Tier struct {
			Level        int
			Experimental bool `json:"experimental"`
			Invite       struct{ EN string }
			Headline     struct{ EN string }
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Tier.Level != 4 || !rep.Tier.Experimental || rep.Tier.Invite.EN == "" || !strings.Contains(rep.Tier.Headline.EN, "experimental: Vulkan untested on your card") {
		t.Fatalf("%+v", rep.Tier)
	}
}

// With no device asked for, the report is for the device the install the server runs in was made for (design D6 of setup-choose-backend).
func TestMachine_TheDefaultDeviceIsTheOneOfTheInstall(t *testing.T) {
	s, _ := newProjectsServer(t)
	vram := 8192
	s.Overrides.Machine = func(context.Context) machine.Machine {
		return machine.Machine{OS: "linux", RAMMB: 32768, Vulkan: true,
			GPUs: []machine.GPU{{Vendor: machine.VendorNVIDIA, Name: "RTX", VRAMMB: &vram, Backend: machine.BackendCUDA}}}
	}
	dir, err := os.Getwd() // the test server runs in its own folder: that is "the folder of the install"
	if err != nil {
		t.Fatal(err)
	}
	record := func(content string) {
		t.Helper()
		if content == "" {
			os.Remove(dir + "/" + InstallRecordFile)
			return
		}
		if err := os.WriteFile(dir+"/"+InstallRecordFile, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	get := func(query string) (requested, resolved, backend string) {
		t.Helper()
		rec := doJSON(t, s.Handler(), http.MethodGet, "/api/machine"+query, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body.String())
		}
		var rep struct {
			Device struct{ Requested, Resolved, Backend string }
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
			t.Fatal(err)
		}
		return rep.Device.Requested, rep.Device.Resolved, rep.Device.Backend
	}

	record("")
	if rq, rs, _ := get(""); rq != "auto" || rs != "gpu:0" {
		t.Errorf("no record: %q %q", rq, rs)
	}
	record(`{"version":1,"items":{},"device":"cpu"}`)
	if rq, rs, _ := get(""); rq != "cpu" || rs != "cpu" {
		t.Errorf("an install made for the CPU: %q %q", rq, rs)
	}
	if rq, rs, _ := get("?device=auto"); rq != "auto" || rs != "gpu:0" {
		t.Errorf("a device asked for wins: %q %q", rq, rs)
	}
	record(`{"version":1,"items":{},"backend":"vulkan"}`)
	if rq, _, bk := get(""); rq != "auto" || bk != "vulkan" {
		t.Errorf("Vulkan on the first card: %q %q", rq, bk)
	}
	record(`{"version":1,"items":{}}`) // a record from before the choice
	if rq, rs, bk := get(""); rq != "auto" || rs != "gpu:0" || bk != "" {
		t.Errorf("an old record is automatic: %q %q %q", rq, rs, bk)
	}
	record("not json")
	if rq, _, _ := get(""); rq != "auto" {
		t.Errorf("an unreadable record is automatic: %q", rq)
	}
}
