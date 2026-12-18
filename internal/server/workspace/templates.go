package workspace

// templates.go: an opened file kept as a template and applied to a project (change import-every-generator, design D7). A template is the scene the import
// made with its prompt, negative prompt and input pictures left to fill; the rest (the LoRAs, the render settings, the model the project would need) is
// fixed. The prompt presets keep only a prompt and a negative, so they do not fit: a template has its own table, scene_templates, and the scene is added
// to the project's definition as any other change of it (validated as a save is, versioned, comments kept).

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"gorm.io/gorm"

	"veritmo/internal/platform/store"
	"veritmo/internal/project/comfyimport"
	"veritmo/internal/project/config"
	"veritmo/internal/project/installplan"
	"veritmo/internal/project/modelindex"
	"veritmo/internal/server/api"
)

// TemplateRow is a template as the database keeps it: its name and the document that holds the scene.
type TemplateRow struct {
	ID        string `gorm:"primaryKey;size:64"`
	Name      string `gorm:"size:128"`
	Source    string `gorm:"size:16"`
	Kind      string `gorm:"size:16"`
	CreatedAt time.Time
	Doc       store.Text
}

// TableName is the table of the templates.
func (TemplateRow) TableName() string { return "scene_templates" }

func templatesMigration() *store.Migration {
	return &store.Migration{
		ID: "202612161300_scene_templates",
		Migrate: func(tx *gorm.DB) error {
			if tx.Migrator().HasTable("scene_templates") {
				return nil
			}
			return tx.Table("scene_templates").Migrator().CreateTable(&TemplateRow{})
		},
		Rollback: func(tx *gorm.DB) error { return tx.Migrator().DropTable("scene_templates") },
	}
}

// templateInput is a picture the template asks for when it is applied.
type templateInput struct {
	// Role is init_image, first_frame, last_frame, reference, input_video or input_pictures (see comfyimport.Role*).
	Role string `json:"role"`
	// Name is the file the original workflow used: only a hint of what to give.
	Name string `json:"name,omitempty"`
}

// sceneTemplate is the document of a template.
type sceneTemplate struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Source string `json:"source"`
	Kind   string `json:"kind"`
	// Mode is the output mode the scene was made for (images or video).
	Mode string `json:"mode"`
	// Scene is the scene as the import made it: its prompt and negative prompt are the template's suggestion for the fields to fill.
	Scene config.Scene `json:"scene"`
	// Defaults are the project settings the scene was made with (the model, the sampler, the steps, the size): they are fixed and copied to a project on request.
	Defaults config.Defaults `json:"defaults"`
	Inputs   []templateInput `json:"inputs,omitempty"`
	Models   []templateModel `json:"models,omitempty"`
}

type templateModel struct {
	Role string `json:"role"`
	File string `json:"file"`
}

// templateView is a template as the list shows it.
type templateView struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Source    string          `json:"source"`
	Kind      string          `json:"kind"`
	Mode      string          `json:"mode"`
	Model     string          `json:"model,omitempty"`
	Fields    templateFields  `json:"fields"`
	Inputs    []templateInput `json:"inputs,omitempty"`
	LoRAs     []string        `json:"loras,omitempty"`
	CreatedAt string          `json:"created_at"`
}

// templateFields are what the person fills when the template is applied.
type templateFields struct {
	Prompt         string `json:"prompt"`
	NegativePrompt string `json:"negative_prompt"`
}

func viewOfTemplate(r TemplateRow) (templateView, sceneTemplate, error) {
	var t sceneTemplate
	if err := json.Unmarshal([]byte(r.Doc), &t); err != nil {
		return templateView{}, t, err
	}
	v := templateView{ID: r.ID, Name: r.Name, Source: r.Source, Kind: r.Kind, Mode: t.Mode, Model: t.Defaults.Model, Inputs: t.Inputs,
		Fields: templateFields{Prompt: t.Scene.Prompt, NegativePrompt: t.Scene.NegativePrompt}, CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339)}
	for _, l := range t.Scene.LoRAs {
		v.LoRAs = append(v.LoRAs, l.File)
	}
	return v, t, nil
}

var slugOut = regexp.MustCompile(`[^a-z0-9]+`)

// templateID is the id a name gives: lowercase letters, digits and hyphens.
func templateID(name string) string {
	id := strings.Trim(slugOut.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(id) > 48 {
		id = strings.Trim(id[:48], "-")
	}
	return id
}

// POST /api/templates  {from_import: <the answer of POST /api/import/file>, name, replace?}
func (h *Handler) handleTemplateCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FromImport struct {
			Source string           `json:"source"`
			Kind   string           `json:"kind"`
			Again  string           `json:"again"`
			Inputs []templateInput  `json:"inputs"`
			Models []map[string]any `json:"models"`
		} `json:"from_import"`
		Name    string `json:"name"`
		Replace bool   `json:"replace"`
	}
	if !api.DecodeJSONLimited(w, r, &req, api.MaxConfigBody) {
		return
	}
	id := templateID(req.Name)
	if id == "" || len(req.Name) > 128 {
		api.Refuse(w, "name the template with letters or digits (at most 128 characters)")
		return
	}
	if strings.TrimSpace(req.FromImport.Again) == "" {
		api.Refuse(w, "from_import needs the `again` of an opened file: the answer of POST /api/import/file")
		return
	}
	cfg, err := config.LoadBytes([]byte(req.FromImport.Again))
	if err != nil || len(cfg.Scenes) == 0 {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "the opened file has no scene to keep")
		return
	}
	t := sceneTemplate{ID: id, Name: strings.TrimSpace(req.Name), Source: req.FromImport.Source, Kind: req.FromImport.Kind, Mode: string(cfg.Output.Mode),
		Scene: cfg.Scenes[0], Defaults: cfg.Defaults, Inputs: req.FromImport.Inputs}
	t.Scene.ID = ""
	for _, m := range req.FromImport.Models {
		role, _ := m["role"].(string)
		file, _ := m["file"].(string)
		if file != "" {
			t.Models = append(t.Models, templateModel{Role: role, File: file})
		}
	}
	doc, err := json.Marshal(t)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	row := TemplateRow{ID: id, Name: t.Name, Source: t.Source, Kind: t.Kind, CreatedAt: time.Now().UTC(), Doc: store.Text(doc)}
	db := h.cfg.Store.DB
	var have int64
	db.Model(&TemplateRow{}).Where("id = ?", id).Count(&have)
	switch {
	case have > 0 && !req.Replace:
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("there is a template called %q: send replace to change it", id))
		return
	case have > 0:
		if err := db.Save(&row).Error; err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
	default:
		if err := db.Create(&row).Error; err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
	}
	v, _, _ := viewOfTemplate(row)
	api.WriteJSON(w, http.StatusCreated, v)
}

// GET /api/templates
func (h *Handler) handleTemplateList(w http.ResponseWriter, r *http.Request) {
	var rows []TemplateRow
	if err := h.cfg.Store.DB.Order("created_at DESC, id").Find(&rows).Error; err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	items := make([]templateView, 0, len(rows))
	for _, row := range rows {
		if v, _, err := viewOfTemplate(row); err == nil {
			items = append(items, v)
		}
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

// DELETE /api/templates/{id}
func (h *Handler) handleTemplateDelete(w http.ResponseWriter, r *http.Request) {
	res := h.cfg.Store.DB.Where("id = ?", r.PathValue("id")).Delete(&TemplateRow{})
	switch {
	case res.Error != nil:
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, res.Error.Error())
	case res.RowsAffected == 0:
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "no such template")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) templateOf(id string) (TemplateRow, sceneTemplate, bool) {
	var row TemplateRow
	if err := h.cfg.Store.DB.Where("id = ?", id).Take(&row).Error; err != nil {
		return row, sceneTemplate{}, false
	}
	_, t, err := viewOfTemplate(row)
	return row, t, err == nil
}

// inputField is the scene field a role of input goes to; ok is false for the roles a scene has no single field for.
func inputField(s *config.Scene, role string) (*string, bool) {
	switch role {
	case comfyimport.RoleInitImage:
		return &s.InitImage, true
	case comfyimport.RoleFirstFrame:
		return &s.Image, true
	case comfyimport.RoleLastFrame:
		return &s.EndImage, true
	case comfyimport.RoleInputVideo:
		return &s.Clip, true
	}
	return nil, false
}

// POST /api/projects/{id}/scenes/from-template
//
//	{template, values: {prompt?, negative_prompt?, seed?, inputs?: {<role>: <file of the project's sources>}}, scene_id?, with_defaults?}
func (h *Handler) handleSceneFromTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := h.RequireProject(w, r)
	if !ok {
		return
	}
	var req struct {
		Template string `json:"template"`
		Values   struct {
			Prompt         *string           `json:"prompt"`
			NegativePrompt *string           `json:"negative_prompt"`
			Seed           *int              `json:"seed"`
			Inputs         map[string]string `json:"inputs"`
		} `json:"values"`
		SceneID      string `json:"scene_id"`
		WithDefaults bool   `json:"with_defaults"`
	}
	if !api.DecodeJSONLimited(w, r, &req, api.MaxConfigBody) {
		return
	}
	_, t, found := h.templateOf(req.Template)
	if !found {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("no template %q", req.Template))
		return
	}
	h.resolveTemplatePaths(&t)
	sc := t.Scene
	if req.Values.Prompt != nil {
		sc.Prompt = *req.Values.Prompt
	}
	if req.Values.NegativePrompt != nil {
		sc.NegativePrompt = *req.Values.NegativePrompt
	}
	if req.Values.Seed != nil {
		sc.Seed = req.Values.Seed
	}
	var missing, skipped []string
	for _, in := range t.Inputs {
		field, supported := inputField(&sc, in.Role)
		if !supported {
			skipped = append(skipped, in.Role)
			continue
		}
		file := strings.TrimSpace(req.Values.Inputs[in.Role])
		if file == "" {
			missing = append(missing, in.Role)
			continue
		}
		*field = file
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation,
			fmt.Sprintf("the template asks for these pictures (files of the project's sources): %s", strings.Join(missing, ", ")))
		return
	}

	old, err := h.ProjectDefinition(id)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	cur, err := config.LoadBytes(old)
	if err != nil {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "the definition of the project is not valid, so a scene cannot be added to it")
		return
	}
	used := map[string]bool{}
	for _, s := range cur.Scenes {
		used[s.ID] = true
	}
	sc.ID = strings.TrimSpace(req.SceneID)
	if sc.ID == "" {
		for n := len(cur.Scenes) + 1; ; n++ {
			if sc.ID = fmt.Sprintf("%s-%d", t.ID, n); !used[sc.ID] {
				break
			}
		}
	}
	if used[sc.ID] {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("the project already has a scene %q", sc.ID))
		return
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(old, &doc); err != nil || doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "the definition of the project is not valid, so a scene cannot be added to it")
		return
	}
	root := doc.Content[0]
	scenes := mappingValue(root, "scenes")
	if scenes == nil || scenes.Kind != yaml.SequenceNode {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "the project has no scenes list: it is not a project that takes scenes")
		return
	}
	// a scene of a project that narrates is silent when the template had no voice: a template of a picture says nothing
	if cur.Output.Mode != config.ModeImages && sc.TTSText == "" && sc.SilenceSeconds == nil {
		two := 2.0
		sc.SilenceSeconds = &two
	}
	var node yaml.Node
	if err := node.Encode(sc); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	scenes.Content = append(scenes.Content, &node)

	differs := defaultsDiffer(cur.Defaults, t.Defaults)
	if req.WithDefaults {
		if err := copyDefaults(root, t.Defaults); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	if !h.checkDefinition(w, id, out) {
		return
	}
	if err := h.SaveProjectDefinition(id, out, "scene from template"); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	resp := map[string]any{"scene": sc.ID, "template": t.ID, "defaults_applied": req.WithDefaults}
	if len(differs) > 0 && !req.WithDefaults {
		resp["defaults_differ"] = differs
	}
	if len(skipped) > 0 {
		resp["skipped_inputs"] = skipped
	}
	api.WriteJSON(w, http.StatusCreated, resp)
}

// resolveTemplatePaths gives the files of a template the paths a project reads them at: an installed model is `models/<its folder>/<file>`. A file that is not
// installed keeps `models/<file>`, so that the check of the definition names it.
func (h *Handler) resolveTemplatePaths(t *sceneTemplate) {
	root := filepath.Join(h.host.AssetsRoot(), "models")
	resolve := func(f string) string {
		if f == "" || strings.Contains(f, "/") {
			return f
		}
		if rel, ok := modelindex.Locate(root, f, installplan.SafeFormat); ok {
			return "models/" + rel
		}
		return "models/" + f
	}
	d := &t.Defaults
	d.Model = resolve(d.Model)
	if d.ModelSet != nil {
		ms := *d.ModelSet
		ms.DiffusionModel, ms.LLM, ms.VAE = resolve(ms.DiffusionModel), resolve(ms.LLM), resolve(ms.VAE)
		ms.ClipL, ms.T5XXL, ms.LLMVision = resolve(ms.ClipL), resolve(ms.T5XXL), resolve(ms.LLMVision)
		d.ModelSet = &ms
	}
	t.Scene.LoRAs = append([]config.LoRA(nil), t.Scene.LoRAs...)
	for i := range t.Scene.LoRAs {
		t.Scene.LoRAs[i].File = resolve(t.Scene.LoRAs[i].File)
	}
}

// mappingValue is the value of a key of a YAML mapping, or nil.
func mappingValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// templateDefaultKeys are the project settings a scene made elsewhere depends on, in the order they are told.
var templateDefaultKeys = []string{"model", "sampler", "steps", "resolution", "fps", "model_set"}

// defaultsMap is the settings of defaults that a template carries, by their YAML key; a setting the template does not have is absent.
func defaultsMap(d config.Defaults) map[string]any {
	out := map[string]any{}
	if d.Model != "" {
		out["model"] = d.Model
	}
	if d.Sampler != "" {
		out["sampler"] = d.Sampler
	}
	if d.Steps > 0 {
		out["steps"] = d.Steps
	}
	if d.Resolution != "" {
		out["resolution"] = d.Resolution
	}
	if d.FPS > 0 {
		out["fps"] = d.FPS
	}
	if d.ModelSet != nil {
		out["model_set"] = d.ModelSet
	}
	return out
}

// defaultsDiffer lists the project settings the template was made with that the project does not have.
func defaultsDiffer(project, tmpl config.Defaults) []string {
	have, want := defaultsMap(project), defaultsMap(tmpl)
	var out []string
	for _, k := range templateDefaultKeys {
		w, ok := want[k]
		if !ok {
			continue
		}
		wj, _ := json.Marshal(w)
		hj, _ := json.Marshal(have[k])
		if string(wj) != string(hj) {
			out = append(out, k)
		}
	}
	return out
}

// copyDefaults sets, in the `defaults` of a definition, the settings a template carries.
func copyDefaults(root *yaml.Node, d config.Defaults) error {
	defs := mappingValue(root, "defaults")
	if defs == nil || defs.Kind != yaml.MappingNode {
		return errors.New("the project has no defaults to copy the template's settings to")
	}
	want := defaultsMap(d)
	for _, k := range templateDefaultKeys {
		v, ok := want[k]
		if !ok {
			continue
		}
		var n yaml.Node
		if err := n.Encode(v); err != nil {
			return err
		}
		if cur := mappingValue(defs, k); cur != nil {
			*cur = n
			continue
		}
		defs.Content = append(defs.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k}, &n)
	}
	return nil
}
