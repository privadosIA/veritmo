package capability

import "strings"

// KindProgram is what a kind of model needs to run: the binaries (any missing is a missing program) and the feature of /setup/ that installs them. Service
// is a generator that runs as a service (HeartMuLa, DiffRhythm 2): its program is the service, which only the server can look for.
type KindProgram struct {
	Bins    []string
	Feature string
	Service bool
	// Engine is the name of the service when it is not the kind's (the vision models are run by "videovision").
	Engine string
}

// ServiceName is the service that runs the models of the program: its Engine, or the kind when it has none.
func (p KindProgram) ServiceName(kind string) string {
	if p.Engine != "" {
		return p.Engine
	}
	return kind
}

// KindPrograms is the program of each kind of model of the catalog. One list, read by the server (the status of a model here) and by the installer page
// (the status of the models in a folder it is about to use).
var KindPrograms = map[string]KindProgram{
	"model":         {Bins: []string{"sd"}, Feature: "pictures.sd15"},
	"lora":          {Bins: []string{"sd"}, Feature: "pictures.sd15"},
	"video":         {Bins: []string{"sd"}, Feature: "video.animatediff-v3"},
	"music":         {Bins: []string{"ace-lm", "ace-synth"}, Feature: "music.acestep"},
	"adapter":       {Bins: []string{"ace-synth"}, Feature: "music.acestep"},
	"ace-music":     {Bins: []string{"audiocpp_cli"}, Feature: "music.ace-music"},
	"yue2":          {Bins: []string{"audiocpp_cli"}, Feature: "music.yue2"},
	"stable-audio":  {Bins: []string{"audiocpp_cli"}, Feature: "music.stable-audio"},
	"voice":         {Bins: []string{"piper"}, Feature: "video.narration-piper"},
	"transcription": {Bins: []string{"whisper-cli"}, Feature: "lyrics.whisper"},
	"separation":    {Bins: []string{"demucs"}, Feature: "lyrics.demucs"},
	"gesture":       {Bins: []string{"kmd-generate"}, Feature: "motion.gestures"},
	"heartmula":     {Service: true, Feature: "music.heartmula-3b"},
	"diffrhythm2":   {Service: true, Feature: "music.diffrhythm2"},
	// both models of vision are served by the .NET vision service (on the processor); the age check is the feature that brings it
	"vision": {Service: true, Engine: "videovision", Feature: "pictures.age-check"},
}

// ModelPrograms are the models whose program is not the one of their kind: Ideogram 4.6 and the 14B of motion control run on the second build of sd
// (bin/sd-ideogram), built on the machine, so a plain sd does not make them work.
var ModelPrograms = map[string]KindProgram{
	"image-edit-ideogram-4-6-q4":            {Bins: []string{"sd-ideogram"}, Feature: "retouch.ideogram-4-6-q4"},
	"image-edit-ideogram-4-6-q8":            {Bins: []string{"sd-ideogram"}, Feature: "retouch.ideogram-4-6-q8"},
	"video-wan-vace-fun-14b-motion-control": {Bins: []string{"sd-ideogram"}, Feature: "video.wan-vace-fun-14b-motion-control"},
}

// NeedsAgeJudge are the models that only run with a local model that checks the age of what is uploaded: without it the tool refuses.
var NeedsAgeJudge = map[string]bool{"video-wan-vace-fun-14b-motion-control": true}

// ProgramOf is the program a model needs: its own when it has one, else its kind's with the feature of the table row that is the model's (each model of a
// kind is a feature of its own on the installer page).
func ProgramOf(modelID, kind string, t Table) (KindProgram, bool) {
	p, ok := ModelPrograms[modelID]
	if !ok {
		if p, ok = KindPrograms[kind]; !ok {
			return KindProgram{}, false
		}
		if row := RowOf(t, modelID); row != nil && row.ID != "" {
			p.Feature = row.ID
		}
	}
	return p, true
}

// MissingAgeJudge is the reason of a model that needs somebody to check the age and there is nobody.
func MissingAgeJudge() FitReason {
	return FitReason{Code: ReasonAgeJudge, Severity: SevBlocks, Text: Text{
		ES: "falta un modelo local que compruebe la edad de lo que subes: sin él, esta herramienta se niega a trabajar",
		EN: "there is no local model to check the age of what you upload: without it this tool refuses to work"}}
}

// CPUOnlyKinds run on the processor by design: no video memory to check, and known all the same.
var CPUOnlyKinds = map[string]bool{"voice": true, "transcription": true, "separation": true, "vision": true}

// MissingProgram is the reason of a model whose program is not installed: which one and the feature of the installer page that brings it.
// The feature is named by its title (the table's), never by its id; the id stays in the detail (setup_feature) for a link.
func MissingProgram(programs []string, feature string, t Table) FitReason {
	list := strings.Join(programs, ", ")
	name := Text{ES: feature, EN: feature} // a feature that is in no table is named as it is
	for _, r := range t {
		if r.ID == feature && r.Title.ES != "" && r.Title.EN != "" {
			name = r.Title
			break
		}
	}
	return FitReason{Code: ReasonMissingProgram, Severity: SevBlocks, Text: Text{
		ES: "falta el programa que lo usa (" + list + "): se instala desde el instalador (función «" + name.ES + "»)",
		EN: "the program that uses it is missing (" + list + "): install it from the installer (feature “" + name.EN + "”)"},
		Detail: map[string]any{"program": list, "programs": programs, "setup_feature": feature}}
}

// IncompleteFiles is the reason of a package with files that are missing, empty or of another size than the catalog's.
func IncompleteFiles(files []string) FitReason {
	return FitReason{Code: ReasonIncompleteFile, Severity: SevBlocks, Text: Text{
		ES: "paquete incompleto, faltan o pesan distinto: " + strings.Join(files, ", "),
		EN: "incomplete package, missing or of another size: " + strings.Join(files, ", ")}, Detail: map[string]any{"files": files}}
}
