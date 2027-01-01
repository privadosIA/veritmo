package setup

// folderchoice.go: «Dónde guardar» in the install (spec setup-wizard, headless-install): the folder of the models and the folder of what is made, chosen once, with
// the room of each disk measured and the same checks as the panel (internal/platform/folders). What is chosen is written at the end as the choice of the
// install, so the server uses it from its first start and the panel can change it later.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"veritmo/internal/capability"
	"veritmo/internal/platform/folders"
	"veritmo/internal/platform/machine"
)

// ModelsDirHome is the use of a folder of models in which the models of the install live (models/ becomes a link to it). The older uses, "read" and
// "keep", are the "models I already have": the folder is read, and "keep" also keeps there what is downloaded.
const ModelsDirHome = "home"

// FolderChecks are the verdicts the plan carries for the two folders.
type FolderChecks struct {
	Models *folders.Verdict `json:"models,omitempty"`
	Media  *folders.Verdict `json:"media,omitempty"`
	// ModelsSummary is what the models that are in the chosen folder of models do on this machine («38 models: 25 ready, 6 tight, …») with the detail; absent
	// when the folder holds none. It is a warning, never a block.
	ModelsSummary *capability.Summary `json:"models_summary,omitempty"`
}

// normalizeFolders turns what the page or the command line asked for into the choices the plan reads: a folder of "home" is where the models live (the
// shared folder of the older command line), a "keep" or a "read" is the older folder of models the person has.
func normalizeFolders(c *Choices) {
	c.ModelsDir = strings.TrimSpace(c.ModelsDir)
	c.MediaDir = strings.TrimSpace(c.MediaDir)
	switch c.ModelsDirUse {
	case ModelsDirHome:
		if c.ModelsDir != "" {
			if abs, err := filepath.Abs(c.ModelsDir); err == nil {
				c.SharedModels = abs
			}
			c.ModelsDir, c.ModelsDirKeep = "", false
		}
	case ModelsDirKeep:
		c.ModelsDirKeep = true
	case ModelsDirRead:
		c.ModelsDirKeep = false
	}
	if c.MediaDir != "" {
		if abs, err := filepath.Abs(c.MediaDir); err == nil {
			c.MediaDir = abs
		}
	}
}

func textOf(msg string) capability.Text { return capability.Text{ES: msg, EN: msg} }

// folderText says a refusal or a warning of the check of a folder in the two languages, by its code (the English message of the check stays the English text, and
// the page never shows English to somebody who reads Spanish).
func folderText(pr folders.Problem) capability.Text {
	d := pr.Detail
	if d == nil {
		d = &folders.Detail{}
	}
	n := d.Count
	ex := strings.Join(d.Examples, ", ")
	if ex != "" && n > len(d.Examples) {
		ex += "…"
	}
	size := func(b int64) string { return strconv.FormatFloat(float64(b)/float64(1<<30), 'f', 1, 64) + " GB" }
	t := func(es, enText string) capability.Text {
		if enText == "" {
			enText = pr.Message
		}
		return capability.Text{ES: es, EN: enText}
	}
	switch pr.Code {
	case folders.CodeNotAbsolute:
		return t("Tiene que ser una ruta completa (empieza por / o por la letra de la unidad), no una relativa.", "It has to be a full path (it starts with / or the drive letter), not a relative one.")
	case folders.CodeRoot:
		return t("No puede ser la raíz de un disco: elige una carpeta, por ejemplo «Veritmo».", "It cannot be the root of a disk: pick a folder, for instance “Veritmo”.")
	case folders.CodeSystem:
		return t("Esa carpeta es del sistema o de las que usas a diario (Documentos, Escritorio…). Elige otra o una subcarpeta nueva.", "That folder belongs to the system or is one you use every day (Documents, Desktop…). Pick another one, or a new subfolder.")
	case folders.CodeNested:
		return t("Los modelos y lo que generas necesitan carpetas distintas, una no puede estar dentro de la otra (ni ser la misma).", "The models and what you make need folders of their own: one cannot be inside the other (or the same).")
	case folders.CodeProgram:
		return t("Esa carpeta es de los programas de Veritmo (la instalación, el ejecutable, la base de datos o los ajustes): ahí no.", "That folder is Veritmo's own (the install, the executable, the database or the settings): not there.")
	case folders.CodeNotWritable:
		return t("No tengo permiso para escribir ahí. Elige otra carpeta u otro disco.", "I am not allowed to write there. Pick another folder or disk.")
	case folders.CodeNoRoom:
		return t(fmt.Sprintf("No cabe: hacen falta %s y hay %s libres.", size(d.NeededBytes), size(d.FreeBytes)), fmt.Sprintf("It does not fit: %s needed and %s free.", size(d.NeededBytes), size(d.FreeBytes)))
	case folders.CodeNotMounted:
		return t("Esa carpeta es de un disco o de una red que ahora no está montada (¿el NAS apagado?). No la tomo por una carpeta vacía: móntala y vuelve a mirar.", "That folder is on a disk or a network share that is not mounted now (is the NAS off?). I do not take it for an empty folder: mount it and look again.")
	case folders.CodeNoLinks:
		return t("Este sistema no puede hacer el enlace que necesita la carpeta models/.", "This system cannot make the link that models/ needs.")
	case folders.CodeNotFound:
		return t("Esa carpeta no existe.", "That folder does not exist.")
	case folders.CodeNotAFolder:
		return t("Eso es un fichero, no una carpeta.", "That is a file, not a folder.")
	case folders.CodeSame:
		return t("Esa ya es la carpeta que se usa ahora.", "That is the folder in use already.")
	case folders.CodeInUseBy:
		return t("Otra instalación usa esta carpeta (o no se puede saber quién): las dos escribirían en ella.", "Another install uses this folder (or who cannot be known): both would write in it.")
	case folders.CodeForeign:
		return t(fmt.Sprintf("La carpeta tiene %d ficheros que no son modelos ni proyectos de Veritmo (%s). Se quedan donde están; acéptalo para seguir.", n, ex), fmt.Sprintf("The folder has %d files that are neither models nor projects of Veritmo (%s). They stay where they are; accept to go on.", n, ex))
	case folders.CodeMissingProj:
		return t(fmt.Sprintf("Faltan %d proyectos que la base de datos conoce (%s): se quedan donde estaban.", n, ex), fmt.Sprintf("%d projects that the database knows are not there (%s): they stay where they were.", n, ex))
	case folders.CodeCreatedSince:
		return t(fmt.Sprintf("Desde el cambio se ha hecho o modificado algo (%s) que la carpeta a la que vuelves no tiene como está ahora.", ex), fmt.Sprintf("Something was made or changed since the change (%s) that the folder you go back to does not have as it is now.", ex))
	case folders.CodeReferences:
		return t(fmt.Sprintf("Hay %d ficheros o filas que nombran la carpeta vieja con su ruta (%s): borrarla los rompería.", n, ex), fmt.Sprintf("%d files or rows name the old folder by its path (%s): deleting it would break them.", n, ex))
	case folders.CodeNotVisible:
		return t("El contenedor no ve esa carpeta: solo ve las que están montadas dentro de él. Monta una carpeta del anfitrión ahí.", "The container does not see that folder: it only sees the ones mounted into it. Mount a folder of the host there.")
	case folders.CodeContainerDisk:
		return t("Esa carpeta está en el disco propio del contenedor: se iría con él si lo borras. Se puede seguir; lo recomendable es montar una carpeta del anfitrión dentro.", "That folder is on the container's own disk: it goes with the container if it is deleted. You can go on; mounting a folder of the host into it is the recommended way.")
	case folders.CodeNoAnswer:
		return t("Esa carpeta no contesta a tiempo. Si es de red, mira si está encendida y vuelve a probar.", "That folder does not answer in time. If it is a network folder, check it is on and try again.")
	case folders.CodeConflicts:
		return t(fmt.Sprintf("%d ficheros de esa carpeta tienen el nombre de uno que se copia pero otro contenido (%s). No se sobrescribe nada salvo que lo aceptes; el que estaba se guarda al lado.", n, ex), fmt.Sprintf("%d files of that folder have the name of a file to copy and other content (%s). Nothing is overwritten unless you accept it; the one that was there is kept beside it.", n, ex))
	case folders.CodeNotCopied:
		return t(fmt.Sprintf("%d enlaces no llevan a ninguna parte y no se copian (%s).", n, ex), fmt.Sprintf("%d links lead nowhere and are not copied (%s).", n, ex))
	case folders.CodeUnreadable:
		return t(fmt.Sprintf("%d ficheros no se pueden leer, así que no se pueden copiar (%s): arregla sus permisos o sácalos.", n, ex), fmt.Sprintf("%d files cannot be read, so they cannot be copied (%s): fix their permissions or take them out.", n, ex))
	}
	return textOf(pr.Message)
}

// foldersPlan checks the folders the person chose to keep things in and adds what the page shows: the room of each disk, whether they share one, and what
// stops the install (a folder that cannot be used) or has to be accepted (a warning).
func (s *Server) foldersPlan(p *Plan, c Choices, accept []string) {
	if c.MediaDir == "" && !(c.ModelsDirUse == ModelsDirHome && c.SharedModels != "") {
		return
	}
	programs := min(max(p.ProgramBytes, 0), p.NeededBytes)
	env := folders.DefaultEnv(p.Dir, "")
	env.Need = func(role folders.Role, _ string) (int64, int64) {
		if role == folders.Models {
			return p.NeededBytes - programs, 0
		}
		return 0, 0
	}
	if s.d.FreeDisk != nil {
		env.Free = s.d.FreeDisk
	}
	checks := &FolderChecks{}
	add := func(role folders.Role, v folders.Verdict) {
		if role == folders.Models {
			checks.Models = &v
		} else {
			checks.Media = &v
		}
		for _, pr := range v.Problems {
			p.Blockers = append(p.Blockers, Problem{Code: "folder-" + pr.Code, Text: folderText(pr)})
		}
		for _, w := range v.Warnings {
			if !acceptedCode(accept, w.Code) {
				p.Blockers = append(p.Blockers, Problem{Code: "folder-warning-" + w.Code, Text: folderText(w)})
			}
		}
		if v.SameDisk {
			p.SameDisk = true
		}
	}
	if c.ModelsDirUse == ModelsDirHome && c.SharedModels != "" {
		add(folders.Models, folders.Check(env, folders.Request{Role: folders.Models, Dir: c.SharedModels, Mode: folders.Copy, Also: c.MediaDir}))
	}
	if c.MediaDir != "" {
		p.MediaDir = c.MediaDir
		if s.d.FreeDisk != nil {
			p.MediaFreeBytes, _, _ = s.d.FreeDisk(c.MediaDir)
		}
		req := folders.Request{Role: folders.Media, Dir: c.MediaDir, Mode: folders.Copy}
		if c.ModelsDirUse == ModelsDirHome && c.SharedModels != "" {
			req.Also, req.AlsoNeeded = c.SharedModels, p.NeededBytes-programs
		}
		add(folders.Media, folders.Check(env, req))
	}
	p.FolderChecks = checks
}

func acceptedCode(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// prepareFolders makes the folders the install will use before anything is downloaded: the folder of the models, with models/ a link to it.
func prepareFolders(p Plan) error {
	if p.MediaDir != "" {
		if err := os.MkdirAll(p.MediaDir, 0o755); err != nil {
			return err
		}
	}
	if p.SharedModels == "" {
		return nil
	}
	if err := os.MkdirAll(p.SharedModels, 0o755); err != nil {
		return err
	}
	return LinkSharedModels(p.Dir, p.SharedModels)
}

// recordFolderChoice writes what was chosen as the choice of the install, next to its database. A folder that was not chosen is left as it was.
func recordFolderChoice(p Plan) error {
	if p.MediaDir == "" && p.SharedModels == "" {
		return nil
	}
	db := filepath.Join(p.Dir, ".orchestrator", "orchestrator.db")
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		return err
	}
	ch, _ := folders.ReadChoice(db)
	now := time.Now()
	changed := false
	// a folder that is the one already chosen is left as it is (its date, its history): the models folder of an install that is added to is read from the link
	// models/ already makes, and writing it again would be a change where there is none
	if p.SharedModels != "" && !(ch.Models != nil && sameDir(ch.Models.Dir, p.SharedModels)) {
		ch.Set(folders.Models, p.SharedModels, "", now)
		changed = true
	}
	if p.MediaDir != "" && !(ch.Media != nil && sameDir(ch.Media.Dir, p.MediaDir) && ch.Media.Layout == folders.LayoutLinks) {
		ch.Set(folders.Media, p.MediaDir, folders.LayoutLinks, now)
		changed = true
	}
	if !changed {
		return nil
	}
	return ch.Write(db)
}

type foldersCheckRequest struct {
	Role       folders.Role `json:"role"`
	Dir        string       `json:"dir"`
	InstallDir string       `json:"install_dir"`
	// NeededBytes is what goes in the folder (the page takes it from the plan); Also is the other folder being chosen and AlsoNeeded what it will hold.
	NeededBytes int64  `json:"needed_bytes"`
	Also        string `json:"also"`
	AlsoNeeded  int64  `json:"also_needed"`
}

// POST /setup/api/folders/check: whether a folder would do, changing nothing (the same answer as POST /api/folders/check of the panel).
func (s *Server) handleFoldersCheck(w http.ResponseWriter, r *http.Request) {
	var req foldersCheckRequest
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !req.Role.Valid() || strings.TrimSpace(req.Dir) == "" {
		apiError(w, http.StatusUnprocessableEntity, "role (models or media) and dir are required")
		return
	}
	install := req.InstallDir
	if install == "" {
		install = DefaultInstallDir()
	}
	env := folders.DefaultEnv(install, "")
	env.Need = func(role folders.Role, _ string) (int64, int64) {
		if role == req.Role {
			return req.NeededBytes, 0
		}
		return 0, 0
	}
	if s.d.FreeDisk != nil {
		env.Free = s.d.FreeDisk
	}
	v := folders.Check(env, folders.Request{Role: req.Role, Dir: req.Dir, Mode: folders.Copy, Also: req.Also, AlsoNeeded: req.AlsoNeeded})
	writeJSON(w, http.StatusOK, v)
}

// modelsSummaryPlan says what the models of the chosen folder of models do on this machine. A program that the install will bring (the features chosen) or
// that is already installed is not missing; one that is neither is, and the feature of this page that brings it is named.
func (s *Server) modelsSummaryPlan(p *Plan, c Choices, m machine.Machine) {
	dir := c.SharedModels
	if dir == "" {
		dir = c.ModelsDir
	}
	if dir == "" {
		return
	}
	f := InspectFound(dir, s.d.Catalog, nil, foundBudget)
	if f == nil || (len(f.Items) == 0 && len(f.Incomplete) == 0 && f.OthersCount == 0) {
		return
	}
	rec, _ := LoadRecord(c.Dir)
	installed := func(comp string) bool {
		for k := range rec.Items {
			if parts := strings.Split(k, "/"); len(parts) >= 2 && parts[1] == comp && !IsModelKey(k) {
				return true
			}
		}
		return false
	}
	chosen := map[string]bool{}
	for _, id := range c.Features {
		chosen[id] = true
	}
	models := map[string]Model{}
	for _, mo := range s.d.Catalog {
		models[mo.ID] = mo
	}
	var items []capability.SummaryItem
	add := func(fm FoundModel, incomplete bool) {
		mo, ok := models[fm.ID]
		if !ok {
			return
		}
		fit := capability.Assess(capability.Needs{VRAMMB: mo.VRAMMB, MinRAMGB: mo.MinRAMGB, RAMAdvised: mo.MinRAMAdvised, CPUOnly: capability.CPUOnlyKinds[mo.Kind]}, capability.RowOf(s.d.Table, mo.ID), m, s.d.Table)
		var extra []capability.FitReason
		if kp, ok := capability.ProgramOf(mo.ID, mo.Kind, s.d.Table); ok && !chosen[kp.Feature] {
			var missing []string
			if comps := featureComponents[kp.Feature]; len(comps) > 0 {
				for _, comp := range comps {
					if !installed(comp) {
						missing = append(missing, comp)
					}
				}
			} else {
				// a program the page does not bring in a download but builds on the machine (sd-ideogram): it is there or it is not
				for _, b := range kp.Bins {
					if !binInstalled(c.Dir, b) {
						missing = append(missing, b)
					}
				}
			}
			if len(missing) > 0 {
				extra = append(extra, capability.MissingProgram(missing, kp.Feature, s.d.Table))
			}
		}
		if incomplete {
			extra = append(extra, capability.IncompleteFiles(fm.Missing))
		}
		items = append(items, capability.SummaryItem{ID: fm.ID, Name: fm.Name, NameEN: fm.NameEN, Fit: capability.Merge(fit, extra...)})
	}
	for _, fm := range f.Items {
		add(fm, false)
	}
	for _, fm := range f.Incomplete {
		add(fm, true)
	}
	sum := capability.Summarize(items, f.OthersCount)
	if p.FolderChecks == nil {
		p.FolderChecks = &FolderChecks{}
	}
	p.FolderChecks.ModelsSummary = &sum
}

// foundBudget is how long reading the folder of models may take for the summary: a folder that does not answer must not hold the plan back.
const foundBudget = 3 * time.Second

// binInstalled says the program is in the bin/ of the install.
func binInstalled(dir, name string) bool {
	for _, n := range []string{name, name + ".exe"} {
		if st, err := os.Stat(filepath.Join(dir, "bin", n)); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}
