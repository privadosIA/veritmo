# Request for dashboards-lab: open files from other generators, say what was left out, keep a template

From veritmo, 2026-12-16 (change `import-every-generator`). "Open a file" used to open what Veritmo and ComfyUI's API graph made. It now opens any ComfyUI
workflow (also the editor format), the pictures of AUTOMATIC1111, Forge, SD.Next, SwarmUI and InvokeAI, finds their models by hash, says what was left out with its effect
and can keep the result as a template. Details in `docs/RECIPES.md` and `docs/FROM_COMFYUI.md`; the API is in `internal/server/openapi.yaml`. Real answers are in
`docs/requests/samples/import-every-generator-*.json`.

## What changed in the API

- `POST /api/import/file` also opens: a ComfyUI workflow in the **editor format** (it was `422` or `kind: workflow` before; now `200` with `source: comfyui` and
  `again`, see `import-every-generator-comfyui-editor-answer.json`), and a PNG that carries `parameters` of AUTOMATIC1111/Forge/SD.Next (`source: a1111`, see
  `import-every-generator-a1111-answer.json`), SwarmUI's JSON (`source: swarmui`) or InvokeAI's `invokeai_metadata` (`source: invokeai`). `kind` is `picture` (or `clip`).
- `entries`: the report as data, `[{part, what?, effect, kind}]`, `kind` is `untranslated` (the result will lack it), `approximated` (a close reading) or `asked` (a
  picture the file did not carry). `report` (the lines) and `differs` stay as they were.
- `models[]` has `autov2`, `short_hash`, `civitai_version_id`, and `installed_as` and `matched_by` (`name`, `sha256`, `autov2` or `short_hash`) when the model was
  found under another file name (then `state: present` and the scene already points to the installed file).
- `install.unresolved[]` for a model from Civitai that is not installed: in the **private** edition the item is proposed from Civitai (`token: civitai`, its licence
  to accept); in the **public** one `reason` says the edition does not download from Civitai (drop the file).
- `untranslated`: the object of the file to send (see below). `POST /api/import/file?report=export` answers only that file (`Content-Disposition: attachment`,
  `untranslated.json`), `404` when nothing was left out. It holds names the programs define and counts: no prompt, no file name, no path
  (`import-every-generator-untranslated.json`).
- `POST /api/templates`, `GET /api/templates`, `DELETE /api/templates/{id}` and `POST /api/projects/{id}/scenes/from-template` (see
  `import-every-generator-template.json` for what a kept template looks like).

## What the dashboard should do

- **Open a file** accepts PNG, WebP, MP4 and `.json` of any of these tools and shows where it came from from `source`: "Hecho con ComfyUI / A1111 o Forge / SwarmUI /
  InvokeAI / Veritmo".
- Show `entries` as a **list, not a log**: the `part`, and under it the `effect`; group or colour by `kind` (left out, approximated, asked). A model with `matched_by`
  says "installed as `installed_as`".
- Ask for the `inputs` (the pictures the file did not carry) as the scene's pictures.
- **"Guardar lo que no se tradujo"**: a button that downloads `?report=export` (the same file is `untranslated` in the answer). Say plainly that it has no prompt, name
  or path and that Veritmo sends it nowhere; sending it is the person's choice.
- **"Guardar como plantilla"**: `POST /api/templates {from_import: <the answer>, name}`. A "Plantillas" list from `GET /api/templates`, and "Usar plantilla" in a project:
  the form is `fields.prompt`, `fields.negative_prompt` and one picker per `inputs[]` (a file of the project's sources), then `POST /api/projects/{id}/scenes/from-template`.
  If the answer has `defaults_differ`, offer "Usar también el modelo y los ajustes de la plantilla" (`with_defaults: true`).

## Honest limits

- An InvokeAI picture is matched by name only (its hashes are BLAKE3, which cannot be searched).
- Of the 851 workflows in ComfyUI's own template library 17 translate whole, 212 in part and 622 give no scene (audio, 3D, text, tools): an empty `again` with the reason is a
  normal answer, not an error.
- The editor-format twins used by the tests were made by a program, not saved from ComfyUI; the real workflows are the corpus in `testdata/corpus` (46) and the list of the 851.
